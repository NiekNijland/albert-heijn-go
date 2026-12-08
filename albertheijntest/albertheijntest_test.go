package albertheijntest_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
	"github.com/NiekNijland/albert-heijn-go/albertheijntest"
)

func TestFakeClockRecordsSleepsAndAdvances(t *testing.T) {
	t.Parallel()

	clock := albertheijntest.NewFakeClock()

	if !clock.Now().Equal(albertheijntest.DefaultNow) {
		t.Fatalf("clock starts at %v", clock.Now())
	}

	if err := clock.Sleep(context.Background(), 250*time.Millisecond); err != nil {
		t.Fatal(err)
	}

	if got := clock.Now().Sub(albertheijntest.DefaultNow); got != 250*time.Millisecond {
		t.Fatalf("clock advanced by %v", got)
	}

	if sleeps := clock.Sleeps(); len(sleeps) != 1 || sleeps[0] != 250*time.Millisecond {
		t.Fatalf("sleeps %v", sleeps)
	}

	moved := time.Date(2030, time.January, 1, 0, 0, 0, 0, time.UTC)
	clock.SetNow(moved)

	if !clock.Now().Equal(moved) || !albertheijntest.NewFakeClockAt(moved).Now().Equal(moved) {
		t.Fatal("SetNow and NewFakeClockAt must set the time")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := clock.Sleep(ctx, time.Second); !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled sleep gave %v", err)
	}

	if len(clock.Sleeps()) != 1 {
		t.Fatal("a cancelled sleep must not be recorded")
	}
}

func TestFakeTransportReplaysInOrderAndRecords(t *testing.T) {
	t.Parallel()

	transport := albertheijntest.NewFakeTransport()
	boom := errors.New("boom")

	transport.PushJSON(200, `{"a":1}`).PushError(boom).PushResponder(func(req *albertheijn.Request) (*albertheijn.Response, error) {
		return albertheijn.NewResponse(201, req.Method), nil
	}).PushResponse(albertheijn.NewResponse(204, ""))

	if transport.Remaining() != 4 {
		t.Fatalf("remaining %d", transport.Remaining())
	}

	request := &albertheijn.Request{Method: "GET", URL: "https://api.ah.nl/x"}

	first, err := transport.Do(context.Background(), request)
	if err != nil || first.Status != 200 || first.Header("Content-Type") != "application/json" {
		t.Fatalf("first reply %v %v", first, err)
	}

	if _, err = transport.Do(context.Background(), request); !errors.Is(err, boom) {
		t.Fatalf("second reply %v", err)
	}

	third, err := transport.Do(context.Background(), request)
	if err != nil || third.Status != 201 || string(third.Body) != "GET" {
		t.Fatalf("third reply %v %v", third, err)
	}

	if fourth, err := transport.Do(context.Background(), request); err != nil || fourth.Status != 204 {
		t.Fatalf("fourth reply %v %v", fourth, err)
	}

	if _, err = transport.Do(context.Background(), request); !errors.Is(err, albertheijntest.ErrNoQueuedResponse) {
		t.Fatalf("an empty queue gave %v", err)
	}

	if len(transport.Requests()) != 5 || transport.Remaining() != 0 {
		t.Fatalf("recorded %d, remaining %d", len(transport.Requests()), transport.Remaining())
	}
}

func TestFakeFetcherReplaysInOrderAndRecords(t *testing.T) {
	t.Parallel()

	fetcher := albertheijntest.NewFakeFetcher()
	boom := errors.New("boom")

	fetcher.PushHTML("<title>x</title>").PushRedirect("https://www.ah.nl/b").PushError(boom).
		PushResponse(albertheijn.FetchResponse{Status: 403})

	request := albertheijn.FetchRequest{URL: "https://www.ah.nl/a", CookieJar: "jar"}

	html, err := fetcher.Fetch(context.Background(), request)
	if err != nil || html.Status != 200 || html.Body != "<title>x</title>" || html.ContentType != "text/html; charset=utf-8" {
		t.Fatalf("html reply %+v %v", html, err)
	}

	redirect, err := fetcher.Fetch(context.Background(), request)
	if err != nil || redirect.Status != 302 || redirect.RedirectURL != "https://www.ah.nl/b" {
		t.Fatalf("redirect reply %+v %v", redirect, err)
	}

	if _, err = fetcher.Fetch(context.Background(), request); !errors.Is(err, boom) {
		t.Fatalf("error reply %v", err)
	}

	if blocked, err := fetcher.Fetch(context.Background(), request); err != nil || blocked.Status != 403 {
		t.Fatalf("blocked reply %+v %v", blocked, err)
	}

	if _, err = fetcher.Fetch(context.Background(), request); !errors.Is(err, albertheijntest.ErrNoQueuedResponse) {
		t.Fatalf("an empty queue gave %v", err)
	}

	if len(fetcher.Requests()) != 5 || fetcher.Requests()[0].CookieJar != "jar" {
		t.Fatalf("recorded %v", fetcher.Requests())
	}
}

