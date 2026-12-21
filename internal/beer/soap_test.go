package beer

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

type soapCapture struct {
	mu     sync.Mutex
	bodies []string
	action []string
}

func newSOAPTestServer(t *testing.T, capture *soapCapture, status int, response string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request: %v", err)
		}
		if capture != nil {
			capture.mu.Lock()
			capture.bodies = append(capture.bodies, string(body))
			capture.action = append(capture.action, r.Header.Get("SOAPAction"))
			capture.mu.Unlock()
		}
		if ct := r.Header.Get("Content-Type"); !strings.Contains(ct, "text/xml") {
			t.Errorf("unexpected content type %q", ct)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(server.Close)
	return server
}

func newTestSOAPClient(t *testing.T, url string) *SOAPClient {
	t.Helper()
	client, err := NewSOAPClient(SOAPConfig{
		URL:      url,
		Username: "gebruiker",
		Password: "geheim&<>",
		AppToken: "token-123",
		AppName:  "TestApp",
		Timeout:  2 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewSOAPClient: %v", err)
	}
	return client
}

func TestNewSOAPClientValidatesConfig(t *testing.T) {
	valid := SOAPConfig{URL: "https://pos.example/soap", Username: "u", Password: "p", AppToken: "t"}
	client, err := NewSOAPClient(valid)
	if err != nil {
		t.Fatalf("expected valid config, got %v", err)
	}
	if client.cfg.AppName != "SintJansbrug" || client.cfg.Timeout != 2*time.Minute {
		t.Fatalf("expected defaults, got app=%q timeout=%v", client.cfg.AppName, client.cfg.Timeout)
	}

	invalid := []SOAPConfig{
		{Username: "u", Password: "p", AppToken: "t"},
		{URL: "ftp://pos.example", Username: "u", Password: "p", AppToken: "t"},
		{URL: "not a url", Username: "u", Password: "p", AppToken: "t"},
		{URL: "https://pos.example", Password: "p", AppToken: "t"},
		{URL: "https://pos.example", Username: "u", AppToken: "t"},
		{URL: "https://pos.example", Username: "u", Password: "p"},
	}
	for i, cfg := range invalid {
		if _, err := NewSOAPClient(cfg); err == nil {
			t.Fatalf("case %d: expected validation error for %+v", i, cfg)
		}
	}
}

func TestSOAPClientGetClientsRequestAndParsing(t *testing.T) {
	capture := &soapCapture{}
	response := `<?xml version="1.0"?>
<SOAP-ENV:Envelope xmlns:SOAP-ENV="http://schemas.xmlsoap.org/soap/envelope/">
  <SOAP-ENV:Body>
    <NS1:GetClientsResponse xmlns:NS1="urn:TPAPIPosIntfU-ITPAPIPOS">
      <return>
        <ReturnCode>0</ReturnCode>
        <ReturnMessage>ok</ReturnMessage>
        <Clients>
          <item>
            <Id>65000353067</Id>
            <Number>101</Number>
            <Name>Jan Jansen</Name>
            <AccountBalance>12.5</AccountBalance>
            <IsSharedAccount>false</IsSharedAccount>
            <SharedAccount></SharedAccount>
            <Extra>
              <item><Key>is_active</Key><Value>1</Value></item>
            </Extra>
          </item>
          <item>
            <Id>65000353068</Id>
            <Number>202</Number>
            <Name>Commissie</Name>
            <AccountBalance>25,75</AccountBalance>
            <IsSharedAccount>true</IsSharedAccount>
            <SharedAccount>Gedeelde BEER-rekening</SharedAccount>
            <Extra>
              <item><Key>is_active</Key><Value>0</Value></item>
            </Extra>
          </item>
          <item>
            <Id>0</Id>
            <Number>999</Number>
            <Name>Wordt overgeslagen</Name>
          </item>
          <item>
            <Id>65000353069</Id>
            <Number></Number>
            <Name></Name>
            <AccountBalance>0</AccountBalance>
            <IsSharedAccount>false</IsSharedAccount>
          </item>
        </Clients>
      </return>
    </NS1:GetClientsResponse>
  </SOAP-ENV:Body>
</SOAP-ENV:Envelope>`
	server := newSOAPTestServer(t, capture, http.StatusOK, response)
	client := newTestSOAPClient(t, server.URL)

	clients, err := client.GetClients(context.Background())
	if err != nil {
		t.Fatalf("GetClients: %v", err)
	}
	if len(capture.bodies) != 1 {
		t.Fatalf("expected 1 request, got %d", len(capture.bodies))
	}
	body := capture.bodies[0]
	for _, want := range []string{
		`<urn:GetClients`,
		`xsi:type="urn1:TGetClientsRequest"`,
		`<Password xsi:type="xsd:string">geheim&amp;&lt;&gt;</Password>`,
		`<UserName xsi:type="xsd:string">gebruiker</UserName>`,
		`<AppToken xsi:type="xsd:string">token-123</AppToken>`,
		`<AppName xsi:type="xsd:string">TestApp</AppName>`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected request body to contain %q, got %s", want, body)
		}
	}
	if !strings.Contains(capture.action[0], "#GetClients") {
		t.Fatalf("unexpected SOAPAction %q", capture.action[0])
	}

	if len(clients) != 3 {
		t.Fatalf("expected 3 clients (zero id skipped), got %d: %+v", len(clients), clients)
	}
	first := clients[0]
	if first.ID != 65000353067 || first.Number != 101 || first.Name != "Jan Jansen" || first.AccountBalance != 12.5 || first.IsSharedAccount || !first.IsActive {
		t.Fatalf("unexpected first client: %+v", first)
	}
	second := clients[1]
	if second.ID != 65000353068 || second.Number != 202 || second.Name != "Gedeelde BEER-rekening" || second.AccountBalance != 25.75 || !second.IsSharedAccount || second.IsActive {
		t.Fatalf("unexpected shared client: %+v", second)
	}
	third := clients[2]
	if third.ID != 65000353069 || third.Number != 0 || third.Name != "POS-account 65000353069" || !third.IsActive {
		t.Fatalf("unexpected fallback client: %+v", third)
	}
}

