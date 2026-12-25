package roles

import (
	"testing"

	"sjb_site/internal/store"
)

func TestAdminPermissionOptionsIncludeMediaAlbumsManage(t *testing.T) {
	for _, permission := range []string{store.PermissionMediaAlbumsManage, store.PermissionMediaBromtolsManage} {
		if !AdminPermissionIsValid(permission) {
			t.Fatalf("permission %q should be valid", permission)
		}
		found := false
		for _, option := range AdminPermissionOptions() {
			if option.Value == permission {
				found = true
				if option.Label == "" || option.Description == "" {
					t.Fatalf("permission option %q needs label and description", permission)
				}
			}
		}
		if !found {
			t.Fatalf("permission option %q is missing", permission)
		}
	}
}
