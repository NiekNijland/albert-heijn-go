---
title: Introduction
weight: 1
---

Unofficial Go client for Albert Heijn's mobile API (`https://api.ah.nl`) and public website. It is not affiliated with Albert Heijn.

- Reads the product catalogue (search, details with trade item data, batch lookup, lazy pagination), categories, recipes, Bonus promotions, stores, delivery availability and search suggestions, and, for a connected account, the basket, favourite lists, receipts, the member profile and the active order.
- Writes only to the basket and to favourite lists. There is no checkout, payment, order placement, delivery booking, arbitrary GraphQL or arbitrary URL fetch.
- Connects accounts without a password: the one-time code of AH's app login flow is exchanged for rotating refresh tokens, per named profile ([Login flow](login-flow.md)).
- Retries reads in a bounded way, never replays writes, and reports whether the outcome of a failed write is unknown ([Resilience](resilience.md)).
- Pluggable HTTP transport, website fetcher, token store and clock, so tests never need the network ([Testing](testing.md)).
- Order protection: `Basket().AddChecked` and `SetQuantityChecked` refuse to change a basket that is linked to an order.

```go
client, err := albertheijn.New()
if err != nil {
	return err
}

page, err := client.Products().Search(ctx, albertheijn.SearchOptions{Query: "melk", Size: 3})
if err != nil {
	return err
}

fmt.Println(page.Products[0].Title)
```

This is the Go member of three packages that share one behaviour: `albert-heijn-php`, `albert-heijn-go` and `albert-heijn-rust`. Field names, error reasons, validation bounds and the `golden/` files are identical; idioms differ.

## The website reader

`Website().Page` and `ParsePage` read public pages on `www.ah.nl` through `curl-impersonate`. This is best effort. AH blocks most of these pages for automated clients (category and Allerhande pages answer HTTP 403; only `/bonus` worked when this was written), and the markup can change without notice. Recipes, categories and Bonus data are read through the API instead.

## Idioms and deviations from the shared specification

| Specification | Go |
|---|---|
| Error `reason` | `*Error` with `Reason` (a string type with 16 constants) and sentinels such as `ErrNotFound` for `errors.Is` |
| `retryAfter` | `Error.RetryAfter` is a `time.Duration` and `Error.HasRetryAfter` says whether the header was present |
| Mutex per profile | In-process locks that give up when the context ends or after the lock wait (reason `token_busy`) |
| Cart lock contention | A second checked cart operation on the same client and profile fails at once with reason `token_busy` and the message "Another cart operation is running. Read the basket before retrying." |
| "Not connected" message | "This AH profile is not connected. Log in or import a refresh token first." |
| Generic JSON values | `*Object`, which keeps AH's key order. Decoded numbers that are not an `int64` are `Number` literals, so `100.0` is written back as `100.0` and `12345678901234567890` is not rounded |
| Timeouts | `time.Duration`, at least one second |
| `TokenSet::usable()` | `Usable(now time.Time)` |
| Cookie jar | `WebsiteFetcher` receives the path of a private cookie jar shared by all hops and retries of one `Page` call |
| Redirect budget | `Page` makes at most 4 fetches; a fourth redirect gives reason `redirect` |
| `Product` from `product(id:)` | `NutriScore` comes from the `NUTRISCORE_x` icon, `IsBonus` is "a discount is present" and `BonusDescription` its description, `IsSponsored` is the `isSponsored` flag, `Category` is the first `taxonomyPath` entry (or the part of `category` before the slash), `AvailableOnline` is `online.status == "AVAILABLE"` |
| Missing id lookups | `Products.Get`, `Recipes.Get` and `Stores.Get` give `not_found` for a null root field, for `data: null` and for AH's redacted resolver error on that field |
| Recipe search results | AH's JSON unchanged. A summary has an `id` and a `slug`; the website page is `/allerhande/recept/R-R<id>/<slug>`, and AH sends no `href` key |
| Lists of objects from GraphQL | A `null` list is `invalid_response`, not an empty list |

## Not supported on purpose

Checkout, payment, order placement, delivery slot booking, order history mutation, password login, importing browser cookies, and any endpoint that is not listed in [Usage](usage.md).
