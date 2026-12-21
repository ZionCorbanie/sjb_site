package admin

import "testing"

func TestAdminLogPageURLPreservesFilters(t *testing.T) {
	view := AdminLogView{Query: "test post", EntityType: "post", Page: 2}

	got := adminLogPageURL(view, 2)
	want := "/admin/log?page=2&q=test+post&type=post"
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}

	if got := adminLogPageURL(AdminLogView{}, 1); got != "/admin/log" {
		t.Fatalf("expected clean URL for defaults, got %q", got)
	}
}
