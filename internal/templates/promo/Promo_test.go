package promo

import (
	"bytes"
	"context"
	"html"
	"strings"
	"testing"
	"time"

	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	"sjb_site/internal/templates/templatetest"

	"github.com/a-h/templ"
)

func TestAdminPromosCleanupButtonOnlyWithExpiredPromos(t *testing.T) {
	now := time.Now()
	active := []store.Promo{
		{ID: 1, Title: "Actieve promo", StartDate: now.Add(-24 * time.Hour), EndDate: now.Add(24 * time.Hour)},
	}
	body := templatetest.Render(t, AdminPromos(&active))
	if strings.Contains(body, "Inactieve promo's verwijderen") {
		t.Fatalf("did not expect inactive cleanup button without expired promos")
	}
	if !strings.Contains(body, "Actieve promo") {
		t.Fatalf("expected active promo in rendered admin promos")
	}

	withExpired := append(active, store.Promo{
		ID:        2,
		Title:     "Verlopen promo",
		StartDate: now.Add(-72 * time.Hour),
		EndDate:   now.Add(-24 * time.Hour),
	})
	body = templatetest.Render(t, AdminPromos(&withExpired))
	if !strings.Contains(body, "Inactieve promo's verwijderen") {
		t.Fatalf("expected inactive cleanup button with expired promos")
	}
	if !strings.Contains(body, "Verlopen promo") || !strings.Contains(body, "Afgelopen") {
		t.Fatalf("expected expired promo and status in rendered admin promos")
	}
}

func renderPromoComponent(t *testing.T, component templ.Component, user *store.User) string {
	t.Helper()
	ctx := context.Background()
	if user != nil {
		ctx = context.WithValue(ctx, middleware.UserKey, user)
	}
	var output bytes.Buffer
	if err := component.Render(ctx, &output); err != nil {
		t.Fatalf("render promo component: %v", err)
	}
	return html.UnescapeString(output.String())
}

func TestPrikbordSkeletonMatchesLoadedWidgetWidthAndErrorState(t *testing.T) {
	body := templatetest.Render(t, PrikbordSkeleton())
	for _, want := range []string{
		`id="prikbord"`,
		`class="mb-5 flex h-80 w-full flex-col overflow-hidden rounded-xl bg-white shadow-xl md:w-80"`,
		`hx-target-error="#prikbord"`,
		"Promoties",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in promo skeleton, got %s", want, body)
		}
	}
	if strings.Contains(body, "w-100") {
		t.Fatalf("promo skeleton should not use the wide w-100 placeholder: %s", body)
	}

	errBody := templatetest.Render(t, PrikbordError())
	for _, want := range []string{"Promoties konden niet worden geladen.", `hx-get="/promo"`, `hx-target="#prikbord"`} {
		if !strings.Contains(errBody, want) {
			t.Fatalf("expected %q in promo error state, got %s", want, errBody)
		}
	}
}

func TestPrikbordRendersAllPromosWithTitleAndScrollableTrack(t *testing.T) {
	promos := []store.Promo{
		{ID: 1, Title: "Borreltijd!", Description: "Kom gezellig langs.", Image: "/static/img/borrel.jpg"},
		{ID: 2, Title: "Lustrumfeest", Description: "Save the date.", Image: "/static/img/lustrum.jpg"},
	}

	body := renderPromoComponent(t, Prikbord(&promos), nil)
	for _, want := range []string{
		`data-promo-carousel`,
		`data-promo-track`,
		`h-80`,
		`overflow-x-auto`,
		`snap-x`,
		`basis-full`,
		`data-promo-slide`,
		`data-promo-prev`,
		`data-promo-next`,
		`data-promo-counter`,
		"1 / 2",
		"Borreltijd!",
		"Lustrumfeest",
		`hx-get="/promo/1"`,
		`hx-get="/promo/2"`,
		`aria-label="Open promo: Borreltijd!"`,
		"Veeg om meer promo's te bekijken",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in promo widget, got %s", want, body)
		}
	}
	if strings.Contains(body, `id="prikbord"`) || strings.Contains(body, "translateX") {
		t.Fatalf("promo widget should not use the old transform carousel")
	}
}

