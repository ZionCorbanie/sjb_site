package roles

import (
	"testing"

	"sjb_site/internal/store"
)

func TestAdminPermissionOptionsIncludeMediaAlbumsManage(t *testing.T) {
	if !AdminPermissionIsValid(store.PermissionMediaAlbumsManage) {
		t.Fatalf("media album permission should be valid")
	}
	for _, option := range AdminPermissionOptions() {
		if option.Value == store.PermissionMediaAlbumsManage {
			if option.Label == "" || option.Description == "" {
				t.Fatalf("media album permission option needs label and description")
			}
			return
		}
	}
	t.Fatalf("media album permission option is missing")
}
