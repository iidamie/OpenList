package isp_alias

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/OpenListTeam/OpenList/v4/internal/driver"
	"github.com/OpenListTeam/OpenList/v4/internal/errs"
	"github.com/OpenListTeam/OpenList/v4/internal/model"
	"github.com/OpenListTeam/OpenList/v4/internal/op"
	"github.com/OpenListTeam/OpenList/v4/internal/sign"
	"github.com/OpenListTeam/OpenList/v4/pkg/utils"
	"github.com/OpenListTeam/OpenList/v4/server/common"
	"github.com/lionsoul2014/ip2region/binding/golang/xdb"
	log "github.com/sirupsen/logrus"
)

type state struct {
	roots                  map[route]string
	mount                  string
	db                     *database
	requireHash, logRoutes bool
}
type ISPAlias struct {
	model.Storage
	Addition
	mu    sync.RWMutex
	state *state
}

func (d *ISPAlias) Config() driver.Config          { return config }
func (d *ISPAlias) GetAddition() driver.Additional { return &d.Addition }
func (d *ISPAlias) Init(ctx context.Context) error {
	mount, err := canonical(d.MountPath)
	if err != nil {
		return err
	}
	if mount == "/" {
		return fmt.Errorf("ISP Alias cannot be mounted at root")
	}
	s := &state{roots: make(map[route]string), mount: mount, db: &database{}, requireHash: d.RequireCommonHash, logRoutes: d.LogRoutes}
	for r, root := range map[route]string{oneDrive: d.OneDrivePath, cmcc: d.MobilePath, ctcc: d.TelecomPath, cucc: d.UnicomPath} {
		if strings.TrimSpace(root) == "" && r != oneDrive {
			continue
		}
		clean, err := validateRoot(root, mount)
		if err != nil {
			return fmt.Errorf("invalid %s path: %w", r, err)
		}
		s.roots[r] = clean
	}
	s.db.v4, err = openDB(d.IPv4DB, xdb.IPv4)
	if err != nil {
		log.Warnf("ISP Alias: IPv4 database unavailable; defaulting to OneDrive: %v", err)
	}
	s.db.v6, err = openDB(d.IPv6DB, xdb.IPv6)
	if err != nil {
		log.Warnf("ISP Alias: IPv6 database unavailable; defaulting to OneDrive: %v", err)
	}
	d.mu.Lock()
	old := d.state
	d.state = s
	d.mu.Unlock()
	if old != nil {
		old.db.close()
	}
	return nil
}
func (d *ISPAlias) Drop(ctx context.Context) error {
	d.mu.Lock()
	old := d.state
	d.state = nil
	d.mu.Unlock()
	if old != nil {
		old.db.close()
	}
	return nil
}
func (d *ISPAlias) snapshot() (*state, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if d.state == nil {
		return nil, errs.StorageNotInit
	}
	return d.state, nil
}

