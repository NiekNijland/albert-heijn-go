package albertheijn_test

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
	"github.com/NiekNijland/albert-heijn-go/albertheijntest"
)

func TestScrapesCategoriesAndProductsFromReactFlightDataWithoutADOM(t *testing.T) {
	t.Parallel()

	page, err := albertheijn.ParsePage(string(readFixture(t, "category.html")))

	mustNoError(t, err)

	found := false

	for _, id := range page.ProductIDs {
		found = found || id == 129400
	}

	equal(t, found, true)

	index := slices.IndexFunc(page.Categories, func(category *albertheijn.Object) bool {
		id, _ := category.GetInt("id")

		return id == 6401
	})
	if index < 0 {
		t.Fatal("category 6401 not found")
	}

	name, _ := page.Categories[index].GetString("name")
	equal(t, name, "Groente, aardappelen")

	children, _ := page.Categories[index].GetArray("children")
	equal(t, len(children) > 0, true)
}

func TestChallengePagesAreNotReturnedAsEmptySuccessfulCatalogues(t *testing.T) {
	t.Parallel()

	for _, title := range []string{"Access Denied", "Just a moment...", "reCAPTCHA", "Are you a robot?", ""} {
		_, err := albertheijn.ParsePage("<html><title>" + title + "</title></html>")

		expectReason(t, err, albertheijn.ReasonAccessDenied)
	}

	_, err := albertheijn.ParsePage("<html><body>no title</body></html>")
	expectReason(t, err, albertheijn.ReasonAccessDenied)
}

func TestRecipeJSONLDIsParsedAsData(t *testing.T) {
	t.Parallel()

	page, err := albertheijn.ParsePage(`<html><title>AH Recipe</title><script type="application/ld+json">{"@graph":[{"@type":"Recipe","name":"Tomatensoep","recipeIngredient":["2 tomaten"]}]}</script></html>`)

	mustNoError(t, err)
	equal(t, len(page.Recipes), 1)

	ingredients, _ := page.Recipes[0].GetArray("recipeIngredient")
	equal(t, ingredients[0], any("2 tomaten"))
}

func TestMalformedEmbeddedJSONIsAnInvalidResponse(t *testing.T) {
	t.Parallel()

	for name, script := range map[string]string{
		"ld+json":       `<script type="application/ld+json">{broken</script>`,
		"empty ld+json": `<script type="application/ld+json"></script>`,
		"flight chunk":  `<script>self.__next_f.push([1,"unterminated)</script>`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := albertheijn.ParsePage("<html><title>AH</title>" + script + "</html>")

			expectReason(t, err, albertheijn.ReasonInvalidResponse)
		})
	}
}

func flightPage(chunks ...string) string {
	var builder strings.Builder

	builder.WriteString("<html><title>AH</title>")

	for _, chunk := range chunks {
		builder.WriteString("<script>self.__next_f.push(" + chunk + ");</script>")
	}

	return builder.String() + "</html>"
}

func TestFlightChunksAreConcatenatedSplitOnNewlinesAndNonJSONLinesAreSkipped(t *testing.T) {
	t.Parallel()

	first := `[1,"1:\"$Sreact.fragment\"\nb:[{\"__typename\":\"Product\",\"id\":11},{\"__typename\":\"Product\",\"id\":-1},"]`
	second := `[1,"{\"__typename\":\"Product\",\"id\":12}]\nz:{notjson\nc:{\"__typename\":\"SearchTaxonomy\",\"id\":5,\"name\":\"Zuivel\",\"slug\":\"zuivel\",\"extra\":1,\"children\":[6]}\ng:[3\nE:[1]\n"]`

	page, err := albertheijn.ParsePage(flightPage(first, second, `[2,"ignored"]`, `[1,2]`, `"scalar"`))

	mustNoError(t, err)
	equal(t, len(page.ProductIDs), 2)
	equal(t, page.ProductIDs[0], 11)
	equal(t, page.ProductIDs[1], 12)
	equal(t, len(page.Categories), 1)
	equal(t, compact(t, page.Categories[0]), `{"id":5,"name":"Zuivel","slug":"zuivel","children":[6]}`)
}