func TestPrikbordSinglePromoHidesNavigation(t *testing.T) {
	promos := []store.Promo{{ID: 1, Title: "Borreltijd!", Image: "/static/img/borrel.jpg"}}
	body := renderPromoComponent(t, Prikbord(&promos), nil)
	if !strings.Contains(body, "Borreltijd!") || !strings.Contains(body, "data-promo-track") {
		t.Fatalf("expected single promo in track")
	}
	for _, forbidden := range []string{"data-promo-prev", "data-promo-next", "Veeg om meer promo's te bekijken"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("single promo widget should not contain %q", forbidden)
		}
	}
}

func TestPromoContentRendersCommentSection(t *testing.T) {
	promo := &store.Promo{ID: 5, Title: "Borreltijd!", Description: "Kom gezellig langs.", Image: "/static/img/borrel.jpg"}
	body := renderPromoComponent(t, PromoContent(promo), nil)
	for _, want := range []string{
		"Borreltijd!",
		"Kom gezellig langs.",
		`hx-post="/promo/5/comments"`,
		`hx-target="#promo-comments-5"`,
		`hx-target-error="#promo-comment-error-5"`,
		`id="promo-comments-5"`,
		`hx-get="/promo/5/comments"`,
		`id="promo-comment-error-5"`,
		`name="content"`,
		`maxlength="128"`,
		"Reacties",
		"Plaats reactie",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in promo popup content, got %s", want, body)
		}
	}
}

func TestPromoCommentsRenderAndRespectDeletePermissions(t *testing.T) {
	promoID := uint(5)
	comments := []store.PromoComment{{
		ID:       10,
		Content:  "Leuk feest!",
		Date:     time.Date(2026, 12, 27, 12, 30, 0, 0, time.UTC),
		AuthorID: 7,
		Author: store.User{
			ID:        7,
			FirstName: "Emma",
			LastName:  "Smit",
			Username:  "emma.smit",
			Image:     "/static/uploads/user/emma.jpg",
		},
		PromoID: promoID,
	}}

	ownerBody := renderPromoComponent(t, PromoComments("5", &comments), &store.User{ID: 7, UserType: "lid"})
	for _, want := range []string{
		"Leuk feest!",
		"Emma Smit",
		"27-12-2026 12:30",
		`href="/webalmanak/leden/7"`,
		`hx-delete="/promo/5/comments/10"`,
		`hx-target="#promo-comments-5"`,
		"Verwijderen",
	} {
		if !strings.Contains(ownerBody, want) {
			t.Fatalf("expected %q in promo comments, got %s", want, ownerBody)
		}
	}
	// Comments are compact cards separated by divider lines, not large boxes.
	for _, want := range []string{"divide-y", "divide-stone-200", "py-2.5"} {
		if !strings.Contains(ownerBody, want) {
			t.Fatalf("expected compact separated comment markup %q, got %s", want, ownerBody)
		}
	}
	if strings.Contains(ownerBody, "bg-stone-50") {
		t.Fatalf("promo comments should not use large card backgrounds")
	}

	otherBody := renderPromoComponent(t, PromoComments("5", &comments), &store.User{ID: 8, UserType: "lid"})
	if strings.Contains(otherBody, "Verwijderen") || strings.Contains(otherBody, `hx-delete=`) {
		t.Fatalf("other members should not see delete button: %s", otherBody)
	}

	adminBody := renderPromoComponent(t, PromoComments("5", &comments), &store.User{ID: 1, UserType: "admin"})
	if !strings.Contains(adminBody, `hx-delete="/promo/5/comments/10"`) {
		t.Fatalf("admins should see delete button: %s", adminBody)
	}

	emptyBody := renderPromoComponent(t, PromoComments("5", &[]store.PromoComment{}), nil)
	if !strings.Contains(emptyBody, "Nog geen reacties.") {
		t.Fatalf("expected empty comments state, got %s", emptyBody)
	}
}
