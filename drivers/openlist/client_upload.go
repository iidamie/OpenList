package openlist

import (
 "bytes"
 "context"
 "encoding/json"
 "fmt"
 "io"
 "net/http"
 "net/url"
 "path"
 "strings"
 "time"

 "github.com/OpenListTeam/OpenList/v4/drivers/base"
 "github.com/OpenListTeam/OpenList/v4/internal/driver"
 "github.com/OpenListTeam/OpenList/v4/server/common"
)

func (d *OpenList) ClientUploadEnabled() bool { return d.ClientDirectUpload }

func browserUploadURL(address string) (string, error) {
 u, err := url.Parse(strings.TrimRight(address, "/"))
 if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
  return "", fmt.Errorf("OpenList direct upload requires a public HTTPS base URL")
 }
 return strings.TrimRight(u.String(), "/") + "/api/fs/client_upload", nil
}

func (d *OpenList) RequestClientUploadTicket(ctx context.Context, actualDir, name string, spec driver.ClientUploadSpec) (driver.ClientUploadTarget, error) {
 var target driver.ClientUploadTarget
 if !d.ClientDirectUpload { return target, fmt.Errorf("enable client direct upload on OpenList storage %s", d.MountPath) }
 address := d.ClientUploadURL
 if strings.TrimSpace(address) == "" { address = d.Address }
 endpoint, err := browserUploadURL(address)
 if err != nil { return target, err }
 if d.Token == "" { return target, fmt.Errorf("remote OpenList requires an authenticated upload account") }
 payload, err := json.Marshal(spec)
 if err != nil { return target, err }
 // No redirects, automatic credential retries, or debug response logging:
 // the response contains a short-lived bearer capability.
 reqCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
 defer cancel()
 req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, strings.TrimRight(d.Address,"/")+"/api/fs/client_upload_ticket", bytes.NewReader(payload))
 if err != nil { return target, err }
 req.Header.Set("Authorization", d.Token)
 req.Header.Set("File-Path", url.PathEscape(path.Join(d.GetRootPath(), actualDir, name)))
 req.Header.Set("Password", d.MetaPassword)
 req.Header.Set("Content-Type", "application/json")
 client := *base.HttpClient
 client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
 res, err := client.Do(req)
 if err != nil { return target, fmt.Errorf("remote OpenList ticket request: %w", err) }
 defer res.Body.Close()
 if res.StatusCode != http.StatusOK { return target, fmt.Errorf("remote OpenList ticket request returned HTTP %d", res.StatusCode) }
 var resp common.Resp[driver.ClientUploadTarget]
 if err := json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&resp); err != nil {
  return target, fmt.Errorf("remote OpenList did not return a compatible upload ticket")
 }
 if resp.Code != 200 || len(resp.Data.Token) != 43 || resp.Data.Protocol != driver.ClientUploadProtocol {
  return target, fmt.Errorf("remote OpenList rejected upload ticket (code %d); check version, credentials and write permissions", resp.Code)
 }
 return driver.ClientUploadTarget{URL:endpoint, Token:resp.Data.Token, Protocol:driver.ClientUploadProtocol}, nil
}