// Do not depend on storage initialization ordering. Resolve at request time.
// Reject Alias/ISP Alias sources and nested storage changes to prevent common
// recursion and accidental access to an unrelated mount.
func (s *state) source(r route, rel string) (driver.Driver, string, error) {
	root, ok := s.roots[r]
	if !ok {
		return nil, "", fmt.Errorf("source not configured")
	}
	rel, err := canonical(rel)
	if err != nil {
		return nil, "", err
	}
	rootStorage, _, err := op.GetStorageAndActualPath(root)
	if err != nil {
		return nil, "", err
	}
	target, actual, err := op.GetStorageAndActualPath(path.Join(root, rel))
	if err != nil {
		return nil, "", err
	}
	name := target.Config().Name
	if name == config.Name || name == "Alias" || target.GetStorage().MountPath != rootStorage.GetStorage().MountPath || target.GetStorage().MountPath == s.mount {
		return nil, "", fmt.Errorf("unsupported source or nested mount")
	}
	return target, actual, nil
}
func virtual(obj model.Obj, rel string) *model.Object {
	return &model.Object{ID: rel, Path: rel, Name: obj.GetName(), Size: obj.GetSize(), Modified: obj.ModTime(), Ctime: obj.CreateTime(), IsFolder: obj.IsDir(), HashInfo: obj.GetHash(), Mask: (model.GetObjMask(obj) &^ model.Temp) | model.ReadOnly}
}
func (d *ISPAlias) GetRoot(ctx context.Context) (model.Obj, error) { return d.Get(ctx, "/") }
func (d *ISPAlias) Get(ctx context.Context, rel string) (model.Obj, error) {
	s, err := d.snapshot()
	if err != nil {
		return nil, err
	}
	rel, err = canonical(rel)
	if err != nil {
		return nil, err
	}
	st, p, err := s.source(oneDrive, rel)
	if err != nil {
		return nil, err
	}
	obj, err := op.Get(ctx, st, p, true)
	if err != nil {
		return nil, err
	}
	if rel == "/" && !obj.IsDir() {
		return nil, errs.NotFolder
	}
	if model.ObjHasMask(obj, model.Temp) {
		return nil, errs.ObjectNotFound
	}
	return virtual(obj, rel), nil
}
func (d *ISPAlias) List(ctx context.Context, dir model.Obj, args model.ListArgs) ([]model.Obj, error) {
	s, err := d.snapshot()
	if err != nil {
		return nil, err
	}
	rel, err := canonical(dir.GetPath())
	if err != nil {
		return nil, err
	}
	st, p, err := s.source(oneDrive, rel)
	if err != nil {
		return nil, err
	}
	// No mirror-only objects are ever exposed in the catalog.
	objs, err := op.List(ctx, st, p, model.ListArgs{ReqPath: path.Join(s.roots[oneDrive], rel), Refresh: args.Refresh, SkipHook: true})
	if err != nil {
		return nil, err
	}
	out := make([]model.Obj, 0, len(objs))
	for _, obj := range objs {
		if model.ObjHasMask(obj, model.Temp) {
			continue
		}
		v, err := childPath(rel, obj.GetName())
		if err != nil {
			continue
		}
		out = append(out, virtual(obj, v))
	}
	return out, nil
}
func sameFile(a, b model.Obj, strict bool) bool {
	if a == nil || b == nil || a.IsDir() || b.IsDir() || model.ObjHasMask(b, model.Temp) {
		return false
	}
	return consistent(a.GetSize(), b.GetSize(), a.GetHash().Export(), b.GetHash().Export(), strict)
}
func (d *ISPAlias) Link(ctx context.Context, file model.Obj, args model.LinkArgs) (*model.Link, error) {
	s, err := d.snapshot()
	if err != nil {
		return nil, err
	}
	rel, err := canonical(file.GetPath())
	if err != nil {
		return nil, err
	}
	if file.IsDir() {
		return nil, errs.NotFile
	}
	selected := classifyIP(args.IP, s.db.lookup)
	// Read the OneDrive file metadata as the authority. If the catalog itself is
	// down, fail closed rather than expose a file that might not belong there.
	master, mp, err := s.source(oneDrive, rel)
	if err != nil {
		return nil, err
	}
	primary, err := op.Get(ctx, master, mp, true)
	if err != nil {
		return nil, err
	}
	if primary.IsDir() || model.ObjHasMask(primary, model.Temp) {
		return nil, errs.NotFile
	}
	candidates := []route{oneDrive}
	if selected != oneDrive && s.roots[selected] != "" && s.roots[selected] != s.roots[oneDrive] {
		candidates = []route{selected, oneDrive}
	}
	var failures []error
	for _, r := range candidates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		link, reason, e := s.tryLink(ctx, r, rel, primary, args)
		if e == nil {
			if s.logRoutes {
				log.Infof("ISP Alias: classified=%s selected=%s transport=%s", selected, r, reason)
			}
			return link, nil
		}
		// Don't log signed links, raw IPs or provider errors; errors may contain tokens.
		if s.logRoutes {
			log.Infof("ISP Alias: classified=%s source=%s rejected (%s)", selected, r, reason)
		}
		failures = append(failures, fmt.Errorf("%s: %s", r, reason))
	}
	return nil, fmt.Errorf("ISP Alias: no usable source: %w", errors.Join(failures...))
}
func (s *state) tryLink(ctx context.Context, r route, rel string, primary model.Obj, args model.LinkArgs) (*model.Link, string, error) {
	st, p, err := s.source(r, rel)
	if err != nil {
		return nil, "source unavailable", err
	}
	obj, err := op.Get(ctx, st, p, true)
	if err != nil {
		return nil, "file unavailable", err
	}
	if !sameFile(primary, obj, r != oneDrive && s.requireHash) {
		return nil, "file differs from OneDrive", fmt.Errorf("inconsistent file")
	}
	upstreamArgs := args
	if args.Redirect && common.ShouldProxy(st, path.Base(rel)) {
		upstreamArgs.Redirect = false
	}
	link, actual, err := op.Link(ctx, st, p, upstreamArgs)
	if err != nil {
		return nil, "link generation failed", err
	}
	if link == nil {
		return nil, "empty link", fmt.Errorf("empty upstream link")
	}
	if !sameFile(primary, actual, r != oneDrive && s.requireHash) {
		_ = link.Close()
		return nil, "linked file differs from OneDrive", fmt.Errorf("inconsistent linked file")
	}
	// Headers and range readers cannot generally be conveyed by a browser 302.
	// Redirect to the signed VIRTUAL path, not a signed mirror path, so the
	// original mount's access policy remains in force. /p re-runs routing.
	u, parseErr := url.Parse(link.URL)
	direct := parseErr == nil && u.Host != "" && (u.Scheme == "http" || u.Scheme == "https") && u.User == nil && link.RangeReader == nil && len(link.Header) == 0 && !link.RequireReference
	if link.URL == "" && link.RangeReader == nil {
		_ = link.Close()
		return nil, "no usable download body", fmt.Errorf("empty upstream body")
	}
	if args.Redirect && (!upstreamArgs.Redirect || !direct) {
		_ = link.Close()
		full := path.Join(s.mount, rel)
		q := url.Values{"sign": {sign.Sign(full)}, "force": {"1"}, "d": {"1"}}
		if args.Type != "" {
			q.Set("type", args.Type)
		}
		ttl := time.Second
		return &model.Link{URL: strings.TrimRight(common.GetApiUrl(ctx), "/") + "/p" + utils.EncodePath(full, true) + "?" + q.Encode(), Expiration: &ttl}, "proxy redirect", nil
	}
	out := link.Clone() // transfer acquired reference; do not mutate upstream cache
	out.Header = link.Header.Clone()
	// Use a short outer cache; IP+UA already isolate separate callers. Never
	// intentionally extend a shorter provider-specified lifetime.
	ttl := time.Second
	if link.Expiration != nil && *link.Expiration < ttl {
		ttl = *link.Expiration
	}
	out.Expiration = &ttl
	if !args.Redirect && out.ContentLength == 0 {
		out.ContentLength = actual.GetSize()
	}
	return out, map[bool]string{true: "direct", false: "proxy"}[args.Redirect], nil
}

var _ driver.Driver = (*ISPAlias)(nil)
var _ driver.Getter = (*ISPAlias)(nil)
var _ driver.GetRooter = (*ISPAlias)(nil)
