package beer

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	beerdomain "sjb_site/internal/beer"
	"sjb_site/internal/middleware"
	"sjb_site/internal/store"
	beertemplates "sjb_site/internal/templates/beer"
	"sjb_site/internal/testutil/beerfake"

	"github.com/go-chi/chi/v5"
)

type memberGroupStore struct {
	groups map[uint]store.Group
	getErr error
	allErr error
}

func (s *memberGroupStore) CreateGroup(*store.Group) error { return nil }
func (s *memberGroupStore) GetGroupsByType(string) (*[]store.Group, error) {
	return &[]store.Group{}, nil
}
func (s *memberGroupStore) GetGroup(groupID string) (*store.Group, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	id, err := strconv.ParseUint(groupID, 10, 64)
	if err != nil {
		return nil, errors.New("not found")
	}
	group, ok := s.groups[uint(id)]
	if !ok {
		return nil, errors.New("not found")
	}
	copied := group
	return &copied, nil
}
func (s *memberGroupStore) GetJaarclubs(int) (*[]store.Group, error) { return &[]store.Group{}, nil }
func (s *memberGroupStore) GetCommissies() (*[]store.Group, error)   { return &[]store.Group{}, nil }
func (s *memberGroupStore) GetSimilarGroups(*store.Group) (*[]store.Group, string, error) {
	return &[]store.Group{}, "", nil
}
func (s *memberGroupStore) GetAllGroups() (*[]store.Group, error) {
	if s.allErr != nil {
		return nil, s.allErr
	}
	result := make([]store.Group, 0, len(s.groups))
	for _, group := range s.groups {
		result = append(result, group)
	}
	return &result, nil
}
func (s *memberGroupStore) GetParentGroups() (*[]store.ParentGroup, error) {
	return &[]store.ParentGroup{}, nil
}
func (s *memberGroupStore) GetParentGroup(uint) (*store.Group, error) { return nil, nil }
func (s *memberGroupStore) GetChildGroups(uint) (*[]store.Group, error) {
	return &[]store.Group{}, nil
}
func (s *memberGroupStore) SaveGroup(*store.Group, uint) error { return nil }
func (s *memberGroupStore) DeleteGroup(string) error           { return nil }

type memberGroupUserStore struct {
	memberships  []store.GroupUser
	userErr      error
	treasurerErr error
}

func (s *memberGroupUserStore) AddUserToGroup(uint, uint) error { return nil }
func (s *memberGroupUserStore) GetUsersByGroup(string) (*[]store.User, error) {
	return &[]store.User{}, nil
}
func (s *memberGroupUserStore) GetGroupsByUser(string) (*[]store.Group, error) {
	return &[]store.Group{}, nil
}
func (s *memberGroupUserStore) GetGroupUserByUser(userID string) (*[]store.GroupUser, error) {
	if s.userErr != nil {
		return nil, s.userErr
	}
	id, err := strconv.ParseUint(userID, 10, 64)
	if err != nil {
		return &[]store.GroupUser{}, nil
	}
	result := []store.GroupUser{}
	for _, membership := range s.memberships {
		if membership.UserID == uint(id) {
			result = append(result, membership)
		}
	}
	return &result, nil
}
func (s *memberGroupUserStore) GetGroupUserByGroup(string) (*[]store.GroupUser, error) {
	return &[]store.GroupUser{}, nil
}
func (s *memberGroupUserStore) GetGroupUser(uint, uint) (*store.GroupUser, error) {
	return nil, errors.New("not found")
}
func (s *memberGroupUserStore) CreateGroupUser(*store.GroupUser) error { return nil }
func (s *memberGroupUserStore) UpdateGroupUser(*store.GroupUser) error { return nil }
func (s *memberGroupUserStore) DeleteGroupUser(uint, uint) error       { return nil }
func (s *memberGroupUserStore) IsGroupChair(uint, uint) (bool, error)  { return false, nil }
func (s *memberGroupUserStore) IsGroupTreasurer(groupID uint, userID uint) (bool, error) {
	if s.treasurerErr != nil {
		return false, s.treasurerErr
	}
	for _, membership := range s.memberships {
		if membership.GroupID == groupID && membership.UserID == userID && membership.Function == "penningmeester" && membership.Status == "lid" {
			return true, nil
		}
	}
	return false, nil
}

func memberTestNow() time.Time {
	return time.Date(2026, 12, 21, 10, 30, 0, 0, beerdomain.Amsterdam())
}

func uintPtr(value uint) *uint {
	return &value
}

func memberRequest(method, target string, user *store.User) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	if user == nil {
		return req
	}
	ctx := context.WithValue(req.Context(), middleware.UserKey, user)
	return req.WithContext(ctx)
}

func withGroupParam(r *http.Request, groupID string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("groupId", groupID)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

func newMemberTestHandler(beerStore store.BeerStore, groups *memberGroupStore, groupUsers *memberGroupUserStore) *MemberHandler {
	if groups == nil {
		groups = &memberGroupStore{}
	}
	if groupUsers == nil {
		groupUsers = &memberGroupUserStore{}
	}
	return NewMemberHandler(MemberHandlerParams{
		BeerStore:      beerStore,
		GroupStore:     groups,
		GroupUserStore: groupUsers,
		Now:            memberTestNow,
	})
}

func seedMemberAccount(t *testing.T, beerStore *beerfake.Store, posID int64, debtor *uint, name string, balance int64, shared bool, updated time.Time) store.BeerAccount {
	t.Helper()
	if err := beerStore.UpsertBeerAccounts([]store.BeerAccount{{
		PosClientID:  posID,
		DebtorNumber: debtor,
		Name:         name,
		IsShared:     shared,
		IsBeer:       shared,
		BalanceCents: balance,
		IsActive:     true,
		UpdatedAt:    updated,
	}}); err != nil {
		t.Fatalf("UpsertBeerAccounts: %v", err)
	}
	accounts, err := beerStore.GetAllBeerAccounts()
	if err != nil {
		t.Fatalf("GetAllBeerAccounts: %v", err)
	}
	for _, account := range accounts {
		if account.PosClientID == posID {
			return account
		}
	}
	t.Fatalf("account with POS ID %d not found", posID)
	return store.BeerAccount{}
}

func seedMemberDay(t *testing.T, beerStore *beerfake.Store, day string, transactions ...store.BeerTransaction) {
	t.Helper()
	parsed, err := beerdomain.ParseDate(day)
	if err != nil {
		t.Fatalf("ParseDate(%q): %v", day, err)
	}
	for i := range transactions {
		transactions[i].BusinessDate = parsed
	}
	if err := beerStore.ReplaceBeerTransactionsForDay(parsed, transactions); err != nil {
		t.Fatalf("ReplaceBeerTransactionsForDay: %v", err)
	}
}

func readCSVExport(t *testing.T, rec *httptest.ResponseRecorder) [][]string {
	t.Helper()
	raw := rec.Body.Bytes()
	if len(raw) < 3 || raw[0] != 0xEF || raw[1] != 0xBB || raw[2] != 0xBF {
		t.Fatalf("expected UTF-8 BOM in CSV export, got % x", raw[:min(3, len(raw))])
	}
	reader := csv.NewReader(bytes.NewReader(raw[3:]))
	reader.Comma = ';'
	records, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("parse CSV export: %v", err)
	}
	return records
}