func TestAnchorsProvideLinksProductsAndFirstWriterWinsCategories(t *testing.T) {
	t.Parallel()

	chunk := `[1,"c:{\"__typename\":\"ProductTaxonomy\",\"id\":6401,\"name\":\"Flight name\",\"slug\":\"flight\"}\n"]`
	page := flightPage(chunk)
	page = strings.TrimSuffix(page, "</html>") +
		`<a href="/producten/6401/anchor-name">Anchor name</a>` +
		`<a href="/producten/6402/gebak"> <b>Gebak</b> &amp; taart </a>` +
		`<a href="/producten/6404/x?x=1">q</a><a href="/producten/6403/slug">Slug</a><a href="/producten/6403/slug">Again</a>` +
		`<a href='/producten/product/wi555/avocado'>x</a><a href=/producten/product/wi555/avocado>dup</a>` +
		`<a href="/allerhande/recept/R-R1/x?a=1&amp;b=2&c=3">r</a><a href="/winkels">w</a><a href="/bonus">b</a><a href="/other">no</a><a href="/producten">p</a><a href="/produktenx">no</a>` +
		`<a>no href</a><a href="/allerhande"><a href="/winkels/x">nested</a>` +
		`</html>`

	result, err := albertheijn.ParsePage(page)

	mustNoError(t, err)
	equal(t, len(result.Categories), 3)
	equal(t, compact(t, result.Categories[0]), `{"id":6401,"name":"Flight name","slug":"flight"}`)
	equal(t, compact(t, result.Categories[1]), `{"id":6402,"name":"Gebak & taart","slug":"gebak"}`)
	equal(t, compact(t, result.Categories[2]), `{"id":6403,"name":"Slug","slug":"slug"}`)
	equal(t, strings.Join(result.Links, " "), "/producten/6401/anchor-name /producten/6402/gebak /producten/6404/x?x=1 /producten/6403/slug /producten/product/wi555/avocado /allerhande/recept/R-R1/x?a=1&b=2&c=3 /winkels /bonus /producten /allerhande /winkels/x")
	equal(t, len(result.ProductIDs), 1)
	equal(t, result.ProductIDs[0], 555)
}

func TestHTMLScannerToleratesBrokenMarkup(t *testing.T) {
	t.Parallel()

	for _, markup := range []string{
		`<title>AH</title><!-- unterminated`,
		`<title>AH</title><a href="x`,
		`<title>AH</title><script>never closed`,
		`<title>AH</title><style>a{}</style><textarea><a href="/bonus"></textarea><a href="/bonus">ok</a`,
		`<title>AH</title><<>></ <!doctype html><?php ?> < a >`,
		`<title>first</title><title>second</title><a href=  "/bonus" / data-x>t</a>`,
		`<TITLE>AH</TITLE><A HREF="/BONUS">x</A><SCRIPT TYPE="application/ld+json">{"@type":"Recipe"}</SCRIPT>`,
		`<title>AH</title></ x><a =x href="/bonus"></a>`,
	} {
		if _, err := albertheijn.ParsePage(markup); err != nil {
			t.Errorf("%q: unexpected error %v", markup, err)
		}
	}
}

func TestRecipeAndTitleDetails(t *testing.T) {
	t.Parallel()

	page, err := albertheijn.ParsePage(`<TITLE> AH &amp; Co </TITLE><SCRIPT TYPE="application/ld+json">{"@type":"Recipe","name":"A"}</SCRIPT><title>second</title>`)

	mustNoError(t, err)
	equal(t, page.Title, "AH & Co")
	equal(t, len(page.Recipes), 1)
}

func websiteHarness(t *testing.T, opts ...albertheijn.Option) *albertheijntest.Harness {
	t.Helper()

	return newHarness(t, opts...)
}

func TestPageParsesAndFollowsValidRedirects(t *testing.T) {
	t.Parallel()

	h := websiteHarness(t)
	h.Fetcher.PushRedirect("https://www.ah.nl/producten/6401/groente-aardappelen")
	h.Fetcher.PushHTML(`<html><title>AH</title><a href="/producten/product/wi129400/avocado">Avocado</a></html>`)

	page, err := h.Client.Website().Page(background(), "/producten")

	mustNoError(t, err)
	equal(t, page.URL, "https://www.ah.nl/producten/6401/groente-aardappelen")
	equal(t, len(page.ProductIDs), 1)

	requests := h.Fetcher.Requests()
	equal(t, len(requests), 2)
	equal(t, requests[0].URL, "https://www.ah.nl/producten")
	equal(t, requests[0].CookieJar, requests[1].CookieJar)

	if _, err := os.Stat(requests[0].CookieJar); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the cookie jar should be removed after the call: %v", err)
	}
}

