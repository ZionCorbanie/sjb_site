package beer

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	soapNamespace     = "urn:TPAPIPosIntfU-ITPAPIPOS"
	soapTypeNamespace = "urn:TPAPIPosIntfU"
)

// SOAPConfig configures the deprecated legacy TPAPI-POS SOAP interface.
// Production integrations use RESTClient instead.
type SOAPConfig struct {
	URL        string
	Username   string
	Password   string
	AppToken   string
	AppName    string
	Timeout    time.Duration
	HTTPClient *http.Client
}

type SOAPClient struct {
	cfg    SOAPConfig
	client *http.Client

	mu         sync.Mutex
	endpoint   string
	wsdlSource bool
}

func NewSOAPClient(cfg SOAPConfig) (*SOAPClient, error) {
	cfg.URL = strings.TrimSpace(cfg.URL)
	if cfg.URL == "" {
		return nil, errors.New("POS_URL is niet ingesteld")
	}
	parsed, err := url.Parse(cfg.URL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, errors.New("POS_URL is geen geldige http(s)-URL")
	}
	if strings.TrimSpace(cfg.Username) == "" || cfg.Password == "" || strings.TrimSpace(cfg.AppToken) == "" {
		return nil, errors.New("POS-inloggegevens zijn niet volledig ingesteld")
	}
	if cfg.AppName == "" {
		cfg.AppName = "SintJansbrug"
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultPOSHTTPTimeout
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: cfg.Timeout}
	}
	return &SOAPClient{cfg: cfg, client: client, wsdlSource: isWSDLURL(parsed)}, nil
}

type soapField struct {
	name  string
	value string
	kind  string
}

type soapExtra struct {
	key   string
	value string
}

func (c *SOAPClient) call(ctx context.Context, method string, requestType string, fields []soapField, extras []soapExtra) ([]byte, error) {
	body := buildSOAPRequest(method, requestType, c.cfg, fields, extras)

	endpoint, err := c.endpointFor(ctx)
	if err != nil {
		return nil, fmt.Errorf("POS-verzoek %s: %w", method, err)
	}
	data, err := c.postSOAP(ctx, endpoint, body, method)
	if err != nil {
		return nil, err
	}
	if looksLikeWSDL(data) {
		resolved, err := parseWSDLEndpoint(data)
		if err != nil {
			return nil, fmt.Errorf("POS-verzoek %s: %w", method, err)
		}
		if resolved == endpoint {
			return nil, fmt.Errorf("POS-verzoek %s: WSDL ontvangen in plaats van SOAP-antwoord", method)
		}
		c.setEndpoint(resolved)
		data, err = c.postSOAP(ctx, resolved, body, method)
		if err != nil {
			return nil, err
		}
		if looksLikeWSDL(data) {
			return nil, fmt.Errorf("POS-verzoek %s: WSDL ontvangen in plaats van SOAP-antwoord", method)
		}
	}
	return data, nil
}

func (c *SOAPClient) endpointFor(ctx context.Context) (string, error) {
	c.mu.Lock()
	cached := c.endpoint
	c.mu.Unlock()
	if cached != "" {
		return cached, nil
	}
	if !c.wsdlSource {
		return c.cfg.URL, nil
	}
	endpoint, err := c.fetchWSDLEndpoint(ctx, c.cfg.URL)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	if c.endpoint == "" {
		c.endpoint = endpoint
	}
	endpoint = c.endpoint
	c.mu.Unlock()
	return endpoint, nil
}

func (c *SOAPClient) setEndpoint(endpoint string) {
	c.mu.Lock()
	c.endpoint = endpoint
	c.mu.Unlock()
}

func (c *SOAPClient) fetchWSDLEndpoint(ctx context.Context, rawURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", fmt.Errorf("POS-WSDL-verzoek mislukt: %w", err)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("POS-WSDL-verzoek mislukt: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxPOSResponseSize+1))
	if err != nil {
		return "", fmt.Errorf("POS-WSDL lezen mislukt: %w", err)
	}
	if len(data) > maxPOSResponseSize {
		return "", errors.New("POS-WSDL is te groot")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("POS-WSDL: HTTP %d", resp.StatusCode)
	}
	return parseWSDLEndpoint(data)
}