func TestPersonalRendersAccountTransactionsTotalsAndDefaultRange(t *testing.T) {
	updated := time.Date(2026, 12, 20, 10, 16, 0, 0, beerdomain.Amsterdam())
	beerStore := beerfake.NewStore()
	account := seedMemberAccount(t, beerStore, 100, uintPtr(501), "Jan Jansen", 1234, false, updated)
	seedMemberDay(t, beerStore, "2026-12-20", store.BeerTransaction{
		AccountID:        account.ID,
		PosItemID:        1,
		OrderedAt:        time.Date(2026, 12, 20, 21, 0, 0, 0, beerdomain.Amsterdam()),
		ArticleName:      "Pils",
		Quantity:         2,
		SinglePriceCents: 250,
		AmountCents:      500,
	})
	seedMemberDay(t, beerStore, "2026-12-19", store.BeerTransaction{
		AccountID:        account.ID,
		PosItemID:        2,
		OrderedAt:        time.Date(2026, 12, 19, 20, 15, 0, 0, beerdomain.Amsterdam()),
		ArticleName:      "Cola",
		Quantity:         1,
		SinglePriceCents: 200,
		AmountCents:      200,
	})
	// Falls just outside the default 30-day range (2026-11-21 t/m 2026-12-20).
	seedMemberDay(t, beerStore, "2026-11-20", store.BeerTransaction{
		AccountID:   account.ID,
		PosItemID:   3,
		ArticleName: "Oude consumptie",
		Quantity:    1,
		AmountCents: 999,
	})

	handler := newMemberTestHandler(beerStore, nil, nil)
	user := &store.User{ID: 7, Username: "daan.visser", DebtorNumber: uintPtr(501), UserType: "lid"}
	req := memberRequest(http.MethodGet, "/leden/beer-en-pas", user)
	rec := httptest.NewRecorder()
	handler.Personal(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := html.UnescapeString(rec.Body.String())
	for _, want := range []string{
		`src="/static/img/soosieteit.jpg"`,
		"Bekijk je saldo en consumpties.",
		`id="beer-filter-form"`,
		`name="beer"`,
		`value="persoonlijk"`,
		"Persoonlijke Pas",
		`name="weergave"`,
		`value="samenvatting" selected`,
		"Samenvatting per kassadag",
		`value="tabel"`,
		`hx-get="/leden/beer-en-pas"`,
		`hx-target="#beer-results"`,
		`hx-swap="innerHTML"`,
		`hx-push-url="true"`,
		`hx-trigger="submit, change"`,
		"Huidig saldo:",
		"€ 12,34",
		"Laatst bijgewerkt:",
		"20-12-2026 10:16",
		"Zondag 20 December 2026",
		"Zaterdag 19 December 2026",
		"Pils",
		"Cola",
		"2 × € 2,50",
		"€ 5,00",
		"1 × € 2,00",
		"€ 2,00",
		"Dagtotaal",
		"2 regels",
		"€ 7,00",
		`value="2026-11-21"`,
		`value="2026-12-20"`,
		`/leden/beer-en-pas/export.csv?from=2026-11-21&to=2026-12-20`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in personal BEER page", want)
		}
	}
	for _, forbidden := range []string{
		"Oude consumptie",
		"Besteld op",
		"Prijs per stuk",
		"20-12-2026 21:00",
		"Debiteurnummer",
		"501",
		"Laatste afgesloten kassadag",
		"Laatste 30 dagen",
		"Deze maand",
		"Dit jaar",
		"Zo werkt het overzicht",
		"Wat is BEER?",
		"De huispas",
		"Verenigingshuis of ambassadeurshuis",
		"Aanvragen of vragen",
		"/static/img/huizen.jpg",
	} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("did not expect %q in personal BEER page", forbidden)
		}
	}
}

func TestPersonalDateRangeFiltering(t *testing.T) {
	beerStore := beerfake.NewStore()
	account := seedMemberAccount(t, beerStore, 100, uintPtr(501), "Jan", 0, false, time.Time{})
	seedMemberDay(t, beerStore, "2026-12-01", store.BeerTransaction{AccountID: account.ID, PosItemID: 1, ArticleName: "December eerste", Quantity: 1, AmountCents: 300})
	seedMemberDay(t, beerStore, "2026-12-10", store.BeerTransaction{AccountID: account.ID, PosItemID: 2, ArticleName: "December tiende", Quantity: 1, AmountCents: 400})
	seedMemberDay(t, beerStore, "2026-12-20", store.BeerTransaction{AccountID: account.ID, PosItemID: 3, ArticleName: "December twintigste", Quantity: 1, AmountCents: 500})

	handler := newMemberTestHandler(beerStore, nil, nil)
	user := &store.User{ID: 7, DebtorNumber: uintPtr(501), UserType: "lid"}
	req := memberRequest(http.MethodGet, "/leden/beer-en-pas?from=01-12-2026&to=10-12-2026", user)
	rec := httptest.NewRecorder()
	handler.Personal(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := html.UnescapeString(rec.Body.String())
	for _, want := range []string{
		"December eerste",
		"December tiende",
		`value="2026-12-01"`,
		`value="2026-12-10"`,
		"2 regels",
		"€ 7,00",
		`/leden/beer-en-pas/export.csv?from=2026-12-01&to=2026-12-10`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in filtered personal BEER page", want)
		}
	}
	if strings.Contains(body, "December twintigste") {
		t.Fatalf("expected transaction after selected range not to be rendered")
	}
}

func TestPersonalInvalidDateRangeShowsErrorAndFallsBackToDefault(t *testing.T) {
	beerStore := beerfake.NewStore()
	account := seedMemberAccount(t, beerStore, 100, uintPtr(501), "Jan", 0, false, time.Time{})
	seedMemberDay(t, beerStore, "2026-12-20", store.BeerTransaction{AccountID: account.ID, PosItemID: 1, ArticleName: "Binnen bereik", Quantity: 1, AmountCents: 250})

	handler := newMemberTestHandler(beerStore, nil, nil)
	user := &store.User{ID: 7, DebtorNumber: uintPtr(501), UserType: "lid"}

	cases := []struct {
		name   string
		query  string
		errMsg string
	}{
		{name: "invalid from", query: "?from=2026-13-01&to=2026-12-20", errMsg: "Kies een geldige startdatum."},
		{name: "invalid to", query: "?from=2026-12-01&to=onbekend", errMsg: "Kies een geldige einddatum."},
		{name: "reversed range", query: "?from=2026-12-20&to=2026-12-01", errMsg: "De einddatum mag niet voor de startdatum liggen."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := memberRequest(http.MethodGet, "/leden/beer-en-pas"+tc.query, user)
			rec := httptest.NewRecorder()
			handler.Personal(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200 with inline error, got %d: %s", rec.Code, rec.Body.String())
			}
			body := html.UnescapeString(rec.Body.String())
			for _, want := range []string{
				tc.errMsg,
				`role="alert"`,
				`value="2026-11-21"`,
				`value="2026-12-20"`,
				"Binnen bereik",
				`/leden/beer-en-pas/export.csv?from=2026-11-21&to=2026-12-20`,
			} {
				if !strings.Contains(body, want) {
					t.Fatalf("expected %q in response body", want)
				}
			}
		})
	}
}