func TestFactoriesProduceValidJSON(t *testing.T) {
	t.Parallel()

	for name, document := range map[string]string{
		"token":            albertheijntest.TokenJSON("a", "r", 60),
		"token no refresh": albertheijntest.TokenJSON("a\"b", "", 60),
		"card":             albertheijntest.ProductCardJSON(1, "T \"q\"", 1.5, true),
		"search":           albertheijntest.SearchJSON(0, 30, 1, 1, albertheijntest.ProductCardJSON(1, "T", 1, false)),
		"graphql":          albertheijntest.GraphQLJSON(`{"x":1}`),
		"graphql error":    albertheijntest.GraphQLErrorJSON("UNAUTHENTICATED"),
		"basket":           albertheijntest.BasketJSON("null", "null", "[]", "null"),
		"product detail":   albertheijntest.ProductDetailJSON(1, "T", 2.5),
		"product lookup":   albertheijntest.ProductLookupJSON(albertheijntest.ProductDetailJSON(1, "T", 2.5)),
		"missing":          albertheijntest.LookupMissingJSON("product"),
		"recipe summary":   albertheijntest.RecipeSummaryJSON(1, "T", "t"),
		"recipe search":    albertheijntest.RecipeSearchJSON(1, albertheijntest.RecipeSummaryJSON(1, "T", "t")),
		"store":            albertheijntest.StoreJSON(1, "S", "1012JS"),
		"store search":     albertheijntest.StoreSearchJSON(albertheijntest.StoreJSON(1, "S", "1012JS")),
	} {
		if !json.Valid([]byte(document)) {
			t.Errorf("%s is not valid JSON: %s", name, document)
		}
	}
}

func TestFictionalValuesSerialiseThroughTheLibrary(t *testing.T) {
	t.Parallel()

	for name, value := range map[string]any{"product": albertheijntest.Product(), "page": albertheijntest.ProductPage()} {
		encoded, err := albertheijn.CanonicalJSON(value)
		if err != nil || !json.Valid(encoded) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestHarnessServesProductsAndMembers(t *testing.T) {
	t.Parallel()

	harness := albertheijntest.NewHarness(t)
	harness.Transport.PushJSON(200, albertheijntest.TokenJSON("anon", "", 7200))
	harness.Transport.PushJSON(200, albertheijntest.ProductLookupJSON(albertheijntest.ProductDetailJSON(7, "Test", 2.5)))

	product, err := harness.Client.Products().Get(context.Background(), 7)
	if err != nil || product.Title != "Test" || *product.PriceCents != 250 {
		t.Fatalf("product %+v %v", product, err)
	}

	member := harness.Member(t, "personal", "member-token", "refresh-token")
	if member.Profile() != "personal" {
		t.Fatalf("profile %q", member.Profile())
	}

	harness.Transport.PushJSON(200, albertheijntest.GraphQLJSON(`{"basket":`+albertheijntest.BasketJSON("null", "null", "[]", "null")+`}`))

	if _, err := member.Basket().Get(context.Background()); err != nil {
		t.Fatal(err)
	}

	requests := harness.Transport.Requests()
	if got := requests[len(requests)-1].Header("Authorization"); got != "Bearer member-token" {
		t.Fatalf("authorization %q", got)
	}

	missing := albertheijntest.NewHarness(t)
	missing.Transport.PushJSON(200, albertheijntest.TokenJSON("anon", "", 7200)).PushJSON(200, albertheijntest.LookupMissingJSON("product"))

	if _, err := missing.Client.Products().Get(context.Background(), 1); !errors.Is(err, albertheijn.ErrNotFound) {
		t.Fatalf("a missing product gave %v", err)
	}
}
