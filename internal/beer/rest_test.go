package beer

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestRESTClient(t *testing.T, baseURL string) *RESTClient {
	t.Helper()
	client, err := NewRESTClient(RESTConfig{
		BaseURL:  baseURL,
		Database: "DEMO",
		Username: "gebruiker",
		Password: "geheim&<>",
		AppToken: "token-123",
		AppName:  "TestApp",
		Timeout:  2 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewRESTClient: %v", err)
	}
	return client
}

func TestNewRESTClientValidatesConfig(t *testing.T) {
	client, err := NewRESTClient(RESTConfig{
		BaseURL:  " http://pos.example:3064/api/ ",
		Database: " DEMO ",
		Username: " gebruiker ",
		Password: "geheim",
		AppToken: " token-123 ",
	})
	if err != nil {
		t.Fatalf("NewRESTClient: %v", err)
	}
	if client.baseURL != "http://pos.example:3064/api/v1/DEMO" {
		t.Fatalf("baseURL = %q, want %q", client.baseURL, "http://pos.example:3064/api/v1/DEMO")
	}
	if client.cfg.AppName != "SintJansbrug" || client.cfg.Timeout != 2*time.Minute {
		t.Fatalf("unexpected defaults: app=%q timeout=%v", client.cfg.AppName, client.cfg.Timeout)
	}
	if client.cfg.Username != "gebruiker" || client.cfg.AppToken != "token-123" {
		t.Fatalf("expected trimmed credentials, got %+v", client.cfg)
	}

	sslClient, err := NewRESTClient(RESTConfig{
		BaseURL:  "https://pos.example/shield/api",
		Database: "Mijn DB",
		Username: "u",
		Password: "p",
		AppToken: "t",
	})
	if err != nil {
		t.Fatalf("NewRESTClient shield: %v", err)
	}
	if sslClient.baseURL != "https://pos.example/shield/api/v1/Mijn%20DB" {
		t.Fatalf("unexpected shield baseURL %q", sslClient.baseURL)
	}

	valid := RESTConfig{
		BaseURL:  "http://pos.example:3064/api",
		Database: "DEMO",
		Username: "u",
		Password: "p",
		AppToken: "t",
	}
	cases := []struct {
		name    string
		mutate  func(*RESTConfig)
		wantErr string
	}{
		{name: "missing url", mutate: func(c *RESTConfig) { c.BaseURL = "" }, wantErr: "POS_URL is niet ingesteld"},
		{name: "invalid scheme", mutate: func(c *RESTConfig) { c.BaseURL = "ftp://pos.example/api" }, wantErr: "POS_URL is geen geldige http(s)-URL"},
		{name: "malformed url", mutate: func(c *RESTConfig) { c.BaseURL = "not a url" }, wantErr: "POS_URL is geen geldige http(s)-URL"},
		{name: "query in url", mutate: func(c *RESTConfig) { c.BaseURL = "http://pos.example:3064/api?x=1" }, wantErr: "POS_URL mag geen query of fragment bevatten"},
		{name: "fragment in url", mutate: func(c *RESTConfig) { c.BaseURL = "http://pos.example:3064/api#x" }, wantErr: "POS_URL mag geen query of fragment bevatten"},
		{name: "soap url", mutate: func(c *RESTConfig) { c.BaseURL = "https://pos.example:3063/shield/tpapi/soap/ITPAPIPOS" }, wantErr: "POS_URL is een SOAP/WSDL-adres"},
		{name: "wsdl url", mutate: func(c *RESTConfig) { c.BaseURL = "http://pos.example:3063/wsdl/ITPAPIPOS" }, wantErr: "POS_URL is een SOAP/WSDL-adres"},
		{name: "missing database", mutate: func(c *RESTConfig) { c.Database = "  " }, wantErr: "POS_DATABASE is niet ingesteld"},
		{name: "missing username", mutate: func(c *RESTConfig) { c.Username = " " }, wantErr: "POS-inloggegevens zijn niet volledig ingesteld"},
		{name: "missing password", mutate: func(c *RESTConfig) { c.Password = "" }, wantErr: "POS-inloggegevens zijn niet volledig ingesteld"},
		{name: "missing app token", mutate: func(c *RESTConfig) { c.AppToken = " " }, wantErr: "POS-inloggegevens zijn niet volledig ingesteld"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := valid
			tc.mutate(&cfg)
			if _, err := NewRESTClient(cfg); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error %q, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestRESTClientGetClientsRequestAndParsing(t *testing.T) {
	response := `[
		{"id":65000353067,"number":101,"name":"Jan Jansen","accountBalance":12.34,"sharedAccountAssigned":false,"sharedAccountName":"","active":true},
		{"id":65000353068,"number":102,"name":"Piet","accountBalance":-4.5,"sharedAccountAssigned":true,"sharedAccountName":"Huis A","active":false},
		{"id":65000353069,"number":0,"name":"  ","accountBalance":0,"sharedAccountAssigned":false},
		{"id":65000353070,"number":-3,"name":"Zonder actief","accountBalance":7.5,"sharedAccountAssigned":false},
		{"id":0,"number":99,"name":"Ongeldig","accountBalance":1}
	]`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != "/api/v1/DEMO/client" {
			t.Errorf("path = %q, want /api/v1/DEMO/client", r.URL.Path)
		}
		if r.URL.RawQuery != "" {
			t.Errorf("unexpected query %q", r.URL.RawQuery)
		}
		user, pass, ok := r.BasicAuth()
		if !ok || user != "gebruiker" || pass != "geheim&<>" {
			t.Errorf("unexpected basic auth user=%q pass=%q ok=%v", user, pass, ok)
		}
		if got := r.Header.Get("AppToken"); got != "token-123:TestApp" {
			t.Errorf("AppToken = %q, want %q", got, "token-123:TestApp")
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(server.Close)

	client := newTestRESTClient(t, server.URL+"/api")
	clients, err := client.GetClients(context.Background())
	if err != nil {
		t.Fatalf("GetClients: %v", err)
	}
	if len(clients) != 4 {
		t.Fatalf("expected 4 clients, got %d: %+v", len(clients), clients)
	}
	if got := clients[0]; got.ID != 65000353067 || got.Number != 101 || got.Name != "Jan Jansen" || got.AccountBalance != 12.34 || got.IsSharedAccount || !got.IsActive {
		t.Fatalf("unexpected first client: %+v", got)
	}
	if got := clients[1]; got.ID != 65000353068 || got.Number != 102 || got.Name != "Huis A" || got.AccountBalance != -4.5 || !got.IsSharedAccount || got.IsActive {
		t.Fatalf("unexpected shared client: %+v", got)
	}
	if got := clients[2]; got.ID != 65000353069 || got.Number != 0 || got.Name != "POS-account 65000353069" || !got.IsActive {
		t.Fatalf("unexpected fallback client: %+v", got)
	}
	if got := clients[3]; got.ID != 65000353070 || got.Number != 0 || got.Name != "Zonder actief" || !got.IsActive {
		t.Fatalf("unexpected client with missing active flag: %+v", got)
	}
}

func TestRESTClientGetArticlesRequestAndParsing(t *testing.T) {
	response := `[
		{"id":5,"name":"Bier","number":1,"salesAreaId":5000000208,"departmentId":5000000170,"hqId":"bier"},
		{"id":6,"name":"  "},
		{"id":0,"name":"Ongeldig"},
		{"id":7,"name":" Cola "}
	]`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/DEMO/article-short" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.URL.RawQuery != "" {
			t.Errorf("unexpected query %q", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(server.Close)

	client := newTestRESTClient(t, server.URL+"/api")
	articles, err := client.GetArticles(context.Background())
	if err != nil {
		t.Fatalf("GetArticles: %v", err)
	}
	if len(articles) != 3 {
		t.Fatalf("expected 3 articles, got %d: %+v", len(articles), articles)
	}
	if articles[0].ID != 5 || articles[0].Name != "Bier" || articles[1].ID != 6 || articles[1].Name != "Artikel 6" || articles[2].ID != 7 || articles[2].Name != "Cola" {
		t.Fatalf("unexpected articles: %+v", articles)
	}
}

func TestRESTClientGetTurnoverLinesRequestAndParsing(t *testing.T) {
	response := `[
		{
			"id":9001,
			"openDateTime":"2026-12-20T11:00:00",
			"clientId":101,
			"orders":[
				{"id":8001,"dateTime":"2026-12-20T21:00:00","items":[
					{"id":7001,"articleId":5,"quantity":2,"singlePrice":2.5,"price":5.0},
					{"id":7002,"articleId":0,"quantity":1,"singlePrice":1.0,"price":1.0}
				]},
				{"id":8002,"dateTime":"","items":[
					{"id":7003,"articleId":6,"quantity":2,"singlePrice":1.25}
				]}
			]
		},
		{
			"id":9002,
			"openDateTime":"2026-12-20T12:00:00+01:00",
			"clientId":0,
			"orders":[{"id":1,"dateTime":"2026-12-20T12:00:00+01:00","items":[{"id":1,"articleId":5,"quantity":1,"singlePrice":1,"price":1}]}]
		},
		{
			"id":9003,
			"openDateTime":"2026-12-20T12:12:00.500+01:00",
			"clientId":102,
			"orders":[{"id":8003,"dateTime":"2026-12-20T20:00:00.123456","items":[
				{"id":7004,"articleId":7,"quantity":1,"singlePrice":0,"price":0}
			]}]
		}
	]`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/DEMO/turnover-transaction" {
			t.Errorf("path = %q", r.URL.Path)
		}
		query := r.URL.Query()
		if query.Get("from") != "2026-12-20T09:00:00Z" {
			t.Errorf("from = %q, want 2026-12-20T09:00:00Z", query.Get("from"))
		}
		if query.Get("till") != "2026-12-21T09:00:00Z" {
			t.Errorf("till = %q, want 2026-12-21T09:00:00Z", query.Get("till"))
		}
		if query.Get("paidOnly") != "true" {
			t.Errorf("paidOnly = %q, want true", query.Get("paidOnly"))
		}
		if _, ok := query["salesAreaId"]; ok {
			t.Errorf("did not expect salesAreaId parameter, got %q", query.Get("salesAreaId"))
		}
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(server.Close)

	client := newTestRESTClient(t, server.URL+"/api")
	from := time.Date(2026, 12, 20, 10, 0, 0, 0, Amsterdam())
	lines, err := client.GetTurnoverLines(context.Background(), from, from.AddDate(0, 0, 1), true)
	if err != nil {
		t.Fatalf("GetTurnoverLines: %v", err)
	}
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d: %+v", len(lines), lines)
	}
	wantFirst := POSTurnoverLine{
		TransactionID: 9001, OrderID: 8001, ItemID: 7001, ClientID: 101, ArticleID: 5,
		Quantity: 2, SinglePrice: 2.5, Price: 5.0,
		OrderedAt: time.Date(2026, 12, 20, 21, 0, 0, 0, Amsterdam()),
	}
	if lines[0].TransactionID != wantFirst.TransactionID || lines[0].OrderID != wantFirst.OrderID || lines[0].ItemID != wantFirst.ItemID ||
		lines[0].ClientID != wantFirst.ClientID || lines[0].ArticleID != wantFirst.ArticleID || lines[0].Quantity != wantFirst.Quantity ||
		lines[0].SinglePrice != wantFirst.SinglePrice || lines[0].Price != wantFirst.Price || !lines[0].OrderedAt.Equal(wantFirst.OrderedAt) {
		t.Fatalf("unexpected first line: %+v, want %+v", lines[0], wantFirst)
	}
	openAt := time.Date(2026, 12, 20, 11, 0, 0, 0, Amsterdam())
	if lines[1].TransactionID != 9001 || lines[1].OrderID != 8002 || lines[1].ItemID != 7003 || lines[1].ClientID != 101 ||
		lines[1].ArticleID != 6 || lines[1].Quantity != 2 || lines[1].SinglePrice != 1.25 || lines[1].Price != 2.5 || !lines[1].OrderedAt.Equal(openAt) {
		t.Fatalf("unexpected fallback-date/price line: %+v, want OrderedAt %v", lines[1], openAt)
	}
	if lines[2].TransactionID != 9003 || lines[2].OrderID != 8003 || lines[2].ItemID != 7004 || lines[2].ClientID != 102 ||
		lines[2].ArticleID != 7 || lines[2].Quantity != 1 || lines[2].SinglePrice != 0 || lines[2].Price != 0 ||
		!lines[2].OrderedAt.Equal(time.Date(2026, 12, 20, 20, 0, 0, 123456000, Amsterdam())) {
		t.Fatalf("unexpected explicit zero-price line: %+v", lines[2])
	}
}

func TestRESTClientGetTurnoverLinesOmitsPaidOnlyWhenFalse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := r.URL.Query()["paidOnly"]; ok {
			t.Errorf("did not expect paidOnly parameter, got %q", r.URL.Query().Get("paidOnly"))
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	t.Cleanup(server.Close)

	client := newTestRESTClient(t, server.URL+"/api")
	from := time.Date(2026, 7, 1, 10, 0, 0, 0, Amsterdam())
	lines, err := client.GetTurnoverLines(context.Background(), from, from.AddDate(0, 0, 1), false)
	if err != nil {
		t.Fatalf("GetTurnoverLines: %v", err)
	}
	if len(lines) != 0 {
		t.Fatalf("expected no lines, got %+v", lines)
	}
}

func TestRESTClientErrors(t *testing.T) {
	t.Run("unauthorized JSON error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"Unauthorized"}`))
		}))
		t.Cleanup(server.Close)
		client := newTestRESTClient(t, server.URL+"/api")
		_, err := client.GetClients(context.Background())
		if err == nil || !strings.Contains(err.Error(), "POS GetClients: HTTP 401: Unauthorized") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("wrong database", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"Wrong DB name 'DEMO'"}`))
		}))
		t.Cleanup(server.Close)
		client := newTestRESTClient(t, server.URL+"/api")
		_, err := client.GetArticles(context.Background())
		if err == nil || !strings.Contains(err.Error(), "POS GetArticles: HTTP 404: Wrong DB name 'DEMO'") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("plain text HTTP error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte("upstream\n down"))
		}))
		t.Cleanup(server.Close)
		client := newTestRESTClient(t, server.URL+"/api")
		_, err := client.GetClients(context.Background())
		if err == nil || !strings.Contains(err.Error(), "POS GetClients: HTTP 502: upstream down") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("malformed JSON response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("<not-json"))
		}))
		t.Cleanup(server.Close)
		client := newTestRESTClient(t, server.URL+"/api")
		_, err := client.GetClients(context.Background())
		if err == nil || !strings.Contains(err.Error(), "geen geldige JSON") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("invalid client payload", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`[{"id":"abc"}]`))
		}))
		t.Cleanup(server.Close)
		client := newTestRESTClient(t, server.URL+"/api")
		_, err := client.GetClients(context.Background())
		if err == nil || !strings.Contains(err.Error(), "POS-antwoord GetClients is geen geldige JSON") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("invalid turnover date", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`[{"id":12,"openDateTime":"gisteren","clientId":1,"orders":[]}]`))
		}))
		t.Cleanup(server.Close)
		client := newTestRESTClient(t, server.URL+"/api")
		_, err := client.GetTurnoverLines(context.Background(), time.Now(), time.Now().Add(time.Hour), true)
		if err == nil || !strings.Contains(err.Error(), "POS-transactie 12: ongeldig POS-tijdstip") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("connection failure", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		url := server.URL
		server.Close()
		client := newTestRESTClient(t, url+"/api")
		_, err := client.GetClients(context.Background())
		if err == nil || !strings.Contains(err.Error(), "GetClients mislukt") {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}
