// Package hubspot is a HubSpot API client for Laravel for Go: CRM objects (contacts, companies,
// deals, tickets and custom objects) with search and associations, form submissions and
// marketing emails. Rate limited calls (429) are retried.
package hubspot

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/httpclient"
)

// Config is the client config, read from HUBSPOT_* env vars.
type Config struct {
	// Token (HUBSPOT_TOKEN) is the private app access token.
	Token string
	// BaseURL (HUBSPOT_BASE_URL), default https://api.hubapi.com.
	BaseURL string
	// RetryTimes (HUBSPOT_RETRY_TIMES), default 3: attempts on 429; 0 turns retrying off.
	RetryTimes int
	// RetryDelay (HUBSPOT_RETRY_DELAY, ms), default 1000. A Retry-After header wins.
	RetryDelay time.Duration
}

// DefaultConfig is the config without env vars.
func DefaultConfig() Config {
	return Config{BaseURL: "https://api.hubapi.com", RetryTimes: 3, RetryDelay: time.Second}
}

// APIError is a call HubSpot refused: its message (or error_description / error), the HTTP
// status and the whole body.
type APIError struct {
	Status  int
	Message string
	Body    any
}

func (e *APIError) Error() string { return e.Message }

func apiError(res *httpclient.Response) *APIError {
	body, _ := res.JSON[any]()
	e := &APIError{Status: res.Status, Message: fmt.Sprintf("HubSpot API error (HTTP %d).", res.Status), Body: body}
	if m, ok := body.(map[string]any); ok {
		for _, key := range []string{"message", "error_description", "error"} {
			if s, ok := m[key].(string); ok {
				e.Message = s
				break
			}
		}
	}
	return e
}

// Client is the package and the client.
type Client struct {
	configure []func(cfg *Config)
	config    Config
}

// New returns the package. configure runs after the env vars.
func New(configure ...func(cfg *Config)) *Client {
	c := &Client{configure: configure, config: DefaultConfig()}
	for _, f := range configure {
		f(&c.config)
	}
	return c
}

// WithConfig returns a client for cfg, without the package's env reading.
func WithConfig(cfg Config) *Client { return &Client{config: cfg} }

// Register reads HUBSPOT_* and installs the client.
func (c *Client) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := DefaultConfig()
	cfg.Token = env.String("HUBSPOT_TOKEN", "")
	if v := env.String("HUBSPOT_BASE_URL", ""); v != "" {
		cfg.BaseURL = v
	}
	cfg.RetryTimes = env.Int("HUBSPOT_RETRY_TIMES", 3)
	cfg.RetryDelay = time.Duration(env.Int("HUBSPOT_RETRY_DELAY", 1000)) * time.Millisecond
	for _, f := range c.configure {
		f(&cfg)
	}
	c.config = cfg
	app.Services(c)
	return nil
}

// From resolves the registered client.
func From(ctx context.Context) *Client { return laravel.ServicesOf[*Client](ctx) }

func (c *Client) send(ctx context.Context, method, path string, query url.Values, body any) (map[string]any, error) {
	req := httpclient.BaseURL(strings.TrimRight(c.config.BaseURL, "/")).Token(c.config.Token).AcceptJSON()
	if c.config.RetryTimes > 0 {
		req = req.Retry(c.config.RetryTimes, c.config.RetryDelay).RetryWhen(func(err error, _ int) bool {
			var status *httpclient.StatusError
			return errors.As(err, &status) && status.Response.Status == http.StatusTooManyRequests
		})
	}
	if len(query) > 0 {
		req = req.Query(query)
	}
	if body != nil {
		req = req.JSON(body)
	}
	res, err := req.Send(ctx, method, path)
	if status := (*httpclient.StatusError)(nil); errors.As(err, &status) {
		// Retrying turns every failed status into an error; the last one is HubSpot's answer.
		return nil, apiError(status.Response)
	}
	if err != nil {
		return nil, err
	}
	if res.Failed() {
		return nil, apiError(res)
	}
	data, _ := res.JSON[map[string]any]()
	return data, nil
}

func (c *Client) Get(ctx context.Context, path string, query url.Values) (map[string]any, error) {
	return c.send(ctx, http.MethodGet, path, query, nil)
}