func TestExternalAndCredentialedURLsAreRejectedBeforeAFetch(t *testing.T) {
	t.Parallel()

	h := websiteHarness(t)

	for _, target := range []string{
		"https://evil.example/", "https://www.ah.nl.evil.example/producten", "https://secret@www.ah.nl/producten",
		"http://www.ah.nl/producten", "https://www.ah.nl:443/producten", "/producten\nheader=x", "/producten x",
		`/producten\x`, "//evil.example/x", "https://www.ah.nl/account", "https://www.ah.nl/producten%2Fx",
		"", "producten", "https://WWW.ah.nl/producten", "https://www.ah.nl/productenx", "ftp://www.ah.nl/",
	} {
		_, err := h.Client.Website().Page(background(), target)

		if err == nil {
			t.Errorf("%q should be rejected", target)

			continue
		}

		expectReason(t, err, albertheijn.ReasonInvalidArgument)
	}

	equal(t, len(h.Fetcher.Requests()), 0)

	_, err := h.Client.Website().Page(background(), "/")
	expectReason(t, err, albertheijn.ReasonTransport)
	equal(t, len(h.Fetcher.Requests()), 1)
}

func TestRedirectsToAnotherHostAreNotFollowed(t *testing.T) {
	t.Parallel()

	h := websiteHarness(t)
	h.Fetcher.PushRedirect("https://evil.example/collect")

	_, err := h.Client.Website().Page(background(), "/producten")

	expectReason(t, err, albertheijn.ReasonInvalidArgument)
	equal(t, len(h.Fetcher.Requests()), 1)
}

func TestTooManyRedirectsAreReported(t *testing.T) {
	t.Parallel()

	h := websiteHarness(t)

	for range 6 {
		h.Fetcher.PushRedirect("https://www.ah.nl/producten")
	}

	_, err := h.Client.Website().Page(background(), "/producten")

	expectReason(t, err, albertheijn.ReasonRedirect)
	equal(t, len(h.Fetcher.Requests()), 4)
}

func TestWebsiteStatusAndContentTypeHandling(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		response albertheijn.FetchResponse
		reason   albertheijn.Reason
		status   int
	}{
		"forbidden":    {albertheijn.FetchResponse{Status: 403, ContentType: "text/html"}, albertheijn.ReasonAccessDenied, 403},
		"rate limited": {albertheijn.FetchResponse{Status: 429, RetryAfter: "120"}, albertheijn.ReasonRateLimited, 429},
		"not found":    {albertheijn.FetchResponse{Status: 404}, albertheijn.ReasonAccessDenied, 404},
		"redirect":     {albertheijn.FetchResponse{Status: 302}, albertheijn.ReasonAccessDenied, 302},
		"not html":     {albertheijn.FetchResponse{Status: 200, ContentType: "application/json", Body: "{}"}, albertheijn.ReasonInvalidResponse, 0},
		"no type":      {albertheijn.FetchResponse{Status: 200, Body: "<title>x</title>"}, albertheijn.ReasonInvalidResponse, 0},
		"challenge":    {albertheijn.FetchResponse{Status: 200, ContentType: "text/html", Body: "<title>Access Denied</title>"}, albertheijn.ReasonAccessDenied, 0},
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h := websiteHarness(t, albertheijn.WithReadAttempts(1))
			h.Fetcher.PushResponse(test.response)

			_, err := h.Client.Website().Page(background(), "/producten")

			apiErr := expectReason(t, err, test.reason)
			equal(t, apiErr.Status, test.status)
		})
	}
}

