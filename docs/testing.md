---
title: Testing
weight: 6
---

Nothing in the default test suite touches the network.

## The fakes

The `albertheijntest` package wires a real `*albertheijn.Client` to fakes:

```go
func TestMyCode(t *testing.T) {
	h := albertheijntest.NewHarness(t)

	h.Transport.PushJSON(200, albertheijntest.TokenJSON("anon", "", 7200))
	h.Transport.PushJSON(200, albertheijntest.ProductLookupJSON(albertheijntest.ProductDetailJSON(129400, "AH Avocado", 3.19)))

	product, err := h.Client.Products().Get(context.Background(), 129400)
	// ...
}
```

- `FakeTransport` replays queued responses, errors or responders in order and records every request. An empty queue returns `ErrNoQueuedResponse`.
- `FakeClock` records sleeps instead of sleeping and advances its time, so retry tests assert exact sequences (`h.Clock.Sleeps()`).
- `FakeFetcher` does the same for website pages (`PushHTML`, `PushRedirect`, `PushError`).
- `Harness.Member(t, profile, access, refresh)` seeds an authenticated profile.
- Factories build response bodies: `TokenJSON`, `ProductCardJSON`, `SearchJSON`, `ProductDetailJSON`, `ProductLookupJSON`, `LookupMissingJSON`, `GraphQLJSON`, `GraphQLErrorJSON`, `BasketJSON`, `RecipeSummaryJSON`, `RecipeSearchJSON`, `StoreJSON`, `StoreSearchJSON`, plus the fictional values `Product()` and `ProductPage()`.

In your own code, depend on a small interface of the accessors you use, or build the client with `WithTransport`, `WithClock`, `WithWebsiteFetcher` and `WithTokenStore`.

## The repository's tests

- Fixture-backed tests use the real AH responses in `testdata/ah-2026-12/` (anonymous, sanitised) and the older REST fixtures in `testdata/` for search and Bonus.
- Golden files in `golden/` are canonical JSON (two-space indent, no escaping, trailing newline) and are byte-identical across the PHP, Go and Rust packages. Regenerate them after an intended change with `AH_UPDATE_GOLDEN=1 go test -run Golden .` and review the diff.
- Fuzz targets: `FuzzParsePage`, `FuzzParseJSON` and `FuzzParse` (the `Retry-After` parser). Run one with `go test -fuzz=FuzzParsePage -fuzztime=30s .`.
- `scripts/check.sh` runs the gates (module tidy, formatting, vet, golangci-lint, build, race tests, govulncheck, typos). `FULL=1` adds the 85% coverage floor.

## Live tests

Live tests call the real API anonymously, one request per accessor method with a pause in between, and never mutate anything:

```bash
go test -tags live -run Live -count=1 -p 1 .
AH_LIVE_WEBSITE=1 go test -tags live -run LiveWebsite -count=1 .   # needs curl-impersonate; AH usually blocks it
```

The login and the basket are not covered by live tests because they need your account.