func (c *SOAPClient) postSOAP(ctx context.Context, endpoint string, body *bytes.Buffer, method string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body.Bytes()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "text/xml; charset=utf-8")
	req.Header.Set("SOAPAction", `"`+soapNamespace+`#`+method+`"`)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("POS-verzoek %s mislukt: %w", method, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxPOSResponseSize+1))
	if err != nil {
		return nil, fmt.Errorf("POS-antwoord %s lezen mislukt: %w", method, err)
	}
	if len(data) > maxPOSResponseSize {
		return nil, fmt.Errorf("POS-antwoord %s is te groot", method)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if fault := parseSOAPFault(data); fault != "" {
			return nil, fmt.Errorf("POS %s: HTTP %d: %s", method, resp.StatusCode, fault)
		}
		return nil, fmt.Errorf("POS %s: HTTP %d", method, resp.StatusCode)
	}
	return data, nil
}

func isWSDLURL(parsed *url.URL) bool {
	if parsed == nil {
		return false
	}
	for key := range parsed.Query() {
		if strings.EqualFold(key, "wsdl") {
			return true
		}
	}
	path := strings.ToLower(strings.TrimSuffix(parsed.Path, "/"))
	if strings.HasSuffix(path, ".wsdl") {
		return true
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == "wsdl" {
			return true
		}
	}
	return false
}

type wsdlDefinitionsXML struct {
	Services []struct {
		Ports []struct {
			Address struct {
				Location string `xml:"location,attr"`
			} `xml:"address"`
		} `xml:"port"`
	} `xml:"service"`
}

func looksLikeWSDL(data []byte) bool {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	for {
		token, err := decoder.Token()
		if err != nil {
			return false
		}
		if start, ok := token.(xml.StartElement); ok {
			return start.Name.Local == "definitions"
		}
	}
}

func parseWSDLEndpoint(data []byte) (string, error) {
	var doc wsdlDefinitionsXML
	if err := xml.Unmarshal(data, &doc); err != nil {
		return "", fmt.Errorf("POS-WSDL is geen geldige XML: %w", err)
	}
	for _, service := range doc.Services {
		for _, port := range service.Ports {
			location := strings.TrimSpace(port.Address.Location)
			if location == "" {
				continue
			}
			parsed, err := url.Parse(location)
			if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
				continue
			}
			return location, nil
		}
	}
	return "", errors.New("POS-WSDL bevat geen geldig SOAP-adres")
}

func writeSOAPField(body *bytes.Buffer, name string, value string, kind string) {
	body.WriteString(`<` + name)
	if kind != "" {
		body.WriteString(` xsi:type="` + kind + `"`)
	}
	body.WriteString(`>`)
	_ = xml.EscapeText(body, []byte(value))
	body.WriteString(`</` + name + `>`)
}

func buildSOAPRequest(method string, requestType string, cfg SOAPConfig, fields []soapField, extras []soapExtra) *bytes.Buffer {
	body := &bytes.Buffer{}
	body.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	body.WriteString(`<soapenv:Envelope xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:xsd="http://www.w3.org/2001/XMLSchema" xmlns:soapenv="http://schemas.xmlsoap.org/soap/envelope/" xmlns:urn="` + soapNamespace + `" xmlns:urn1="` + soapTypeNamespace + `" xmlns:soapenc="http://schemas.xmlsoap.org/soap/encoding/">`)
	body.WriteString(`<soapenv:Header/><soapenv:Body>`)
	body.WriteString(`<urn:` + method + ` soapenv:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">`)
	body.WriteString(`<Request xsi:type="urn1:` + requestType + `">`)
	writeSOAPField(body, "Password", cfg.Password, "xsd:string")
	writeSOAPField(body, "UserName", cfg.Username, "xsd:string")
	writeSOAPField(body, "AppToken", cfg.AppToken, "xsd:string")
	writeSOAPField(body, "AppName", cfg.AppName, "xsd:string")
	for _, field := range fields {
		writeSOAPField(body, field.name, field.value, field.kind)
	}
	if len(extras) > 0 {
		body.WriteString(`<Extra xsi:type="urn1:TExtraInfoArray" soapenc:arrayType="urn1:TExtraInfo[` + strconv.Itoa(len(extras)) + `]">`)
		for _, extra := range extras {
			body.WriteString(`<item xsi:type="urn1:TExtraInfo">`)
			writeSOAPField(body, "Key", extra.key, "xsd:string")
			writeSOAPField(body, "Value", extra.value, "xsd:string")
			body.WriteString(`</item>`)
		}
		body.WriteString(`</Extra>`)
	}
	body.WriteString(`</Request></urn:` + method + `></soapenv:Body></soapenv:Envelope>`)
	return body
}

