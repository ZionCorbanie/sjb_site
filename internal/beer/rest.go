package beer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// RESTConfig configures the TPAPI-POS JSON REST client. BaseURL points at the
// API root, for example http://host:3064/api or https://host/shield/api.
type RESTConfig struct {
	BaseURL    string
	Database   string
	Username   string
	Password   string
	AppToken   string
	AppName    string
	Timeout    time.Duration
	HTTPClient *http.Client
}

type RESTClient struct {
	cfg     RESTConfig
	client  *http.Client
	baseURL string
}

// NewRESTClient validates the REST configuration and prepares the API base URL
// including API version and database name.
func NewRESTClient(cfg RESTConfig) (*RESTClient, error) {
	cfg.BaseURL = strings.TrimSpace(cfg.BaseURL)
	if cfg.BaseURL == "" {
		return nil, errors.New("POS_URL is niet ingesteld")
	}
	parsed, err := url.Parse(cfg.BaseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, errors.New("POS_URL is geen geldige http(s)-URL")
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("POS_URL mag geen query of fragment bevatten")
	}
	cfg.Database = strings.TrimSpace(cfg.Database)
	if cfg.Database == "" {
		return nil, errors.New("POS_DATABASE is niet ingesteld")
	}
	cfg.Username = strings.TrimSpace(cfg.Username)
	cfg.AppToken = strings.TrimSpace(cfg.AppToken)
	if cfg.Username == "" || cfg.Password == "" || cfg.AppToken == "" {
		return nil, errors.New("POS-inloggegevens zijn niet volledig ingesteld")
	}
	cfg.AppName = strings.TrimSpace(cfg.AppName)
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
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/v1/" + cfg.Database
	parsed.RawPath = ""
	baseURL := strings.TrimRight(parsed.String(), "/")
	return &RESTClient{cfg: cfg, client: client, baseURL: baseURL}, nil
}

func (c *RESTClient) appTokenHeader() string {
	if c.cfg.AppName == "" {
		return c.cfg.AppToken
	}
	return c.cfg.AppToken + ":" + c.cfg.AppName
}

func (c *RESTClient) getJSON(ctx context.Context, operation string, path string, query url.Values, destination any) error {
	endpoint := c.baseURL + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.cfg.Username, c.cfg.Password)
	req.Header.Set("AppToken", c.appTokenHeader())
	req.Header.Set("Accept", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("POS-verzoek %s mislukt: %w", operation, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxPOSResponseSize+1))
	if err != nil {
		return fmt.Errorf("POS-antwoord %s lezen mislukt: %w", operation, err)
	}
	if len(data) > maxPOSResponseSize {
		return fmt.Errorf("POS-antwoord %s is te groot", operation)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if message := parseRESTErrorMessage(data); message != "" {
			return fmt.Errorf("POS %s: HTTP %d: %s", operation, resp.StatusCode, message)
		}
		return fmt.Errorf("POS %s: HTTP %d", operation, resp.StatusCode)
	}
	if err := json.Unmarshal(data, destination); err != nil {
		return fmt.Errorf("POS-antwoord %s is geen geldige JSON: %w", operation, err)
	}
	return nil
}

func parseRESTErrorMessage(data []byte) string {
	var payload struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(data, &payload); err == nil {
		if message := strings.TrimSpace(payload.Message); message != "" {
			return message
		}
	}
	text := strings.Join(strings.Fields(string(data)), " ")
	runes := []rune(text)
	if len(runes) > 200 {
		return string(runes[:200]) + "..."
	}
	return text
}

type restClient struct {
	ID                    int64   `json:"id"`
	Number                int64   `json:"number"`
	Name                  string  `json:"name"`
	AccountBalance        float64 `json:"accountBalance"`
	SharedAccountAssigned bool    `json:"sharedAccountAssigned"`
	SharedAccountName     string  `json:"sharedAccountName"`
	Active                *bool   `json:"active"`
}

