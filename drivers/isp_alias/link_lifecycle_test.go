package isp_alias

import (
 "testing"
 "time"
 "github.com/OpenListTeam/OpenList/v4/internal/model"
)

func TestRoutedLinkLifecycle(t *testing.T) {
 ttl := time.Second
 for _, source := range []*model.Link{
  {URL:"https://example.com/file", Expiration:&ttl},
  {URL:"https://example.com/file", RequireReference:true},
 } {
  result := cloneRoutedLink(source)
  if result.Expiration != nil || result.SyncClosers.Length() == 0 || result.RequireReference != source.RequireReference {
   t.Fatal("clone must retain ownership and reference policy without expiration")
  }
  _ = result.Close()
 }
}