func TestMemberBeerDailySummaryAndTableView(t *testing.T) {
	beerStore := beerfake.NewStore()
	account := seedMemberAccount(t, beerStore, 100, uintPtr(501), "Jan", 1234, false, time.Date(2026, 12, 20, 10, 16, 0, 0, beerdomain.Amsterdam()))
	seedMemberDay(t, beerStore, "2026-12-15",
		store.BeerTransaction{AccountID: account.ID, PosItemID: 1, ArticleName: "Bier", Quantity: 10, SinglePriceCents: 200, AmountCents: 2000},
		store.BeerTransaction{AccountID: account.ID, PosItemID: 2, ArticleName: "Bier", Quantity: 5, SinglePriceCents: 200, AmountCents: 1000},
		store.BeerTransaction{AccountID: account.ID, PosItemID: 3, ArticleName: "Pul Bier", Quantity: 5, SinglePriceCents: 250, AmountCents: 1250},
		store.BeerTransaction{AccountID: account.ID, PosItemID: 4, ArticleName: "Zakje chips", Quantity: 3, SinglePriceCents: 150, AmountCents: 450},
	)
	seedMemberDay(t, beerStore, "2026-12-16",
		store.BeerTransaction{AccountID: account.ID, PosItemID: 5, ArticleName: "Bier", Quantity: 2, SinglePriceCents: 200, AmountCents: 400},
	)
	seedMemberDay(t, beerStore, "2026-12-17",
		store.BeerTransaction{AccountID: account.ID, PosItemID: 6, ArticleName: "Buiten selectie", Quantity: 4, AmountCents: 400},
	)

	handler := newMemberTestHandler(beerStore, nil, nil)
	user := &store.User{ID: 7, DebtorNumber: uintPtr(501), UserType: "lid"}

	t.Run("default is daily summary grouped by article", func(t *testing.T) {
		req := memberRequest(http.MethodGet, "/leden/beer-en-pas?from=2026-12-15&to=2026-12-16", user)
		rec := httptest.NewRecorder()
		handler.Personal(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		body := html.UnescapeString(rec.Body.String())
		for _, want := range []string{
			`value="samenvatting" selected`,
			`value="tabel"`,
			"Samenvatting per kassadag",
			"Dinsdag 15 December 2026",
			"Woensdag 16 December 2026",
			"Bier",
			"Pul Bier",
			"Zakje chips",
			"15 × € 2,00",
			"5 × € 2,50",
			"3 × € 1,50",
			"€ 30,00",
			"€ 12,50",
			"€ 4,50",
			"€ 47,00",
			"2 × € 2,00",
			"€ 4,00",
			"Dagtotaal",
			"5 regels",
			"€ 51,00",
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("expected %q in daily summary", want)
			}
		}
		for _, notWant := range []string{"Besteld op", "Prijs per stuk", "Bedrag", "Buiten selectie", "Donderdag 17 December 2026"} {
			if strings.Contains(body, notWant) {
				t.Fatalf("did not expect %q in daily summary", notWant)
			}
		}
		order := []string{"Dinsdag 15 December 2026", "Bier", "15 × € 2,00", "€ 30,00", "Pul Bier", "5 × € 2,50", "€ 12,50", "Zakje chips", "3 × € 1,50", "€ 4,50", "Dagtotaal", "€ 47,00", "Woensdag 16 December 2026", "2 × € 2,00", "€ 4,00"}
		last := -1
		for _, token := range order {
			index := strings.Index(body, token)
			if index <= last {
				t.Fatalf("expected %q after previous summary item in %s", token, body)
			}
			last = index
		}
	})

	t.Run("table view remains available", func(t *testing.T) {
		req := memberRequest(http.MethodGet, "/leden/beer-en-pas?weergave=tabel&from=2026-12-15&to=2026-12-16", user)
		rec := httptest.NewRecorder()
		handler.Personal(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		body := html.UnescapeString(rec.Body.String())
		for _, want := range []string{
			`value="tabel" selected`,
			"Besteld op",
			"Prijs per stuk",
			"Bedrag",
			"15-12-2026",
			"16-12-2026",
			"Pul Bier",
			"Zakje chips",
			"5 regels",
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("expected %q in table view", want)
			}
		}
		if strings.Contains(body, "Dinsdag 15 December 2026") || strings.Contains(body, "15 × € 2,00") || strings.Contains(body, "Dagtotaal") {
			t.Fatalf("did not expect daily summary in table view")
		}
		if strings.Contains(body, "Buiten selectie") {
			t.Fatalf("did not expect transaction outside selected range in table view")
		}
	})

	t.Run("htmx responds with requested view partial", func(t *testing.T) {
		summaryReq := memberRequest(http.MethodGet, "/leden/beer-en-pas?from=2026-12-15&to=2026-12-16", user)
		summaryReq.Header.Set("HX-Request", "true")
		summaryRec := httptest.NewRecorder()
		handler.Personal(summaryRec, summaryReq)
		if summaryRec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", summaryRec.Code)
		}
		summaryBody := html.UnescapeString(summaryRec.Body.String())
		if !strings.Contains(summaryBody, "15 × € 2,00") || !strings.Contains(summaryBody, "Dinsdag 15 December 2026") || !strings.Contains(summaryBody, "Dagtotaal") {
			t.Fatalf("expected daily summary partial, got %s", summaryBody)
		}
		if strings.Contains(summaryBody, "Besteld op") || strings.Contains(summaryBody, `name="weergave"`) {
			t.Fatalf("did not expect table or form in summary HTMX partial")
		}

		tableReq := memberRequest(http.MethodGet, "/leden/beer-en-pas?weergave=tabel&from=2026-12-15&to=2026-12-16", user)
		tableReq.Header.Set("HX-Request", "true")
		tableRec := httptest.NewRecorder()
		handler.Personal(tableRec, tableReq)
		if tableRec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", tableRec.Code)
		}
		tableBody := html.UnescapeString(tableRec.Body.String())
		for _, want := range []string{"Besteld op", "Prijs per stuk", "15-12-2026"} {
			if !strings.Contains(tableBody, want) {
				t.Fatalf("expected %q in table HTMX partial", want)
			}
		}
		if strings.Contains(tableBody, "Dinsdag 15 December 2026") || strings.Contains(tableBody, `name="weergave"`) {
			t.Fatalf("did not expect daily summary or form in table HTMX partial")
		}
	})
}