func TestTransientWebsiteFailuresRetryWithTheSameCookieJar(t *testing.T) {
	t.Parallel()

	h := websiteHarness(t, albertheijn.WithReadAttempts(3))
	h.Fetcher.PushError(&albertheijn.Error{Reason: albertheijn.ReasonTransport, Message: "curl failed", Cause: albertheijn.ErrTransient})
	h.Fetcher.PushResponse(albertheijn.FetchResponse{Status: 503, ContentType: "text/html", RetryAfter: "0", Body: "unavailable"})
	h.Fetcher.PushHTML(`<html><title>AH</title></html>`)

	page, err := h.Client.Website().Page(background(), "/producten")

	mustNoError(t, err)
	equal(t, page.Title, "AH")

	requests := h.Fetcher.Requests()
	equal(t, len(requests), 3)
	equal(t, requests[0].CookieJar == requests[2].CookieJar && requests[1].CookieJar == requests[2].CookieJar, true)

	slept := h.Clock.Sleeps()
	equal(t, len(slept), 2)
	equal(t, slept[0], 250*time.Millisecond)
	equal(t, slept[1], 0*time.Second)
}

func TestWebsiteRetriesAreBounded(t *testing.T) {
	t.Parallel()

	h := websiteHarness(t, albertheijn.WithReadAttempts(2))
	h.Fetcher.PushResponse(albertheijn.FetchResponse{Status: 503, ContentType: "text/html"}).
		PushResponse(albertheijn.FetchResponse{Status: 503, ContentType: "text/html"})

	_, err := h.Client.Website().Page(background(), "/producten")

	apiErr := expectReason(t, err, albertheijn.ReasonAccessDenied)
	equal(t, apiErr.Status, 503)
	equal(t, len(h.Fetcher.Requests()), 2)
	equal(t, len(h.Clock.Sleeps()), 1)
	equal(t, h.Clock.Sleeps()[0], time.Second)
}

func TestWebsiteLongRetryAfterIsReturnedWithoutRetrying(t *testing.T) {
	t.Parallel()

	h := websiteHarness(t)
	h.Fetcher.PushResponse(albertheijn.FetchResponse{Status: 429, ContentType: "text/html", RetryAfter: "120"})

	_, err := h.Client.Website().Page(background(), "/producten")

	apiErr := expectReason(t, err, albertheijn.ReasonRateLimited)
	equal(t, apiErr.RetryAfter, 120*time.Second)
	equal(t, len(h.Fetcher.Requests()), 1)
	equal(t, len(h.Clock.Sleeps()), 0)
}

func TestNonTransientFetcherErrorsAreNotRetried(t *testing.T) {
	t.Parallel()

	h := websiteHarness(t, albertheijn.WithReadAttempts(3))
	h.Fetcher.PushError(&albertheijn.Error{Reason: albertheijn.ReasonTransport, Message: "curl exploded"})
	h.Fetcher.PushError(errors.New("plain failure"))

	_, err := h.Client.Website().Page(background(), "/producten")
	apiErr := expectReason(t, err, albertheijn.ReasonTransport)
	equal(t, apiErr.Message, "curl exploded")

	_, err = h.Client.Website().Page(background(), "/producten")
	expectReason(t, err, albertheijn.ReasonTransport)

	equal(t, len(h.Fetcher.Requests()), 2)
}

func TestTransientErrorsGiveUpAfterTheAttempts(t *testing.T) {
	t.Parallel()

	h := websiteHarness(t)
	transient := &albertheijn.Error{Reason: albertheijn.ReasonTransport, Message: "curl failed (exit 28)", Cause: albertheijn.ErrTransient}
	h.Fetcher.PushError(transient).PushError(transient)

	_, err := h.Client.Website().Page(background(), "/producten")

	expectReason(t, err, albertheijn.ReasonTransport)
	equal(t, errors.Is(err, albertheijn.ErrTransient), true)
	equal(t, len(h.Fetcher.Requests()), 2)
}

func TestExhaustedFetcherQueueIsAnError(t *testing.T) {
	t.Parallel()

	_, err := websiteHarness(t).Client.Website().Page(background(), "/producten")

	expectReason(t, err, albertheijn.ReasonTransport)
	equal(t, errors.Is(err, albertheijntest.ErrNoQueuedResponse), true)
}

func TestCancelledWebsiteCall(t *testing.T) {
	t.Parallel()

	h := websiteHarness(t, albertheijn.WithReadAttempts(3))
	ctx, cancel := contextWithCancel()

	h.Fetcher.PushError(&albertheijn.Error{Reason: albertheijn.ReasonTransport, Message: "x", Cause: albertheijn.ErrTransient})
	cancel()

	_, err := h.Client.Website().Page(ctx, "/producten")

	expectReason(t, err, albertheijn.ReasonConnection)
	equal(t, errors.Is(err, ctx.Err()), true)
}
