![Laravel Go HubSpot](banners/laravel-go-hubspot.png)

# Laravel Go HubSpot

[![Release](https://img.shields.io/github/v/release/jeffersongoncalves/laravel-go-hubspot?style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-hubspot/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/jeffersongoncalves/laravel-go-hubspot/tests.yml?branch=main&label=tests&style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-hubspot/actions/workflows/tests.yml)
[![License](https://img.shields.io/github/license/jeffersongoncalves/laravel-go-hubspot?style=flat-square)](LICENSE.md)

[HubSpot API](https://developers.hubspot.com/docs/api/overview) client for [Laravel for Go](https://go.laravel.com): CRM objects (contacts, companies, deals, tickets and custom objects) with search and associations, form submissions and marketing emails. Rate limited calls (429) are retried.

Go port of [jeffersongoncalves/laravel-hubspot](https://github.com/jeffersongoncalves/laravel-hubspot).

> Laravel for Go is in beta (0.x). This module follows it and may break with it until 1.0.

## Installation

```bash
go get github.com/jeffersongoncalves/laravel-go-hubspot
```

```go
import hubspot "github.com/jeffersongoncalves/laravel-go-hubspot"

laravel.Options{
	Packages: []laravel.Package{hubspot.New()},
}
```

| Env | Default | |
|---|---|---|
| `HUBSPOT_TOKEN` | | Private app access token |
| `HUBSPOT_BASE_URL` | `https://api.hubapi.com` | |
| `HUBSPOT_RETRY_TIMES` | `3` | Attempts on 429; `0` turns retrying off |
| `HUBSPOT_RETRY_DELAY` | `1000` | Milliseconds between attempts; a `Retry-After` header wins |

## Usage

```go
hs := hubspot.From(ctx)

contact, err := hs.Contacts().Create(ctx, map[string]any{"email": "ann@acme.com"})
hs.Contacts().Find(ctx, "1", "email", "firstname")
hs.Contacts().Update(ctx, "1", map[string]any{"firstname": "Ann"})
hs.Contacts().Delete(ctx, "1") // archives
hs.Companies().All(ctx, url.Values{"limit": {"10"}})
hs.Deals().SearchBy(ctx, "dealstage", "closedwon", "EQ", "amount")
hs.Tickets().Search(ctx, map[string]any{"filterGroups": groups, "limit": 50})
hs.Contacts().Associate(ctx, "1", "companies", "9", "279")
hs.Contacts().Associations(ctx, "1", "companies", nil)
hs.CRM("p_pets").All(ctx, nil) // custom objects

hs.FormSubmissions(ctx, "form-guid", nil)
hs.MarketingEmails(ctx, url.Values{"limit": {"20"}})

hs.Get(ctx, "/crm/v3/owners", nil) // any other endpoint: Get, Post, Patch, Put, Delete
```

Errors come back as `error`: `*APIError` with HubSpot's message, status and body (also for a 429 once retries run out), or the HTTP error. `hubspot.WithConfig(cfg)` builds a client without the env.

## Testing

```bash
go test ./...
```

## License

The MIT License (MIT). See [LICENSE](LICENSE.md).