type soapEnvelope struct {
	Body struct {
		Fault                             *soapFault          `xml:"Fault"`
		GetClientsResponse                *soapReturnResponse `xml:"GetClientsResponse"`
		GetArticlesResponse               *soapReturnResponse `xml:"GetArticlesResponse"`
		GetDetailedTurnoverReportResponse *soapReturnResponse `xml:"GetDetailedTurnoverReportResponse"`
	} `xml:"Body"`
}

type soapFault struct {
	Code   string `xml:"faultcode"`
	String string `xml:"faultstring"`
}

type soapReturnResponse struct {
	Return struct {
		ReturnCode    string        `xml:"ReturnCode"`
		ReturnMessage string        `xml:"ReturnMessage"`
		Clients       []clientXML   `xml:"Clients>item"`
		Articles      []articleXML  `xml:"Articles>item"`
		Data          []turnoverXML `xml:"Data>item"`
	} `xml:"return"`
}

type extraXML struct {
	Key   string `xml:"Key"`
	Value string `xml:"Value"`
}

type clientXML struct {
	ID              string     `xml:"Id"`
	Number          string     `xml:"Number"`
	Name            string     `xml:"Name"`
	SharedAccount   string     `xml:"SharedAccount"`
	AccountBalance  string     `xml:"AccountBalance"`
	IsSharedAccount string     `xml:"IsSharedAccount"`
	Extra           []extraXML `xml:"Extra>item"`
}

type articleXML struct {
	ID   string `xml:"ArticleId"`
	Name string `xml:"ArticleName"`
}

type turnoverXML struct {
	ID           string     `xml:"Id"`
	OpenDateTime string     `xml:"OpenDateTime"`
	ClientID     string     `xml:"ClientId"`
	Orders       []orderXML `xml:"Orders>item"`
}

type orderXML struct {
	ID       string    `xml:"Id"`
	DateTime string    `xml:"DateTime"`
	Items    []itemXML `xml:"Items>item"`
}

type itemXML struct {
	ID          string `xml:"Id"`
	ArticleID   string `xml:"ArticleId"`
	Kind        string `xml:"Kind"`
	Quantity    string `xml:"Quantity"`
	SinglePrice string `xml:"SinglePrice"`
	Price       string `xml:"Price"`
}

func parseSOAPEnvelope(data []byte) (*soapEnvelope, error) {
	var envelope soapEnvelope
	if err := xml.Unmarshal(data, &envelope); err != nil {
		return nil, fmt.Errorf("POS-antwoord is geen geldige SOAP: %w", err)
	}
	if envelope.Body.Fault != nil {
		message := strings.TrimSpace(envelope.Body.Fault.String)
		if message == "" {
			message = strings.TrimSpace(envelope.Body.Fault.Code)
		}
		if message == "" {
			message = "onbekende SOAP-fout"
		}
		return nil, fmt.Errorf("POS SOAP-fout: %s", message)
	}
	return &envelope, nil
}

func parseSOAPFault(data []byte) string {
	var envelope struct {
		Body struct {
			Fault *soapFault `xml:"Fault"`
		} `xml:"Body"`
	}
	if err := xml.Unmarshal(data, &envelope); err != nil || envelope.Body.Fault == nil {
		return ""
	}
	if envelope.Body.Fault.String != "" {
		return envelope.Body.Fault.String
	}
	return envelope.Body.Fault.Code
}