func (c *Client) Post(ctx context.Context, path string, body any) (map[string]any, error) {
	return c.send(ctx, http.MethodPost, path, nil, body)
}

func (c *Client) Patch(ctx context.Context, path string, body any) (map[string]any, error) {
	return c.send(ctx, http.MethodPatch, path, nil, body)
}

func (c *Client) Put(ctx context.Context, path string, body any) (map[string]any, error) {
	return c.send(ctx, http.MethodPut, path, nil, body)
}

func (c *Client) Delete(ctx context.Context, path string) (map[string]any, error) {
	return c.send(ctx, http.MethodDelete, path, nil, nil)
}

// CRM returns any CRM object type: contacts, companies, deals, tickets, p_my_object, ...
func (c *Client) CRM(objectType string) CRMObject { return CRMObject{client: c, kind: objectType} }

func (c *Client) Contacts() CRMObject  { return c.CRM("contacts") }
func (c *Client) Companies() CRMObject { return c.CRM("companies") }
func (c *Client) Deals() CRMObject     { return c.CRM("deals") }
func (c *Client) Tickets() CRMObject   { return c.CRM("tickets") }

func (c *Client) FormSubmissions(ctx context.Context, formGUID string, query url.Values) (map[string]any, error) {
	return c.Get(ctx, "/form-integrations/v1/submissions/forms/"+formGUID, query)
}

func (c *Client) MarketingEmails(ctx context.Context, query url.Values) (map[string]any, error) {
	return c.Get(ctx, "/marketing/v3/emails", query)
}

// CRMObject is the records of one CRM object type (/crm/v3/objects/<type>).
type CRMObject struct {
	client *Client
	kind   string
}

func (o CRMObject) path(suffix string) string { return "/crm/v3/objects/" + o.kind + suffix }

// All returns a page of records (limit, after, properties, associations, ...).
func (o CRMObject) All(ctx context.Context, query url.Values) (map[string]any, error) {
	return o.client.Get(ctx, o.path(""), query)
}

// Find returns a record, with only properties when any are given.
func (o CRMObject) Find(ctx context.Context, id string, properties ...string) (map[string]any, error) {
	var query url.Values
	if len(properties) > 0 {
		query = url.Values{"properties": {strings.Join(properties, ",")}}
	}
	return o.client.Get(ctx, o.path("/"+id), query)
}

func (o CRMObject) Create(ctx context.Context, properties map[string]any) (map[string]any, error) {
	return o.client.Post(ctx, o.path(""), map[string]any{"properties": properties})
}

func (o CRMObject) Update(ctx context.Context, id string, properties map[string]any) (map[string]any, error) {
	return o.client.Patch(ctx, o.path("/"+id), map[string]any{"properties": properties})
}

// Delete archives the record.
func (o CRMObject) Delete(ctx context.Context, id string) error {
	_, err := o.client.Delete(ctx, o.path("/"+id))
	return err
}

// Search sends a raw search body (filterGroups, sorts, properties, limit, after).
func (o CRMObject) Search(ctx context.Context, payload map[string]any) (map[string]any, error) {
	return o.client.Post(ctx, o.path("/search"), payload)
}

// SearchBy searches with one filter: property <operator> value (EQ, NEQ, GT, CONTAINS_TOKEN, ...).
func (o CRMObject) SearchBy(ctx context.Context, property, value, operator string, properties ...string) (map[string]any, error) {
	payload := map[string]any{"filterGroups": []any{map[string]any{"filters": []any{
		map[string]any{"propertyName": property, "operator": operator, "value": value}}}}}
	if len(properties) > 0 {
		payload["properties"] = properties
	}
	return o.Search(ctx, payload)
}

// Associate associates the record with another (associationType: id or label, as v3 takes it).
func (o CRMObject) Associate(ctx context.Context, id, toObjectType, toID, associationType string) (map[string]any, error) {
	return o.client.Put(ctx, o.path("/"+id+"/associations/"+toObjectType+"/"+toID+"/"+associationType), map[string]any{})
}

func (o CRMObject) Associations(ctx context.Context, id, toObjectType string, query url.Values) (map[string]any, error) {
	return o.client.Get(ctx, o.path("/"+id+"/associations/"+toObjectType), query)
}