func (c *RESTClient) GetClients(ctx context.Context) ([]POSClient, error) {
	var raw []restClient
	if err := c.getJSON(ctx, "GetClients", "/client", nil, &raw); err != nil {
		return nil, err
	}
	clients := make([]POSClient, 0, len(raw))
	for _, item := range raw {
		if item.ID == 0 {
			continue
		}
		var number uint
		if item.Number > 0 {
			number = uint(item.Number)
		}
		shared := item.SharedAccountAssigned
		name := strings.TrimSpace(item.Name)
		if shared {
			if sharedName := strings.TrimSpace(item.SharedAccountName); sharedName != "" {
				name = sharedName
			}
		}
		if name == "" {
			name = fmt.Sprintf("POS-account %d", item.ID)
		}
		active := true
		if item.Active != nil {
			active = *item.Active
		}
		clients = append(clients, POSClient{
			ID:              item.ID,
			Number:          number,
			Name:            name,
			AccountBalance:  item.AccountBalance,
			IsSharedAccount: shared,
			IsActive:        active,
		})
	}
	return clients, nil
}

type restArticle struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (c *RESTClient) GetArticles(ctx context.Context) ([]POSArticle, error) {
	// Use the full article endpoint: /article-short only contains active
	// articles, while historical turnover lines can reference inactive ones.
	var raw []restArticle
	if err := c.getJSON(ctx, "GetArticles", "/article", nil, &raw); err != nil {
		return nil, err
	}
	articles := make([]POSArticle, 0, len(raw))
	for _, item := range raw {
		if item.ID == 0 {
			continue
		}
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = fmt.Sprintf("Artikel %d", item.ID)
		}
		articles = append(articles, POSArticle{ID: item.ID, Name: name})
	}
	return articles, nil
}

type restTurnoverTransaction struct {
	ID           int64                  `json:"id"`
	OpenDateTime string                 `json:"openDateTime"`
	ClientID     int64                  `json:"clientId"`
	Orders       []restTransactionOrder `json:"orders"`
}

type restTransactionOrder struct {
	ID       int64                      `json:"id"`
	DateTime string                     `json:"dateTime"`
	Items    []restTransactionOrderItem `json:"items"`
}

type restTransactionOrderItem struct {
	ID          int64    `json:"id"`
	ArticleID   int64    `json:"articleId"`
	Quantity    int      `json:"quantity"`
	SinglePrice float64  `json:"singlePrice"`
	Price       *float64 `json:"price"`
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

func (c *RESTClient) GetTurnoverLines(ctx context.Context, from time.Time, till time.Time, onlyPaid bool) ([]POSTurnoverLine, error) {
	query := url.Values{}
	query.Set("from", from.UTC().Format(time.RFC3339))
	query.Set("till", till.UTC().Format(time.RFC3339))
	if onlyPaid {
		query.Set("paidOnly", "true")
	}
	var raw []restTurnoverTransaction
	if err := c.getJSON(ctx, "GetTurnoverLines", "/turnover-transaction", query, &raw); err != nil {
		return nil, err
	}
	lines := []POSTurnoverLine{}
	for _, transaction := range raw {
		if transaction.ClientID == 0 {
			continue
		}
		openAt, err := parsePOSDateTime(transaction.OpenDateTime)
		if err != nil {
			return nil, fmt.Errorf("POS-transactie %d: %w", transaction.ID, err)
		}
		for _, order := range transaction.Orders {
			orderedAt, err := parsePOSDateTime(order.DateTime)
			if err != nil {
				return nil, fmt.Errorf("POS-order %d: %w", order.ID, err)
			}
			if orderedAt.IsZero() {
				orderedAt = openAt
			}
			for _, item := range order.Items {
				if item.ArticleID == 0 {
					continue
				}
				price := 0.0
				if item.Price != nil {
					price = *item.Price
				} else {
					price = item.SinglePrice * float64(item.Quantity)
				}
				lines = append(lines, POSTurnoverLine{
					TransactionID: transaction.ID,
					OrderID:       order.ID,
					ItemID:        item.ID,
					ClientID:      transaction.ClientID,
					ArticleID:     item.ArticleID,
					Quantity:      item.Quantity,
					SinglePrice:   item.SinglePrice,
					Price:         price,
					OrderedAt:     orderedAt,
				})
			}
		}
	}
	return lines, nil
}