func checkReturnCode(response *soapReturnResponse, method string) error {
	if response == nil {
		return fmt.Errorf("onverwacht POS-antwoord voor %s", method)
	}
	code := strings.TrimSpace(response.Return.ReturnCode)
	if code == "" {
		code = "0"
	}
	if code != "0" {
		message := strings.TrimSpace(response.Return.ReturnMessage)
		if message == "" {
			message = "onbekende fout"
		}
		return fmt.Errorf("POS %s gaf foutcode %s: %s", method, code, message)
	}
	return nil
}

func parsePOSDateTime(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, nil
	}
	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return parsed, nil
	}
	for _, layout := range []string{
		"2006-01-02T15:04:05.999999999-07:00",
		"2006-01-02T15:04:05-07:00",
		"2006-01-02 15:04:05",
	} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return parsed, nil
		}
	}
	// The REST API returns local datetimes without an offset.
	for _, layout := range []string{
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
	} {
		if parsed, err := time.ParseInLocation(layout, raw, Amsterdam()); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("ongeldig POS-tijdstip %q", raw)
}

func parsePOSDecimal(raw string) (float64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	raw = strings.ReplaceAll(raw, ",", ".")
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, fmt.Errorf("ongeldig POS-bedrag %q", raw)
	}
	return value, nil
}

func parsePOSInt64(raw string) (int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("ongeldig POS-getal %q", raw)
	}
	return value, nil
}

func parsePOSUint(raw string) (uint, error) {
	value, err := parsePOSInt64(raw)
	if err != nil {
		return 0, err
	}
	if value < 0 {
		return 0, fmt.Errorf("ongeldig POS-nummer %q", raw)
	}
	return uint(value), nil
}

func parsePOSInt(raw string) (int, error) {
	value, err := parsePOSInt64(raw)
	if err != nil {
		return 0, err
	}
	return int(value), nil
}

func parsePOSBool(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "1", "yes", "ja":
		return true
	default:
		return false
	}
}

func clientIsActive(extra []extraXML) bool {
	for _, item := range extra {
		if strings.EqualFold(strings.TrimSpace(item.Key), "is_active") {
			return strings.TrimSpace(item.Value) != "0"
		}
	}
	return true
}

func (c *SOAPClient) GetClients(ctx context.Context) ([]POSClient, error) {
	data, err := c.call(ctx, "GetClients", "TGetClientsRequest", nil, nil)
	if err != nil {
		return nil, err
	}
	envelope, err := parseSOAPEnvelope(data)
	if err != nil {
		return nil, err
	}
	response := envelope.Body.GetClientsResponse
	if err := checkReturnCode(response, "GetClients"); err != nil {
		return nil, err
	}

	clients := make([]POSClient, 0, len(response.Return.Clients))
	for _, raw := range response.Return.Clients {
		id, err := parsePOSInt64(raw.ID)
		if err != nil {
			return nil, fmt.Errorf("POS-client: %w", err)
		}
		if id == 0 {
			continue
		}
		number, err := parsePOSUint(raw.Number)
		if err != nil {
			return nil, fmt.Errorf("POS-client %d: %w", id, err)
		}
		balance, err := parsePOSDecimal(raw.AccountBalance)
		if err != nil {
			return nil, fmt.Errorf("POS-client %d: %w", id, err)
		}
		shared := parsePOSBool(raw.IsSharedAccount)
		name := strings.TrimSpace(raw.Name)
		if shared {
			name = strings.TrimSpace(raw.SharedAccount)
		}
		if name == "" {
			name = fmt.Sprintf("POS-account %d", id)
		}
		clients = append(clients, POSClient{
			ID:              id,
			Number:          number,
			Name:            name,
			AccountBalance:  balance,
			IsSharedAccount: shared,
			IsActive:        clientIsActive(raw.Extra),
		})
	}
	return clients, nil
}

