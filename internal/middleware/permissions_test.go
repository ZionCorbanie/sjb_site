package middleware

import (
	"context"
	"testing"

	"sjb_site/internal/store"
)

func TestPermissionContextHelpers(t *testing.T) {
	ctx := context.Background()
	if HasPermission(ctx, store.PermissionFormsManage) {
		t.Fatalf("expected no permissions on empty context")
	}
	ctx = context.WithValue(ctx, PermissionsKey, []string{store.PermissionFormsManage})
	if !HasPermission(ctx, store.PermissionFormsManage) || HasPermission(ctx, store.PermissionAdminAccess) {
		t.Fatalf("unexpected permission result")
	}
	if IsAdmin(ctx) {
		t.Fatalf("forms.manage should not make a user admin")
	}

	adminCtx := context.WithValue(context.Background(), UserKey, &store.User{UserType: "lid"})
	adminCtx = context.WithValue(adminCtx, PermissionsKey, []string{store.PermissionAdminAccess})
	if !IsAdmin(adminCtx) {
		t.Fatalf("expected admin.access to grant admin access")
	}
}
