package hubspot_test

import (
	"errors"
	"net/url"
	"reflect"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"

	"github.com/jeffersongoncalves/laravel-go-hubspot"
)

func hs(retryTimes int) *hubspot.Client {
	cfg := hubspot.DefaultConfig()
	cfg.Token, cfg.RetryTimes, cfg.RetryDelay = "pat-1", retryTimes, time.Millisecond
	return hubspot.WithConfig(cfg)
}

func TestCallsTheAPI(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{hubspot.New()}})
	http := httpclienttest.New(client).Respond("*", httpclienttest.JSON(map[string]any{"id": "1"}))
	ctx := client.Context()
	h := hs(3)

	if _, err := h.Contacts().Create(ctx, map[string]any{"email": "ann@acme.com"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Contacts().Find(ctx, "1", "email", "firstname"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Deals().SearchBy(ctx, "dealstage", "closedwon", "EQ", "amount"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Contacts().Associate(ctx, "1", "companies", "9", "279"); err != nil {
		t.Fatal(err)
	}
	if err := h.CRM("p_pets").Delete(ctx, "5"); err != nil {
		t.Fatal(err)
	}

	sent := http.Sent()
	created, _ := sent[0].JSON[map[string]any]()
	if sent[0].URL != "https://api.hubapi.com/crm/v3/objects/contacts" || !sent[0].HasHeader("Authorization", "Bearer pat-1") ||
		!reflect.DeepEqual(created, map[string]any{"properties": map[string]any{"email": "ann@acme.com"}}) {
		t.Errorf("sent[0] = %s %v %v", sent[0].URL, sent[0].Header, created)
	}
	if sent[1].URL != "https://api.hubapi.com/crm/v3/objects/contacts/1?properties=email%2Cfirstname" {
		t.Errorf("sent[1] = %s", sent[1].URL)
	}
	search, _ := sent[2].JSON[map[string]any]()
	if !reflect.DeepEqual(search, map[string]any{
		"filterGroups": []any{map[string]any{"filters": []any{map[string]any{"propertyName": "dealstage", "operator": "EQ", "value": "closedwon"}}}},
		"properties":   []any{"amount"},
	}) {
		t.Errorf("search = %v", search)
	}
	if sent[3].Method != "PUT" || sent[3].URL != "https://api.hubapi.com/crm/v3/objects/contacts/1/associations/companies/9/279" {
		t.Errorf("sent[3] = %s %s", sent[3].Method, sent[3].URL)
	}
	if sent[4].Method != "DELETE" || sent[4].URL != "https://api.hubapi.com/crm/v3/objects/p_pets/5" {
		t.Errorf("sent[4] = %s %s", sent[4].Method, sent[4].URL)
	}
}

func TestRetriesRateLimits(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{})
	http := httpclienttest.New(client).Respond("*", httpclienttest.NewSequence(
		httpclienttest.JSON(map[string]any{"message": "Too many requests"}).WithStatus(429),
		httpclienttest.JSON(map[string]any{"results": []any{}})))

	page, err := hs(3).Companies().All(client.Context(), url.Values{"limit": {"10"}})
	if err != nil || !reflect.DeepEqual(page, map[string]any{"results": []any{}}) {
		t.Fatalf("page = %v, %v", page, err)
	}
	if n := len(http.Sent()); n != 2 {
		t.Errorf("sent %d requests", n)
	}
}

func TestReportsErrors(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{})
	httpclienttest.New(client).
		Respond("*/tickets*", httpclienttest.JSON(map[string]any{"message": "Too many requests"}).WithStatus(429)).
		Respond("*", httpclienttest.JSON(map[string]any{"status": "error", "message": "Object not found"}).WithStatus(404))
	ctx := client.Context()

	var api *hubspot.APIError
	if _, err := hs(3).Contacts().Find(ctx, "x"); !errors.As(err, &api) || api.Status != 404 || api.Message != "Object not found" {
		t.Errorf("err = %v", err)
	}
	if _, err := hs(1).Tickets().All(ctx, nil); !errors.As(err, &api) || api.Status != 429 {
		t.Errorf("err = %v", err)
	}
	if _, err := hs(0).Tickets().All(ctx, nil); !errors.As(err, &api) || api.Status != 429 {
		t.Errorf("err without retries = %v", err)
	}
}