func (c *SOAPClient) GetArticles(ctx context.Context) ([]POSArticle, error) {
	data, err := c.call(ctx, "GetArticles", "TGetArticlesRequest", nil, nil)
	if err != nil {
		return nil, err
	}
	envelope, err := parseSOAPEnvelope(data)
	if err != nil {
		return nil, err
	}
	response := envelope.Body.GetArticlesResponse
	if err := checkReturnCode(response, "GetArticles"); err != nil {
		return nil, err
	}

	articles := make([]POSArticle, 0, len(response.Return.Articles))
	for _, raw := range response.Return.Articles {
		id, err := parsePOSInt64(raw.ID)
		if err != nil {
			return nil, fmt.Errorf("POS-artikel: %w", err)
		}
		if id == 0 {
			continue
		}
		name := strings.TrimSpace(raw.Name)
		if name == "" {
			name = fmt.Sprintf("Artikel %d", id)
		}
		articles = append(articles, POSArticle{ID: id, Name: name})
	}
	return articles, nil
}

func (c *SOAPClient) GetTurnoverLines(ctx context.Context, from time.Time, till time.Time, onlyPaid bool) ([]POSTurnoverLine, error) {
	fields := []soapField{
		{name: "From", value: from.In(amsterdamLocation).Format("2006-01-02T15:04:05-07:00"), kind: "xsd:dateTime"},
		{name: "Till", value: till.In(amsterdamLocation).Format("2006-01-02T15:04:05-07:00"), kind: "xsd:dateTime"},
		{name: "SalesAreaId", value: "0", kind: "xsd:long"},
	}
	var extras []soapExtra
	if onlyPaid {
		extras = append(extras, soapExtra{key: "OnlyPaid", value: "1"})
	}
	data, err := c.call(ctx, "GetDetailedTurnoverReport", "TGetDetailedTurnoverReportRequest", fields, extras)
	if err != nil {
		return nil, err
	}

	envelope, err := parseSOAPEnvelope(data)
	if err != nil {
		return nil, err
	}
	response := envelope.Body.GetDetailedTurnoverReportResponse
	if err := checkReturnCode(response, "GetDetailedTurnoverReport"); err != nil {
		return nil, err
	}

	lines := []POSTurnoverLine{}
	for _, transaction := range response.Return.Data {
		clientID, err := parsePOSInt64(transaction.ClientID)
		if err != nil {
			return nil, fmt.Errorf("POS-transactie: %w", err)
		}
		if clientID == 0 {
			continue
		}
		transactionID, err := parsePOSInt64(transaction.ID)
		if err != nil {
			return nil, fmt.Errorf("POS-transactie: %w", err)
		}
		openAt, err := parsePOSDateTime(transaction.OpenDateTime)
		if err != nil {
			return nil, fmt.Errorf("POS-transactie %d: %w", transactionID, err)
		}

		for _, order := range transaction.Orders {
			orderID, err := parsePOSInt64(order.ID)
			if err != nil {
				return nil, fmt.Errorf("POS-order: %w", err)
			}
			orderedAt, err := parsePOSDateTime(order.DateTime)
			if err != nil {
				return nil, fmt.Errorf("POS-order %d: %w", orderID, err)
			}
			if orderedAt.IsZero() {
				orderedAt = openAt
			}

			for _, item := range order.Items {
				articleID, err := parsePOSInt64(item.ArticleID)
				if err != nil {
					return nil, fmt.Errorf("POS-orderregel: %w", err)
				}
				if articleID == 0 {
					continue
				}
				itemID, err := parsePOSInt64(item.ID)
				if err != nil {
					return nil, fmt.Errorf("POS-orderregel: %w", err)
				}
				quantity, err := parsePOSInt(item.Quantity)
				if err != nil {
					return nil, fmt.Errorf("POS-orderregel: %w", err)
				}
				singlePrice, err := parsePOSDecimal(item.SinglePrice)
				if err != nil {
					return nil, fmt.Errorf("POS-orderregel: %w", err)
				}
				price, err := parsePOSDecimal(item.Price)
				if err != nil {
					return nil, fmt.Errorf("POS-orderregel: %w", err)
				}
				if strings.TrimSpace(item.Price) == "" {
					price = singlePrice * float64(quantity)
				}
				lines = append(lines, POSTurnoverLine{
					TransactionID: transactionID,
					OrderID:       orderID,
					ItemID:        itemID,
					ClientID:      clientID,
					ArticleID:     articleID,
					Quantity:      quantity,
					SinglePrice:   singlePrice,
					Price:         price,
					OrderedAt:     orderedAt,
				})
			}
		}
	}
	return lines, nil
}