func TestPersonalWithoutDebtorShowsEmptyState(t *testing.T) {
	beerStore := beerfake.NewStore()
	handler := newMemberTestHandler(beerStore, nil, nil)

	for _, debtor := range []*uint{nil, uintPtr(999)} {
		user := &store.User{ID: 7, DebtorNumber: debtor, UserType: "lid"}
		req := memberRequest(http.MethodGet, "/leden/beer-en-pas", user)
		rec := httptest.NewRecorder()
		handler.Personal(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		body := html.UnescapeString(rec.Body.String())
		for _, want := range []string{
			"Nog geen BEER-rekening gekoppeld",
			"Zodra je BEER-rekening is ingesteld, verschijnen hier je saldo en consumpties.",
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("expected %q in empty state", want)
			}
		}
		if strings.Contains(body, "Debiteurnummer") {
			t.Fatalf("did not expect debtor number in empty state")
		}
	}
}

func TestPersonalRequiresUserAndHandlesStoreErrors(t *testing.T) {
	beerStore := beerfake.NewStore()
	groups := &memberGroupStore{}
	groupUsers := &memberGroupUserStore{}
	handler := newMemberTestHandler(beerStore, groups, groupUsers)

	rec := httptest.NewRecorder()
	handler.Personal(rec, httptest.NewRequest(http.MethodGet, "/leden/beer-en-pas", nil))
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "Not authorized") {
		t.Fatalf("expected 401 for missing user, got %d: %s", rec.Code, rec.Body.String())
	}

	user := &store.User{ID: 7, DebtorNumber: uintPtr(501), UserType: "lid"}
	groupUsers.userErr = errors.New("groepen kapot")
	rec = httptest.NewRecorder()
	handler.Personal(rec, memberRequest(http.MethodGet, "/leden/beer-en-pas", user))
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "Error getting groups") {
		t.Fatalf("expected 500 for group error, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestPersonalGroupsFiltersActiveTreasurersAndAdminGroups(t *testing.T) {
	groups := &memberGroupStore{groups: map[uint]store.Group{
		5: {ID: 5, Name: "Activiteiten", Prefix: "Com", DebtorNumber: uintPtr(601)},
		6: {ID: 6, Name: "Oud", Prefix: "Com", DebtorNumber: uintPtr(602)},
		7: {ID: 7, Name: "Voorzitters", Prefix: "Com", DebtorNumber: uintPtr(603)},
		8: {ID: 8, Name: "Zonder rekening", Prefix: "Com"},
		9: {ID: 9, Name: "Extra groep", Prefix: "Com", DebtorNumber: uintPtr(604)},
	}}
	groupUsers := &memberGroupUserStore{memberships: []store.GroupUser{
		{GroupID: 5, UserID: 7, Function: "penningmeester", Status: "lid", Group: groups.groups[5]},
		{GroupID: 6, UserID: 7, Function: "penningmeester", Status: "oud_lid", Group: groups.groups[6]},
		{GroupID: 7, UserID: 7, Function: "voorzitter", Status: "lid", Group: groups.groups[7]},
		{GroupID: 8, UserID: 7, Function: "penningmeester", Status: "lid", Group: groups.groups[8]},
	}}
	beerStore := beerfake.NewStore()
	handler := newMemberTestHandler(beerStore, groups, groupUsers)

	memberReq := memberRequest(http.MethodGet, "/leden/beer-en-pas", &store.User{ID: 7, UserType: "lid"})
	links, err := handler.personalGroups(memberReq, &store.User{ID: 7})
	if err != nil {
		t.Fatalf("personalGroups: %v", err)
	}
	if len(links) != 2 {
		t.Fatalf("expected 2 group links for active treasurer memberships, got %+v", links)
	}
	if links[0].Name != "Com Activiteiten" || links[0].Href != "/leden/beer-en-pas/groep/5" || !links[0].HasAccount {
		t.Fatalf("unexpected first group link: %+v", links[0])
	}
	if links[1].Name != "Com Zonder rekening" || links[1].Href != "/leden/beer-en-pas/groep/8" || links[1].HasAccount {
		t.Fatalf("unexpected second group link: %+v", links[1])
	}

	adminReq := memberRequest(http.MethodGet, "/leden/beer-en-pas", &store.User{ID: 1, UserType: "admin"})
	adminLinks, err := handler.personalGroups(adminReq, &store.User{ID: 1})
	if err != nil {
		t.Fatalf("personalGroups admin: %v", err)
	}
	// Admin sees every group with a debtor number; groups without one stay hidden.
	wantAdmin := map[string]bool{
		"Com Activiteiten": true,
		"Com Extra groep":  true,
		"Com Oud":          true,
		"Com Voorzitters":  true,
	}
	if len(adminLinks) != len(wantAdmin) {
		t.Fatalf("expected %d admin group links, got %+v", len(wantAdmin), adminLinks)
	}
	seen := map[string]int{}
	for _, link := range adminLinks {
		seen[link.Name]++
	}
	for name := range wantAdmin {
		if seen[name] != 1 {
			t.Fatalf("expected %q once in admin group links, got %+v", name, adminLinks)
		}
	}
	if seen["Com Zonder rekening"] != 0 {
		t.Fatalf("expected group without debtor not to be listed for admin, got %+v", adminLinks)
	}

	// An admin who is also treasurer of a group without a debtor number still
	// sees that group through the membership, deduped against the admin list.
	groupUsers.memberships = append(groupUsers.memberships, store.GroupUser{GroupID: 8, UserID: 1, Function: "penningmeester", Status: "lid", Group: groups.groups[8]})
	adminLinks, err = handler.personalGroups(adminReq, &store.User{ID: 1})
	if err != nil {
		t.Fatalf("personalGroups admin treasurer: %v", err)
	}
	if len(adminLinks) != 5 {
		t.Fatalf("expected admin treasurer to also see group 8, got %+v", adminLinks)
	}
	for _, link := range adminLinks {
		if link.Name == "Com Zonder rekening" && (link.Href != "/leden/beer-en-pas/groep/8" || link.HasAccount) {
			t.Fatalf("unexpected group 8 link: %+v", link)
		}
	}

	// The personal page renders the group section.
	req := memberRequest(http.MethodGet, "/leden/beer-en-pas", &store.User{ID: 7, UserType: "lid"})
	rec := httptest.NewRecorder()
	handler.Personal(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	body := html.UnescapeString(rec.Body.String())
	for _, want := range []string{
		`name="beer"`,
		"Persoonlijke Pas",
		`value="groep-5"`,
		`value="groep-8"`,
		"Com Activiteiten",
		"Com Zonder rekening",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in personal page", want)
		}
	}
	for _, notWant := range []string{`value="groep-6"`, `value="groep-7"`, "Mijn penningmeestergroepen", "Groepsrekeningen", "Nog geen debiteurnummer gekoppeld"} {
		if strings.Contains(body, notWant) {
			t.Fatalf("did not expect %q in personal page", notWant)
		}
	}

	adminBody := httptest.NewRecorder()
	handler.Personal(adminBody, memberRequest(http.MethodGet, "/leden/beer-en-pas", &store.User{ID: 1, UserType: "admin"}))
	if adminBody.Code != http.StatusOK {
		t.Fatalf("expected 200 for admin, got %d", adminBody.Code)
	}
	adminHTML := html.UnescapeString(adminBody.Body.String())
	for _, want := range []string{"Persoonlijke Pas", `value="groep-5"`, `value="groep-6"`, `value="groep-7"`, `value="groep-8"`, `value="groep-9"`} {
		if !strings.Contains(adminHTML, want) {
			t.Fatalf("expected %q in admin beer dropdown", want)
		}
	}
	if strings.Contains(adminHTML, "Groepsrekeningen") {
		t.Fatalf("did not expect old admin heading")
	}
}

func TestPersonalBuildViewAppliesDisplayLimitAndLabels(t *testing.T) {
	beerStore := beerfake.NewStore()
	account := seedMemberAccount(t, beerStore, 100, uintPtr(501), "Jan", 500, false, time.Time{})
	txs := make([]store.BeerTransaction, 0, 505)
	for i := 0; i < 505; i++ {
		txs = append(txs, store.BeerTransaction{
			AccountID:        account.ID,
			PosItemID:        int64(i + 1),
			ArticleName:      "Pils",
			Quantity:         1,
			SinglePriceCents: 100,
			AmountCents:      100,
		})
	}
	seedMemberDay(t, beerStore, "2026-12-20", txs...)
	handler := newMemberTestHandler(beerStore, nil, nil)
	from, _ := beerdomain.ParseDate("2026-11-21")
	to, _ := beerdomain.ParseDate("2026-12-20")
	req := memberRequest(http.MethodGet, "/leden/beer-en-pas", &store.User{ID: 7, UserType: "lid"})

	view, err := handler.buildView(req, &account, from, to, pageOptions{
		filterAction: "/leden/beer-en-pas",
		exportBase:   "/leden/beer-en-pas/export.csv",
		viewMode:     beertemplates.ViewModeTable,
	})
	if err != nil {
		t.Fatalf("buildView: %v", err)
	}
	if view.TotalCount != 505 || len(view.Transactions) != 500 || view.TotalCents != 50500 {
		t.Fatalf("unexpected totals/cap: count=%d displayed=%d total=%d", view.TotalCount, len(view.Transactions), view.TotalCents)
	}
	if view.ViewMode != beertemplates.ViewModeTable || len(view.ViewOptions) != 2 {
		t.Fatalf("unexpected view mode/options: %q %+v", view.ViewMode, view.ViewOptions)
	}
	if view.LastSyncLabel != "Nog niet" {
		t.Fatalf("unexpected sync label %q", view.LastSyncLabel)
	}
	if view.FromValue != "2026-11-21" || view.ToValue != "2026-12-20" {
		t.Fatalf("unexpected date values: from=%q to=%q", view.FromValue, view.ToValue)
	}
	if view.ExportHref != "/leden/beer-en-pas/export.csv?from=2026-11-21&to=2026-12-20" {
		t.Fatalf("unexpected export href %q", view.ExportHref)
	}

	// Default summary view aggregates all rows and is not capped at 500.
	req = memberRequest(http.MethodGet, "/leden/beer-en-pas?from=2026-11-21&to=2026-12-20", &store.User{ID: 7, DebtorNumber: uintPtr(501), UserType: "lid"})
	rec := httptest.NewRecorder()
	handler.Personal(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	summaryBody := html.UnescapeString(rec.Body.String())
	if !strings.Contains(summaryBody, "Zondag 20 December 2026") || !strings.Contains(summaryBody, "505 × € 1,00") || !strings.Contains(summaryBody, "€ 505,00") {
		t.Fatalf("expected uncapped daily summary, got %q", summaryBody)
	}
	if strings.Contains(summaryBody, "De eerste 500") || strings.Contains(summaryBody, "Besteld op") {
		t.Fatalf("did not expect capped table in default summary view")
	}

	// Explicit table view keeps the cap notice.
	req = memberRequest(http.MethodGet, "/leden/beer-en-pas?weergave=tabel&from=2026-11-21&to=2026-12-20", &store.User{ID: 7, DebtorNumber: uintPtr(501), UserType: "lid"})
	rec = httptest.NewRecorder()
	handler.Personal(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	tableBody := html.UnescapeString(rec.Body.String())
	if !strings.Contains(tableBody, "De eerste 500 van 505 regels worden getoond") || !strings.Contains(tableBody, "Besteld op") {
		t.Fatalf("expected display cap notice in table view")
	}
	if !strings.Contains(tableBody, `value="tabel" selected`) {
		t.Fatalf("expected table option selected in table view")
	}

	// Account without debtor number and with update time uses fallback labels.
	other := account
	other.DebtorNumber = nil
	other.UpdatedAt = time.Date(2026, 12, 20, 10, 16, 0, 0, beerdomain.Amsterdam())
	view, err = handler.buildView(req, &other, from, to, pageOptions{})
	if err != nil {
		t.Fatalf("buildView other: %v", err)
	}
	if view.LastSyncLabel != "20-12-2026 10:16" {
		t.Fatalf("unexpected fallback sync label %q", view.LastSyncLabel)
	}

	// Nil account returns early without transactions.
	view, err = handler.buildView(req, nil, from, to, pageOptions{})
	if err != nil {
		t.Fatalf("buildView nil account: %v", err)
	}
	if view.Account != nil || view.TotalCount != 0 {
		t.Fatalf("expected empty view for nil account, got %+v", view)
	}
}

func TestParseDateRange(t *testing.T) {
	now := memberTestNow()
	cases := []struct {
		name     string
		target   string
		wantFrom string
		wantTo   string
		wantErr  string
	}{
		{name: "defaults to last 30 days", target: "/leden/beer-en-pas", wantFrom: "2026-11-21", wantTo: "2026-12-20"},
		{name: "explicit range", target: "/leden/beer-en-pas?from=2026-01-01&to=2026-02-01", wantFrom: "2026-01-01", wantTo: "2026-02-01"},
		{name: "dutch input range", target: "/leden/beer-en-pas?from=01-01-2026&to=01-02-2026", wantFrom: "2026-01-01", wantTo: "2026-02-01"},
		{name: "from only", target: "/leden/beer-en-pas?from=2026-12-05", wantFrom: "2026-12-05", wantTo: "2026-12-20"},
		{name: "to only", target: "/leden/beer-en-pas?to=2026-12-05", wantFrom: "2026-11-21", wantTo: "2026-12-05"},
		{name: "invalid from", target: "/leden/beer-en-pas?from=foo&to=2026-12-05", wantFrom: "2026-11-21", wantTo: "2026-12-20", wantErr: "Kies een geldige startdatum."},
		{name: "invalid to", target: "/leden/beer-en-pas?from=2026-12-05&to=bar", wantFrom: "2026-11-21", wantTo: "2026-12-20", wantErr: "Kies een geldige einddatum."},
		{name: "reversed", target: "/leden/beer-en-pas?from=2026-12-05&to=2026-12-01", wantFrom: "2026-11-21", wantTo: "2026-12-20", wantErr: "De einddatum mag niet voor de startdatum liggen."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			from, to, err := parseDateRange(req, now)
			if from.Format("2006-01-02") != tc.wantFrom || to.Format("2006-01-02") != tc.wantTo {
				t.Fatalf("range = %s..%s, want %s..%s", from.Format("2006-01-02"), to.Format("2006-01-02"), tc.wantFrom, tc.wantTo)
			}
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			} else if err == nil || err.Error() != tc.wantErr {
				t.Fatalf("error = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestExportPersonalCSVFullRangeHeadersAndValidation(t *testing.T) {
	beerStore := beerfake.NewStore()
	account := seedMemberAccount(t, beerStore, 100, uintPtr(501), "Jan", 0, false, time.Time{})
	txs := make([]store.BeerTransaction, 0, 502)
	for i := 0; i < 502; i++ {
		txs = append(txs, store.BeerTransaction{
			AccountID:        account.ID,
			PosItemID:        int64(i + 1),
			OrderedAt:        time.Date(2026, 12, 20, 12, 0, 0, 0, beerdomain.Amsterdam()),
			ArticleName:      "Pils",
			Quantity:         1,
			SinglePriceCents: 250,
			AmountCents:      250,
		})
	}
	txs[0].ArticleName = "=SUM(A1:A2)"
	seedMemberDay(t, beerStore, "2026-12-20", txs...)
	seedMemberDay(t, beerStore, "2026-12-01", store.BeerTransaction{
		AccountID:        account.ID,
		PosItemID:        9999,
		ArticleName:      "Cola",
		Quantity:         2,
		SinglePriceCents: 150,
		AmountCents:      300,
	})

	handler := newMemberTestHandler(beerStore, nil, nil)
	user := &store.User{ID: 7, Username: "daan.visser", DebtorNumber: uintPtr(501), UserType: "lid"}
	req := memberRequest(http.MethodGet, "/leden/beer-en-pas/export.csv?from=2026-12-01&to=2026-12-20", user)
	rec := httptest.NewRecorder()
	handler.ExportPersonalCSV(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/csv; charset=utf-8" {
		t.Fatalf("unexpected content type %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); cd != `attachment; filename="beer-daanvisser-2026-12-01-tot-2026-12-20.csv"` {
		t.Fatalf("unexpected content disposition %q", cd)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("expected nosniff header")
	}
	records := readCSVExport(t, rec)
	if len(records) != 504 {
		t.Fatalf("expected header + 503 rows in full export, got %d", len(records))
	}
	if records[0][0] != "Kassadag" || records[0][5] != "Bedrag" {
		t.Fatalf("unexpected header: %#v", records[0])
	}
	if records[1][0] != "01-12-2026" || records[1][2] != "Cola" || records[1][5] != "3,00" {
		t.Fatalf("unexpected first exported row: %#v", records[1])
	}
	if records[2][2] != "'=SUM(A1:A2)" || records[2][4] != "2,50" || records[2][5] != "2,50" {
		t.Fatalf("unexpected protected formula row: %#v", records[2])
	}

	// Empty username falls back to lid-<id> in the filename.
	fallbackUser := &store.User{ID: 7, Username: "  ", DebtorNumber: uintPtr(501), UserType: "lid"}
	req = memberRequest(http.MethodGet, "/leden/beer-en-pas/export.csv?from=2026-12-01&to=2026-12-20", fallbackUser)
	rec = httptest.NewRecorder()
	handler.ExportPersonalCSV(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for fallback username, got %d", rec.Code)
	}
	if cd := rec.Header().Get("Content-Disposition"); cd != `attachment; filename="beer-lid-7-2026-12-01-tot-2026-12-20.csv"` {
		t.Fatalf("unexpected fallback filename %q", cd)
	}

	// Missing user, missing account and invalid ranges are rejected.
	rec = httptest.NewRecorder()
	handler.ExportPersonalCSV(rec, httptest.NewRequest(http.MethodGet, "/leden/beer-en-pas/export.csv", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without user, got %d", rec.Code)
	}

	for _, debtor := range []*uint{nil, uintPtr(999)} {
		req = memberRequest(http.MethodGet, "/leden/beer-en-pas/export.csv", &store.User{ID: 7, DebtorNumber: debtor})
		rec = httptest.NewRecorder()
		handler.ExportPersonalCSV(rec, req)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "Geen BEER-account gevonden") {
			t.Fatalf("expected 404 without account, got %d: %s", rec.Code, rec.Body.String())
		}
	}

	invalidRanges := []struct {
		query string
		want  string
	}{
		{"?from=foo&to=2026-12-20", "Kies een geldige startdatum."},
		{"?from=2026-12-01&to=bar", "Kies een geldige einddatum."},
		{"?from=2026-12-20&to=2026-12-01", "De einddatum mag niet voor de startdatum liggen."},
	}
	for _, tc := range invalidRanges {
		req = memberRequest(http.MethodGet, "/leden/beer-en-pas/export.csv"+tc.query, user)
		rec = httptest.NewRecorder()
		handler.ExportPersonalCSV(rec, req)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("expected 400 with %q, got %d: %s", tc.want, rec.Code, rec.Body.String())
		}
	}
}

func TestGroupPageAuthorizationAndRendering(t *testing.T) {
	beerStore := beerfake.NewStore()
	groupAccount := seedMemberAccount(t, beerStore, 200, uintPtr(601), "Com Activiteiten", -250, true, time.Date(2026, 12, 20, 10, 16, 0, 0, beerdomain.Amsterdam()))
	seedMemberDay(t, beerStore, "2026-12-20", store.BeerTransaction{
		AccountID:        groupAccount.ID,
		PosItemID:        1,
		OrderedAt:        time.Date(2026, 12, 20, 22, 0, 0, 0, beerdomain.Amsterdam()),
		ArticleName:      "Groepsbiertje",
		Quantity:         3,
		SinglePriceCents: 200,
		AmountCents:      600,
	})
	groups := &memberGroupStore{groups: map[uint]store.Group{
		5: {ID: 5, Name: "Activiteitencommissie", Prefix: "Com", DebtorNumber: uintPtr(601)},
		6: {ID: 6, Name: "Zonder rekening", Prefix: "Com"},
	}}
	groupUsers := &memberGroupUserStore{memberships: []store.GroupUser{
		{GroupID: 5, UserID: 7, Function: "penningmeester", Status: "lid"},
		{GroupID: 5, UserID: 8, Function: "penningmeester", Status: "oud_lid"},
		{GroupID: 5, UserID: 9, Function: "voorzitter", Status: "lid"},
	}}
	handler := newMemberTestHandler(beerStore, groups, groupUsers)

	treasurer := &store.User{ID: 7, UserType: "lid"}
	req := withGroupParam(memberRequest(http.MethodGet, "/leden/beer-en-pas/groep/5", treasurer), "5")
	rec := httptest.NewRecorder()
	handler.Group(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for active treasurer, got %d: %s", rec.Code, rec.Body.String())
	}
	body := html.UnescapeString(rec.Body.String())
	for _, want := range []string{
		`src="/static/img/soosieteit.jpg"`,
		`action="/leden/beer-en-pas"`,
		`name="beer"`,
		`value="persoonlijk"`,
		`value="groep-5"`,
		"Com Activiteitencommissie",
		`/leden/beer-en-pas/groep/5/export.csv?from=2026-11-21&to=2026-12-20`,
		"Huidig saldo:",
		"-€ 2,50",
		"Laatst bijgewerkt:",
		"20-12-2026 10:16",
		"Groepsbiertje",
		"3",
		"€ 6,00",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in group BEER page", want)
		}
	}
	for _, forbidden := range []string{"601", "Debiteurnummer", "Terug naar je eigen overzicht", "BEER en pas —"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("did not expect %q in group BEER page", forbidden)
		}
	}

	// Admin may view any group account without being treasurer.
	req = withGroupParam(memberRequest(http.MethodGet, "/leden/beer-en-pas/groep/5", &store.User{ID: 1, UserType: "admin"}), "5")
	rec = httptest.NewRecorder()
	handler.Group(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for admin, got %d: %s", rec.Code, rec.Body.String())
	}

	// Inactive treasurer, non-treasurer and regular member are forbidden.
	for _, userID := range []uint{8, 9, 10} {
		req = withGroupParam(memberRequest(http.MethodGet, "/leden/beer-en-pas/groep/5", &store.User{ID: userID, UserType: "lid"}), "5")
		rec = httptest.NewRecorder()
		handler.Group(rec, req)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "Forbidden") {
			t.Fatalf("user %d: expected 403, got %d: %s", userID, rec.Code, rec.Body.String())
		}
	}

	// Invalid or unknown group IDs.
	req = withGroupParam(memberRequest(http.MethodGet, "/leden/beer-en-pas/groep/abc", treasurer), "abc")
	rec = httptest.NewRecorder()
	handler.Group(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Ongeldige groep") {
		t.Fatalf("expected 400 for invalid group id, got %d: %s", rec.Code, rec.Body.String())
	}
	req = withGroupParam(memberRequest(http.MethodGet, "/leden/beer-en-pas/groep/0", treasurer), "0")
	rec = httptest.NewRecorder()
	handler.Group(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for zero group id, got %d", rec.Code)
	}
	req = withGroupParam(memberRequest(http.MethodGet, "/leden/beer-en-pas/groep/999", treasurer), "999")
	rec = httptest.NewRecorder()
	handler.Group(rec, req)
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "Groep niet gevonden") {
		t.Fatalf("expected 404 for missing group, got %d: %s", rec.Code, rec.Body.String())
	}

	// No user.
	req = withGroupParam(memberRequest(http.MethodGet, "/leden/beer-en-pas/groep/5", nil), "5")
	rec = httptest.NewRecorder()
	handler.Group(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without user, got %d", rec.Code)
	}

	// Treasurer error from store.
	groupUsers.treasurerErr = errors.New("db stuk")
	req = withGroupParam(memberRequest(http.MethodGet, "/leden/beer-en-pas/groep/5", treasurer), "5")
	rec = httptest.NewRecorder()
	handler.Group(rec, req)
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "Error checking group access") {
		t.Fatalf("expected 500 on treasurer check error, got %d: %s", rec.Code, rec.Body.String())
	}
	groupUsers.treasurerErr = nil

	// Group without a linked debtor number shows an empty state.
	groupUsers.memberships = append(groupUsers.memberships, store.GroupUser{GroupID: 6, UserID: 7, Function: "penningmeester", Status: "lid"})
	req = withGroupParam(memberRequest(http.MethodGet, "/leden/beer-en-pas/groep/6", treasurer), "6")
	rec = httptest.NewRecorder()
	handler.Group(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for group without account, got %d", rec.Code)
	}
	if !strings.Contains(html.UnescapeString(rec.Body.String()), "Voor deze groep is nog geen BEER-rekening gekoppeld.") {
		t.Fatalf("expected empty group account message")
	}

	// Invalid date range renders inline error and default range.
	req = withGroupParam(memberRequest(http.MethodGet, "/leden/beer-en-pas/groep/5?from=bad&to=2026-12-20", treasurer), "5")
	rec = httptest.NewRecorder()
	handler.Group(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with inline error, got %d", rec.Code)
	}
	body = rec.Body.String()
	if !strings.Contains(body, "Kies een geldige startdatum.") || !strings.Contains(body, `value="2026-11-21"`) {
		t.Fatalf("expected inline date error and fallback values on group page")
	}
}

func TestMemberBeerSelectionAndHTMXPartial(t *testing.T) {
	beerStore := beerfake.NewStore()
	personalAccount := seedMemberAccount(t, beerStore, 100, uintPtr(501), "Jan", 1234, false, time.Date(2026, 12, 20, 10, 16, 0, 0, beerdomain.Amsterdam()))
	groupAccount := seedMemberAccount(t, beerStore, 200, uintPtr(601), "Com Activiteiten", -250, true, time.Date(2026, 12, 20, 10, 17, 0, 0, beerdomain.Amsterdam()))
	seedMemberDay(t, beerStore, "2026-12-20",
		store.BeerTransaction{AccountID: personalAccount.ID, PosItemID: 1, ArticleName: "Persoonlijk biertje", Quantity: 1, SinglePriceCents: 250, AmountCents: 250},
		store.BeerTransaction{AccountID: groupAccount.ID, PosItemID: 2, ArticleName: "Groepsbiertje", Quantity: 2, SinglePriceCents: 200, AmountCents: 400},
	)
	groups := &memberGroupStore{groups: map[uint]store.Group{
		5: {ID: 5, Name: "Activiteitencommissie", Prefix: "Com", DebtorNumber: uintPtr(601)},
		6: {ID: 6, Name: "Geheime groep", Prefix: "Com", DebtorNumber: uintPtr(602)},
	}}
	groupUsers := &memberGroupUserStore{memberships: []store.GroupUser{
		{GroupID: 5, UserID: 7, Function: "penningmeester", Status: "lid"},
	}}
	handler := newMemberTestHandler(beerStore, groups, groupUsers)
	user := &store.User{ID: 7, DebtorNumber: uintPtr(501), UserType: "lid"}

	t.Run("dropdown selection renders group account", func(t *testing.T) {
		req := memberRequest(http.MethodGet, "/leden/beer-en-pas?beer=groep-5&from=2026-12-20&to=2026-12-20", user)
		rec := httptest.NewRecorder()
		handler.Personal(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		body := html.UnescapeString(rec.Body.String())
		for _, want := range []string{
			`value="groep-5" selected`,
			"Com Activiteitencommissie",
			"Groepsbiertje",
			"-€ 2,50",
			`/leden/beer-en-pas/groep/5/export.csv?from=2026-12-20&to=2026-12-20`,
			"1 regels",
			"€ 4,00",
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("expected %q in group-selected page", want)
			}
		}
		if strings.Contains(body, "Persoonlijk biertje") {
			t.Fatalf("did not expect personal transaction in group selection")
		}
	})

	t.Run("htmx request returns only results partial", func(t *testing.T) {
		req := memberRequest(http.MethodGet, "/leden/beer-en-pas?beer=groep-5&from=2026-12-20&to=2026-12-20", user)
		req.Header.Set("HX-Request", "true")
		rec := httptest.NewRecorder()
		handler.Personal(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		body := html.UnescapeString(rec.Body.String())
		for _, want := range []string{
			"Huidig saldo:",
			"-€ 2,50",
			"Laatst bijgewerkt:",
			"20-12-2026 10:17",
			"Groepsbiertje",
			`/leden/beer-en-pas/groep/5/export.csv?from=2026-12-20&to=2026-12-20`,
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("expected %q in HTMX results partial", want)
			}
		}
		for _, notWant := range []string{
			"<!DOCTYPE html>",
			`id="beer-results"`,
			`id="beer-filter-form"`,
			`name="beer"`,
			`src="/static/img/soosieteit.jpg"`,
			"Persoonlijk biertje",
		} {
			if strings.Contains(body, notWant) {
				t.Fatalf("did not expect %q in HTMX results partial", notWant)
			}
		}
	})

	t.Run("htmx request can switch back to personal", func(t *testing.T) {
		req := memberRequest(http.MethodGet, "/leden/beer-en-pas?beer=persoonlijk&from=2026-12-20&to=2026-12-20", user)
		req.Header.Set("HX-Request", "true")
		rec := httptest.NewRecorder()
		handler.Personal(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		body := html.UnescapeString(rec.Body.String())
		if !strings.Contains(body, "Persoonlijk biertje") || !strings.Contains(body, "€ 12,34") || !strings.Contains(body, `/leden/beer-en-pas/export.csv?from=2026-12-20&to=2026-12-20`) {
			t.Fatalf("expected personal results, got %q", body)
		}
		if strings.Contains(body, "Groepsbiertje") {
			t.Fatalf("did not expect group transaction in personal results")
		}
	})

	t.Run("unauthorized unknown and invalid selections", func(t *testing.T) {
		req := memberRequest(http.MethodGet, "/leden/beer-en-pas?beer=groep-6", user)
		rec := httptest.NewRecorder()
		handler.Personal(rec, req)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "Forbidden") {
			t.Fatalf("expected 403 for unauthorized group, got %d: %s", rec.Code, rec.Body.String())
		}

		req = memberRequest(http.MethodGet, "/leden/beer-en-pas?beer=groep-999", user)
		rec = httptest.NewRecorder()
		handler.Personal(rec, req)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "Groep niet gevonden") {
			t.Fatalf("expected 404 for missing group, got %d: %s", rec.Code, rec.Body.String())
		}

		for _, raw := range []string{"onbekend", "groep-abc", "groep-0"} {
			req = memberRequest(http.MethodGet, "/leden/beer-en-pas?beer="+raw, user)
			rec = httptest.NewRecorder()
			handler.Personal(rec, req)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Ongeldige BEER-selectie") {
				t.Fatalf("expected 400 for invalid selection %q, got %d: %s", raw, rec.Code, rec.Body.String())
			}
		}
	})
}