func TestSOAPClientGetClientsInvalidData(t *testing.T) {
	cases := []struct {
		name string
		item string
	}{
		{name: "invalid id", item: `<item><Id>abc</Id><Number>1</Number></item>`},
		{name: "negative number", item: `<item><Id>1</Id><Number>-1</Number></item>`},
		{name: "invalid balance", item: `<item><Id>1</Id><Number>1</Number><AccountBalance>veel</AccountBalance></item>`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := `<SOAP-ENV:Envelope xmlns:SOAP-ENV="http://schemas.xmlsoap.org/soap/envelope/"><SOAP-ENV:Body><GetClientsResponse><return><ReturnCode>0</ReturnCode><Clients>` + tc.item + `</Clients></return></GetClientsResponse></SOAP-ENV:Body></SOAP-ENV:Envelope>`
			server := newSOAPTestServer(t, nil, http.StatusOK, response)
			client := newTestSOAPClient(t, server.URL)
			if _, err := client.GetClients(context.Background()); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestSOAPClientGetArticlesRequestAndParsing(t *testing.T) {
	capture := &soapCapture{}
	response := `<SOAP-ENV:Envelope xmlns:SOAP-ENV="http://schemas.xmlsoap.org/soap/envelope/"><SOAP-ENV:Body><GetArticlesResponse><return>
<ReturnCode>0</ReturnCode><ReturnMessage>ok</ReturnMessage>
<Articles>
  <item><ArticleId>5</ArticleId><ArticleName>Bier</ArticleName></item>
  <item><ArticleId>6</ArticleId><ArticleName>  </ArticleName></item>
  <item><ArticleId>0</ArticleId><ArticleName>Ongeldig</ArticleName></item>
</Articles>
</return></GetArticlesResponse></SOAP-ENV:Body></SOAP-ENV:Envelope>`
	server := newSOAPTestServer(t, capture, http.StatusOK, response)
	client := newTestSOAPClient(t, server.URL)

	articles, err := client.GetArticles(context.Background())
	if err != nil {
		t.Fatalf("GetArticles: %v", err)
	}
	if !strings.Contains(capture.bodies[0], `TGetArticlesRequest`) {
		t.Fatalf("expected TGetArticlesRequest, got %s", capture.bodies[0])
	}
	if len(articles) != 2 {
		t.Fatalf("expected 2 articles, got %+v", articles)
	}
	if articles[0].ID != 5 || articles[0].Name != "Bier" {
		t.Fatalf("unexpected article: %+v", articles[0])
	}
	if articles[1].ID != 6 || articles[1].Name != "Artikel 6" {
		t.Fatalf("expected fallback article name, got %+v", articles[1])
	}
}

func TestSOAPClientGetTurnoverLinesRequestAndParsing(t *testing.T) {
	capture := &soapCapture{}
	response := `<SOAP-ENV:Envelope xmlns:SOAP-ENV="http://schemas.xmlsoap.org/soap/envelope/"><SOAP-ENV:Body><GetDetailedTurnoverReportResponse><return>
<ReturnCode>0</ReturnCode><ReturnMessage>ok</ReturnMessage>
<Data>
  <item>
    <Id>9001</Id>
    <OpenDateTime>2026-12-20T11:00:00.000+01:00</OpenDateTime>
    <ClientId>101</ClientId>
    <Orders>
      <item>
        <Id>8001</Id>
        <DateTime>2026-12-20T12:30:00.000+01:00</DateTime>
        <Items>
          <item>
            <Id>7001</Id>
            <ArticleId>5</ArticleId>
            <Quantity>2</Quantity>
            <SinglePrice>3.25</SinglePrice>
            <Price>6.5</Price>
          </item>
          <item>
            <Id>7002</Id>
            <ArticleId>6</ArticleId>
            <Quantity>3</Quantity>
            <SinglePrice>1,50</SinglePrice>
            <Price></Price>
          </item>
          <item>
            <Id>7003</Id>
            <ArticleId>0</ArticleId>
            <Quantity>1</Quantity>
            <SinglePrice>9</SinglePrice>
            <Price>9</Price>
          </item>
        </Items>
      </item>
      <item>
        <Id>8002</Id>
        <DateTime></DateTime>
        <Items>
          <item>
            <Id>7004</Id>
            <ArticleId>7</ArticleId>
            <Quantity>1</Quantity>
            <SinglePrice>2.00</SinglePrice>
            <Price>2.00</Price>
          </item>
        </Items>
      </item>
    </Orders>
  </item>
  <item>
    <Id>9002</Id>
    <OpenDateTime>2026-12-20T11:00:00+01:00</OpenDateTime>
    <ClientId>0</ClientId>
    <Orders><item><Id>1</Id><Items><item><Id>1</Id><ArticleId>5</ArticleId><Quantity>1</Quantity><SinglePrice>1</SinglePrice><Price>1</Price></item></Items></item></Orders>
  </item>
</Data>
</return></GetDetailedTurnoverReportResponse></SOAP-ENV:Body></SOAP-ENV:Envelope>`
	server := newSOAPTestServer(t, capture, http.StatusOK, response)
	client := newTestSOAPClient(t, server.URL)

	from := time.Date(2026, 12, 20, 10, 0, 0, 0, Amsterdam())
	till := from.AddDate(0, 0, 1)
	lines, err := client.GetTurnoverLines(context.Background(), from, till, true)
	if err != nil {
		t.Fatalf("GetTurnoverLines: %v", err)
	}

	if len(capture.bodies) != 1 {
		t.Fatalf("expected 1 request, got %d", len(capture.bodies))
	}
	body := capture.bodies[0]
	for _, want := range []string{
		`<urn:GetDetailedTurnoverReport`,
		`xsi:type="urn1:TGetDetailedTurnoverReportRequest"`,
		`<From xsi:type="xsd:dateTime">2026-12-20T10:00:00+01:00</From>`,
		`<Till xsi:type="xsd:dateTime">2026-12-21T10:00:00+01:00</Till>`,
		`<SalesAreaId xsi:type="xsd:long">0</SalesAreaId>`,
		`<Key xsi:type="xsd:string">OnlyPaid</Key>`,
		`<Value xsi:type="xsd:string">1</Value>`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected request body to contain %q, got %s", want, body)
		}
	}
	if !strings.Contains(capture.action[0], "#GetDetailedTurnoverReport") {
		t.Fatalf("unexpected SOAPAction %q", capture.action[0])
	}

	if len(lines) != 3 {
		t.Fatalf("expected 3 turnover lines (client 0 and article 0 skipped), got %d: %+v", len(lines), lines)
	}
	first := lines[0]
	if first.TransactionID != 9001 || first.OrderID != 8001 || first.ItemID != 7001 || first.ClientID != 101 || first.ArticleID != 5 || first.Quantity != 2 || first.SinglePrice != 3.25 || first.Price != 6.5 {
		t.Fatalf("unexpected first line: %+v", first)
	}
	if got := first.OrderedAt.In(Amsterdam()).Format("2006-01-02 15:04"); got != "2026-12-20 12:30" {
		t.Fatalf("unexpected ordered time %q", got)
	}
	second := lines[1]
	if second.Price != 4.5 || second.SinglePrice != 1.5 {
		t.Fatalf("expected blank price to fall back to single*quantity, got %+v", second)
	}
	third := lines[2]
	if third.OrderID != 8002 || third.ArticleID != 7 || third.Price != 2 {
		t.Fatalf("unexpected third line: %+v", third)
	}
	if got := third.OrderedAt.In(Amsterdam()).Format("2006-01-02 15:04"); got != "2026-12-20 11:00" {
		t.Fatalf("expected blank order date to fall back to transaction open date, got %q", got)
	}
}

func TestSOAPClientOnlyPaidFalseOmitsExtra(t *testing.T) {
	capture := &soapCapture{}
	response := `<SOAP-ENV:Envelope xmlns:SOAP-ENV="http://schemas.xmlsoap.org/soap/envelope/"><SOAP-ENV:Body><GetDetailedTurnoverReportResponse><return><ReturnCode>0</ReturnCode><ReturnMessage>ok</ReturnMessage><Data></Data></return></GetDetailedTurnoverReportResponse></SOAP-ENV:Body></SOAP-ENV:Envelope>`
	server := newSOAPTestServer(t, capture, http.StatusOK, response)
	client := newTestSOAPClient(t, server.URL)

	from := time.Date(2026, 7, 1, 10, 0, 0, 0, Amsterdam())
	if _, err := client.GetTurnoverLines(context.Background(), from, from.AddDate(0, 0, 1), false); err != nil {
		t.Fatalf("GetTurnoverLines: %v", err)
	}
	if strings.Contains(capture.bodies[0], "OnlyPaid") {
		t.Fatalf("expected no OnlyPaid extra when onlyPaid is false, got %s", capture.bodies[0])
	}
	// Summer time must be serialised with the +02:00 offset.
	if !strings.Contains(capture.bodies[0], `<From xsi:type="xsd:dateTime">2026-07-01T10:00:00+02:00</From>`) {
		t.Fatalf("expected Amsterdam summer offset in request, got %s", capture.bodies[0])
	}
}

func TestSOAPClientHandlesFaultsAndErrorCodes(t *testing.T) {
	t.Run("SOAP fault over HTTP 500", func(t *testing.T) {
		fault := `<SOAP-ENV:Envelope xmlns:SOAP-ENV="http://schemas.xmlsoap.org/soap/envelope/"><SOAP-ENV:Body><SOAP-ENV:Fault><faultcode>SOAP-ENV:Server</faultcode><faultstring>Kassa niet bereikbaar</faultstring></SOAP-ENV:Fault></SOAP-ENV:Body></SOAP-ENV:Envelope>`
		server := newSOAPTestServer(t, nil, http.StatusInternalServerError, fault)
		client := newTestSOAPClient(t, server.URL)
		_, err := client.GetClients(context.Background())
		if err == nil || !strings.Contains(err.Error(), "HTTP 500") || !strings.Contains(err.Error(), "Kassa niet bereikbaar") {
			t.Fatalf("expected HTTP + SOAP fault error, got %v", err)
		}
	})

	t.Run("SOAP fault over HTTP 200", func(t *testing.T) {
		fault := `<SOAP-ENV:Envelope xmlns:SOAP-ENV="http://schemas.xmlsoap.org/soap/envelope/"><SOAP-ENV:Body><SOAP-ENV:Fault><faultcode>fout</faultcode><faultstring></faultstring></SOAP-ENV:Fault></SOAP-ENV:Body></SOAP-ENV:Envelope>`
		server := newSOAPTestServer(t, nil, http.StatusOK, fault)
		client := newTestSOAPClient(t, server.URL)
		_, err := client.GetArticles(context.Background())
		if err == nil || !strings.Contains(err.Error(), "SOAP-fout") || !strings.Contains(err.Error(), "fout") {
			t.Fatalf("expected SOAP fault error, got %v", err)
		}
	})

	t.Run("HTTP error without fault", func(t *testing.T) {
		server := newSOAPTestServer(t, nil, http.StatusBadGateway, "upstream down")
		client := newTestSOAPClient(t, server.URL)
		_, err := client.GetClients(context.Background())
		if err == nil || !strings.Contains(err.Error(), "HTTP 502") {
			t.Fatalf("expected HTTP error, got %v", err)
		}
	})

	t.Run("non-zero return code", func(t *testing.T) {
		response := `<SOAP-ENV:Envelope xmlns:SOAP-ENV="http://schemas.xmlsoap.org/soap/envelope/"><SOAP-ENV:Body><GetDetailedTurnoverReportResponse><return><ReturnCode>17</ReturnCode><ReturnMessage>Ongeldige periode</ReturnMessage></return></GetDetailedTurnoverReportResponse></SOAP-ENV:Body></SOAP-ENV:Envelope>`
		server := newSOAPTestServer(t, nil, http.StatusOK, response)
		client := newTestSOAPClient(t, server.URL)
		_, err := client.GetTurnoverLines(context.Background(), time.Now(), time.Now().Add(time.Hour), true)
		if err == nil || !strings.Contains(err.Error(), "foutcode 17") || !strings.Contains(err.Error(), "Ongeldige periode") {
			t.Fatalf("expected return code error, got %v", err)
		}
	})

	t.Run("unexpected response element", func(t *testing.T) {
		response := `<SOAP-ENV:Envelope xmlns:SOAP-ENV="http://schemas.xmlsoap.org/soap/envelope/"><SOAP-ENV:Body><SomethingElse/></SOAP-ENV:Body></SOAP-ENV:Envelope>`
		server := newSOAPTestServer(t, nil, http.StatusOK, response)
		client := newTestSOAPClient(t, server.URL)
		_, err := client.GetArticles(context.Background())
		if err == nil || !strings.Contains(err.Error(), "onverwacht POS-antwoord") {
			t.Fatalf("expected unexpected response error, got %v", err)
		}
	})

	t.Run("malformed XML", func(t *testing.T) {
		server := newSOAPTestServer(t, nil, http.StatusOK, "<not-xml")
		client := newTestSOAPClient(t, server.URL)
		_, err := client.GetClients(context.Background())
		if err == nil || !strings.Contains(err.Error(), "geldige SOAP") {
			t.Fatalf("expected XML error, got %v", err)
		}
	})

	t.Run("connection failure", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		url := server.URL
		server.Close()
		client := newTestSOAPClient(t, url)
		_, err := client.GetClients(context.Background())
		if err == nil || !strings.Contains(err.Error(), "GetClients mislukt") {
			t.Fatalf("expected transport error, got %v", err)
		}
	})
}

const getClientsResponseForWSDL = `<?xml version="1.0" encoding="UTF-8"?>
<SOAP-ENV:Envelope xmlns:SOAP-ENV="http://schemas.xmlsoap.org/soap/envelope/">
  <SOAP-ENV:Body>
    <NS1:GetClientsResponse xmlns:NS1="urn:TPAPIPosIntfU-ITPAPIPOS">
      <return>
        <ReturnCode>0</ReturnCode>
        <ReturnMessage>ok</ReturnMessage>
        <Clients>
          <item>
            <Id>100</Id><Number>501</Number><Name>Jan</Name>
            <AccountBalance>12.5</AccountBalance><IsSharedAccount>false</IsSharedAccount>
          </item>
        </Clients>
      </return>
    </NS1:GetClientsResponse>
  </SOAP-ENV:Body>
</SOAP-ENV:Envelope>`

func wsdlWithAddress(address string) string {
	return `<?xml version="1.0"?>
<wsdl:definitions xmlns:wsdl="http://schemas.xmlsoap.org/wsdl/" xmlns:soap="http://schemas.xmlsoap.org/wsdl/soap/" xmlns:tns="http://tpapipos.com/" name="ITPAPIPOSservice" targetNamespace="http://tpapipos.com/">
  <wsdl:service name="ITPAPIPOSservice">
    <wsdl:port name="ITPAPIPOSPort" binding="tns:ITPAPIPOSbinding">
      <soap:address location="` + address + `"/>
    </wsdl:port>
  </wsdl:service>
</wsdl:definitions>`
}

func TestSOAPClientResolvesWSDLURL(t *testing.T) {
	var mu sync.Mutex
	getCount := 0
	var postPaths []string
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/wsdl/ITPAPIPOS":
			if r.Method != http.MethodGet {
				t.Errorf("expected GET for WSDL, got %s", r.Method)
			}
			mu.Lock()
			getCount++
			mu.Unlock()
			_, _ = w.Write([]byte(wsdlWithAddress(server.URL + "/soap/ITPAPIPOS")))
		case "/soap/ITPAPIPOS":
			if r.Method != http.MethodPost {
				t.Errorf("expected POST for SOAP, got %s", r.Method)
			}
			if ct := r.Header.Get("Content-Type"); !strings.Contains(ct, "text/xml") {
				t.Errorf("unexpected content type %q", ct)
			}
			if action := r.Header.Get("SOAPAction"); action != `"urn:TPAPIPosIntfU-ITPAPIPOS#GetClients"` {
				t.Errorf("unexpected SOAPAction %q", action)
			}
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), "GetClients") {
				t.Errorf("expected GetClients request, got %s", body)
			}
			mu.Lock()
			postPaths = append(postPaths, r.URL.Path)
			mu.Unlock()
			_, _ = w.Write([]byte(getClientsResponseForWSDL))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	client := newTestSOAPClient(t, server.URL+"/wsdl/ITPAPIPOS")
	for i := 0; i < 2; i++ {
		clients, err := client.GetClients(context.Background())
		if err != nil {
			t.Fatalf("GetClients run %d: %v", i, err)
		}
		if len(clients) != 1 || clients[0].ID != 100 || clients[0].Number != 501 || clients[0].Name != "Jan" || clients[0].AccountBalance != 12.5 {
			t.Fatalf("unexpected clients run %d: %+v", i, clients)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	if getCount != 1 {
		t.Fatalf("expected WSDL to be fetched once and cached, got %d GETs", getCount)
	}
	if len(postPaths) != 2 {
		t.Fatalf("expected 2 POSTs to resolved SOAP endpoint, got %v", postPaths)
	}
	for _, path := range postPaths {
		if path != "/soap/ITPAPIPOS" {
			t.Fatalf("expected POST to /soap/ITPAPIPOS, got %q", path)
		}
	}
}

func TestSOAPClientResolvesWSDLURLFromResponse(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		switch r.URL.Path {
		case "/ITPAPIPOS":
			if r.Method != http.MethodPost {
				t.Errorf("expected POST, got %s", r.Method)
			}
			_, _ = w.Write([]byte(wsdlWithAddress(server.URL + "/soap/ITPAPIPOS")))
		case "/soap/ITPAPIPOS":
			if r.Method != http.MethodPost {
				t.Errorf("expected POST, got %s", r.Method)
			}
			_, _ = w.Write([]byte(getClientsResponseForWSDL))
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	client := newTestSOAPClient(t, server.URL+"/ITPAPIPOS")
	for i := 0; i < 2; i++ {
		clients, err := client.GetClients(context.Background())
		if err != nil {
			t.Fatalf("GetClients run %d: %v", i, err)
		}
		if len(clients) != 1 || clients[0].Number != 501 {
			t.Fatalf("unexpected clients run %d: %+v", i, clients)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	want := []string{"/ITPAPIPOS", "/soap/ITPAPIPOS", "/soap/ITPAPIPOS"}
	if len(paths) != len(want) {
		t.Fatalf("request paths = %v, want %v", paths, want)
	}
	for i := range want {
		if paths[i] != want[i] {
			t.Fatalf("request path %d = %q, want %q (all: %v)", i, paths[i], want[i], paths)
		}
	}
}

func TestSOAPClientWSDLErrors(t *testing.T) {
	t.Run("wsdl without address", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`<wsdl:definitions xmlns:wsdl="http://schemas.xmlsoap.org/wsdl/"><wsdl:service name="s"><wsdl:port name="p"/></wsdl:service></wsdl:definitions>`))
		}))
		t.Cleanup(server.Close)
		client := newTestSOAPClient(t, server.URL+"/wsdl/ITPAPIPOS")
		_, err := client.GetClients(context.Background())
		if err == nil || !strings.Contains(err.Error(), "geen geldig SOAP-adres") {
			t.Fatalf("expected missing address error, got %v", err)
		}
	})

	t.Run("wsdl HTTP error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		t.Cleanup(server.Close)
		client := newTestSOAPClient(t, server.URL+"/wsdl/ITPAPIPOS")
		_, err := client.GetClients(context.Background())
		if err == nil || !strings.Contains(err.Error(), "POS-WSDL: HTTP 500") {
			t.Fatalf("expected WSDL HTTP error, got %v", err)
		}
	})

	t.Run("wsdl malformed XML", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("<not-wsdl"))
		}))
		t.Cleanup(server.Close)
		client := newTestSOAPClient(t, server.URL+"/wsdl/ITPAPIPOS")
		_, err := client.GetClients(context.Background())
		if err == nil || !strings.Contains(err.Error(), "geen geldige XML") {
			t.Fatalf("expected malformed WSDL error, got %v", err)
		}
	})

	t.Run("response wsdl without address", func(t *testing.T) {
		server := newSOAPTestServer(t, nil, http.StatusOK, `<definitions xmlns="http://schemas.xmlsoap.org/wsdl/"><service name="s"><port name="p"/></service></definitions>`)
		client := newTestSOAPClient(t, server.URL+"/ITPAPIPOS")
		_, err := client.GetClients(context.Background())
		if err == nil || !strings.Contains(err.Error(), "geen geldig SOAP-adres") {
			t.Fatalf("expected missing address error, got %v", err)
		}
	})

	t.Run("resolved endpoint returns wsdl again", func(t *testing.T) {
		var server *httptest.Server
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(wsdlWithAddress(server.URL + "/ITPAPIPOS")))
		}))
		t.Cleanup(server.Close)
		client := newTestSOAPClient(t, server.URL+"/ITPAPIPOS")
		_, err := client.GetClients(context.Background())
		if err == nil || !strings.Contains(err.Error(), "WSDL ontvangen in plaats van SOAP-antwoord") {
			t.Fatalf("expected repeated WSDL error, got %v", err)
		}
	})
}