func TestExportGroupCSVAuthorizationFilenameAndValidation(t *testing.T) {
	beerStore := beerfake.NewStore()
	groupAccount := seedMemberAccount(t, beerStore, 200, uintPtr(601), "Com Activiteiten", 0, true, time.Time{})
	seedMemberDay(t, beerStore, "2026-12-20", store.BeerTransaction{
		AccountID:        groupAccount.ID,
		PosItemID:        1,
		OrderedAt:        time.Date(2026, 12, 20, 22, 0, 0, 0, beerdomain.Amsterdam()),
		ArticleName:      "Groepsbiertje",
		Quantity:         2,
		SinglePriceCents: 200,
		AmountCents:      400,
	})
	groups := &memberGroupStore{groups: map[uint]store.Group{
		5: {ID: 5, Name: "Activiteitencommissie", Prefix: "Com", DebtorNumber: uintPtr(601)},
		6: {ID: 6, Name: "Zonder rekening", Prefix: "Com"},
	}}
	groupUsers := &memberGroupUserStore{memberships: []store.GroupUser{
		{GroupID: 5, UserID: 7, Function: "penningmeester", Status: "lid"},
		{GroupID: 6, UserID: 7, Function: "penningmeester", Status: "lid"},
	}}
	handler := newMemberTestHandler(beerStore, groups, groupUsers)
	treasurer := &store.User{ID: 7, UserType: "lid"}

	req := withGroupParam(memberRequest(http.MethodGet, "/leden/beer-en-pas/groep/5/export.csv?from=2026-12-01&to=2026-12-31", treasurer), "5")
	rec := httptest.NewRecorder()
	handler.ExportGroupCSV(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if cd := rec.Header().Get("Content-Disposition"); cd != `attachment; filename="beer-groep-5-com-activiteitencommissie-2026-12-01-tot-2026-12-31.csv"` {
		t.Fatalf("unexpected group filename %q", cd)
	}
	records := readCSVExport(t, rec)
	if len(records) != 2 || records[1][2] != "Groepsbiertje" || records[1][5] != "4,00" {
		t.Fatalf("unexpected group CSV records: %#v", records)
	}

	// Admin may export group CSV as well.
	req = withGroupParam(memberRequest(http.MethodGet, "/leden/beer-en-pas/groep/5/export.csv?from=2026-12-01&to=2026-12-31", &store.User{ID: 1, UserType: "admin"}), "5")
	rec = httptest.NewRecorder()
	handler.ExportGroupCSV(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for admin group export, got %d", rec.Code)
	}

	// Non-treasurer gets 403.
	req = withGroupParam(memberRequest(http.MethodGet, "/leden/beer-en-pas/groep/5/export.csv", &store.User{ID: 8, UserType: "lid"}), "5")
	rec = httptest.NewRecorder()
	handler.ExportGroupCSV(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-treasurer, got %d", rec.Code)
	}

	// Group without account gets 404.
	req = withGroupParam(memberRequest(http.MethodGet, "/leden/beer-en-pas/groep/6/export.csv", treasurer), "6")
	rec = httptest.NewRecorder()
	handler.ExportGroupCSV(rec, req)
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "Geen BEER-account gevonden") {
		t.Fatalf("expected 404 for group without account, got %d: %s", rec.Code, rec.Body.String())
	}

	// Invalid date range gets 400.
	for _, tc := range []struct {
		query string
		want  string
	}{
		{"?from=bad&to=2026-12-31", "Kies een geldige startdatum."},
		{"?from=2026-12-01&to=bad", "Kies een geldige einddatum."},
		{"?from=2026-12-31&to=2026-12-01", "De einddatum mag niet voor de startdatum liggen."},
	} {
		req = withGroupParam(memberRequest(http.MethodGet, "/leden/beer-en-pas/groep/5/export.csv"+tc.query, treasurer), "5")
		rec = httptest.NewRecorder()
		handler.ExportGroupCSV(rec, req)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("expected 400 with %q, got %d: %s", tc.want, rec.Code, rec.Body.String())
		}
	}

	// No user gets 401.
	req = withGroupParam(memberRequest(http.MethodGet, "/leden/beer-en-pas/groep/5/export.csv", nil), "5")
	rec = httptest.NewRecorder()
	handler.ExportGroupCSV(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without user, got %d", rec.Code)
	}
}