func TestWSDLURLDetection(t *testing.T) {
	cases := []struct {
		raw  string
		want bool
	}{
		{raw: "http://pos.example:3063/wsdl/ITPAPIPOS", want: true},
		{raw: "http://pos.example:3063/WSDL/ITPAPIPOS", want: true},
		{raw: "http://pos.example:3063/ITPAPIPOS?wsdl", want: true},
		{raw: "http://pos.example:3063/service.wsdl", want: true},
		{raw: "http://pos.example:3063/soap/ITPAPIPOS", want: false},
		{raw: "http://pos.example:3063/ITPAPIPOS", want: false},
	}
	for _, tc := range cases {
		parsed, err := url.Parse(tc.raw)
		if err != nil {
			t.Fatalf("url.Parse(%q): %v", tc.raw, err)
		}
		if got := isWSDLURL(parsed); got != tc.want {
			t.Fatalf("isWSDLURL(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}
}

func TestSOAPClientTurnoverInvalidValues(t *testing.T) {
	cases := []struct {
		name string
		data string
	}{
		{
			name: "invalid client id",
			data: `<item><Id>1</Id><OpenDateTime>2026-12-20T11:00:00+01:00</OpenDateTime><ClientId>abc</ClientId></item>`,
		},
		{
			name: "invalid transaction id",
			data: `<item><Id>abc</Id><OpenDateTime>2026-12-20T11:00:00+01:00</OpenDateTime><ClientId>1</ClientId></item>`,
		},
		{
			name: "invalid open date",
			data: `<item><Id>1</Id><OpenDateTime>gisteren</OpenDateTime><ClientId>1</ClientId></item>`,
		},
		{
			name: "invalid order id",
			data: `<item><Id>1</Id><OpenDateTime>2026-12-20T11:00:00+01:00</OpenDateTime><ClientId>1</ClientId><Orders><item><Id>abc</Id></item></Orders></item>`,
		},
		{
			name: "invalid order date",
			data: `<item><Id>1</Id><OpenDateTime>2026-12-20T11:00:00+01:00</OpenDateTime><ClientId>1</ClientId><Orders><item><Id>2</Id><DateTime>ooit</DateTime></item></Orders></item>`,
		},
		{
			name: "invalid article id",
			data: `<item><Id>1</Id><OpenDateTime>2026-12-20T11:00:00+01:00</OpenDateTime><ClientId>1</ClientId><Orders><item><Id>2</Id><Items><item><Id>3</Id><ArticleId>abc</ArticleId></item></Items></item></Orders></item>`,
		},
		{
			name: "invalid item id",
			data: `<item><Id>1</Id><OpenDateTime>2026-12-20T11:00:00+01:00</OpenDateTime><ClientId>1</ClientId><Orders><item><Id>2</Id><Items><item><Id>abc</Id><ArticleId>5</ArticleId></item></Items></item></Orders></item>`,
		},
		{
			name: "invalid quantity",
			data: `<item><Id>1</Id><OpenDateTime>2026-12-20T11:00:00+01:00</OpenDateTime><ClientId>1</ClientId><Orders><item><Id>2</Id><Items><item><Id>3</Id><ArticleId>5</ArticleId><Quantity>veel</Quantity></item></Items></item></Orders></item>`,
		},
		{
			name: "invalid single price",
			data: `<item><Id>1</Id><OpenDateTime>2026-12-20T11:00:00+01:00</OpenDateTime><ClientId>1</ClientId><Orders><item><Id>2</Id><Items><item><Id>3</Id><ArticleId>5</ArticleId><SinglePrice>veel</SinglePrice></item></Items></item></Orders></item>`,
		},
		{
			name: "invalid price",
			data: `<item><Id>1</Id><OpenDateTime>2026-12-20T11:00:00+01:00</OpenDateTime><ClientId>1</ClientId><Orders><item><Id>2</Id><Items><item><Id>3</Id><ArticleId>5</ArticleId><Price>veel</Price></item></Items></item></Orders></item>`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response := `<SOAP-ENV:Envelope xmlns:SOAP-ENV="http://schemas.xmlsoap.org/soap/envelope/"><SOAP-ENV:Body><GetDetailedTurnoverReportResponse><return><ReturnCode>0</ReturnCode><Data>` + tc.data + `</Data></return></GetDetailedTurnoverReportResponse></SOAP-ENV:Body></SOAP-ENV:Envelope>`
			server := newSOAPTestServer(t, nil, http.StatusOK, response)
			client := newTestSOAPClient(t, server.URL)
			if _, err := client.GetTurnoverLines(context.Background(), time.Now(), time.Now().Add(time.Hour), true); err == nil {
				t.Fatalf("expected parse error for %s", tc.name)
			}
		})
	}
}

func TestSOAPParsingHelpers(t *testing.T) {
	if got, err := parsePOSDateTime("2026-12-20T12:30:00+01:00"); err != nil || got.Format(time.RFC3339) != "2026-12-20T12:30:00+01:00" {
		t.Fatalf("parsePOSDateTime RFC3339 = %v, %v", got, err)
	}
	if got, err := parsePOSDateTime("2026-12-20T12:30:00.000+01:00"); err != nil || got.Minute() != 30 {
		t.Fatalf("parsePOSDateTime millis = %v, %v", got, err)
	}
	if got, err := parsePOSDateTime("2026-12-20 12:30:00"); err != nil || got.Hour() != 12 {
		t.Fatalf("parsePOSDateTime space layout = %v, %v", got, err)
	}
	if got, err := parsePOSDateTime(""); err != nil || !got.IsZero() {
		t.Fatalf("expected zero time for empty input, got %v, %v", got, err)
	}
	if _, err := parsePOSDateTime("morgen"); err == nil {
		t.Fatalf("expected error for invalid date time")
	}

	if got, err := parsePOSDecimal("12,50"); err != nil || got != 12.5 {
		t.Fatalf("parsePOSDecimal comma = %v, %v", got, err)
	}
	if got, err := parsePOSDecimal(""); err != nil || got != 0 {
		t.Fatalf("parsePOSDecimal empty = %v, %v", got, err)
	}
	if _, err := parsePOSDecimal("x"); err == nil {
		t.Fatalf("expected decimal error")
	}

	if got, err := parsePOSInt64(" 42 "); err != nil || got != 42 {
		t.Fatalf("parsePOSInt64 = %v, %v", got, err)
	}
	if got, err := parsePOSUint("7"); err != nil || got != 7 {
		t.Fatalf("parsePOSUint = %v, %v", got, err)
	}
	if _, err := parsePOSUint("-1"); err == nil {
		t.Fatalf("expected negative uint error")
	}
	if got, err := parsePOSInt("3"); err != nil || got != 3 {
		t.Fatalf("parsePOSInt = %v, %v", got, err)
	}
	if _, err := parsePOSInt("x"); err == nil {
		t.Fatalf("expected int error")
	}

	for _, raw := range []string{"true", "TRUE", "1", "yes", "ja"} {
		if !parsePOSBool(raw) {
			t.Fatalf("expected %q to be true", raw)
		}
	}
	for _, raw := range []string{"false", "0", "", "nee"} {
		if parsePOSBool(raw) {
			t.Fatalf("expected %q to be false", raw)
		}
	}

	if !clientIsActive(nil) {
		t.Fatalf("expected client active by default")
	}
	if clientIsActive([]extraXML{{Key: "IS_ACTIVE", Value: " 0 "}}) {
		t.Fatalf("expected is_active=0 to mark client inactive")
	}
	if !clientIsActive([]extraXML{{Key: "other", Value: "0"}}) {
		t.Fatalf("expected unrelated extra key to leave client active")
	}

	// Request XML escapes special characters in values.
	body := buildSOAPRequest("Methode", "TRequest", SOAPConfig{Username: "u&u", Password: "p<p>", AppToken: "t", AppName: "a"}, []soapField{{name: "From", value: "x&y", kind: "xsd:string"}}, []soapExtra{{key: "OnlyPaid", value: "1"}})
	xmlBody := body.String()
	for _, want := range []string{"u&amp;u", "p&lt;p&gt;", "x&amp;y", "OnlyPaid", `soapenc:arrayType="urn1:TExtraInfo[1]"`} {
		if !strings.Contains(xmlBody, want) {
			t.Fatalf("expected %q in built request, got %s", want, xmlBody)
		}
	}
}
