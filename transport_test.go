package albertheijn_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
	"github.com/NiekNijland/albert-heijn-go/albertheijntest"
)

const (
	memberQuery   = `{"data":{"member":{"id":123}}}`
	basketAddBody = `{"data":{"basketItemsAdd":{"status":"SUCCESS","result":{"itemsInList":[]}}}}`
	authRequired  = `{"errors":[{"extensions":{"code":"UNAUTHENTICATED"}}]}`
)

func sleeps(h *albertheijntest.Harness) []time.Duration {
	return h.Clock.Sleeps()
}

func TestReadsRetryTransientFailuresWithBoundedDelay(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(503, `{}`).PushJSON(200, `{"periods":[]}`)

	periods, err := h.Client.Bonus().Periods(background())

	mustNoError(t, err)
	equal(t, len(periods), 0)
	equal(t, len(h.Transport.Requests()), 3)
	equal(t, len(sleeps(h)), 1)
	equal(t, sleeps(h)[0], time.Second)
}

func TestRetryAfterWithinTwoSecondsIsSlept(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody)
	h.Transport.PushResponse(albertheijn.NewResponse(429, `{}`).WithHeader("Retry-After", "2"))
	h.Transport.PushJSON(200, `{"periods":[]}`)

	_, err := h.Client.Bonus().Periods(background())

	mustNoError(t, err)
	equal(t, len(sleeps(h)), 1)
	equal(t, sleeps(h)[0], 2*time.Second)
}

func TestConnectionErrorsRetryWithGrowingDelayAndAreClamped(t *testing.T) {
	t.Parallel()

	h := newHarness(t, albertheijn.WithReadAttempts(10))
	h.Transport.PushJSON(200, anonymousTokenBody)
	h.Transport.PushError(errors.New("reset")).PushError(errors.New("reset")).PushError(errors.New("reset"))

	_, err := h.Client.Bonus().Periods(background())

	apiErr := expectReason(t, err, albertheijn.ReasonConnection)
	equal(t, apiErr.OutcomeUnknown, false)
	equal(t, apiErr.Message, "Cannot reach AH. Check connectivity before trying again.")
	equal(t, len(h.Transport.Requests()), 4)
	equal(t, len(sleeps(h)), 2)
	equal(t, sleeps(h)[0], 250*time.Millisecond)
	equal(t, sleeps(h)[1], 500*time.Millisecond)

	low := newHarness(t, albertheijn.WithReadAttempts(0))
	low.Transport.PushJSON(200, anonymousTokenBody).PushError(errors.New("reset"))

	_, err = low.Client.Bonus().Periods(background())
	expectReason(t, err, albertheijn.ReasonConnection)
	equal(t, len(low.Transport.Requests()), 2)
	equal(t, len(sleeps(low)), 0)
}

func TestMutationTimeoutIsNotRetriedAndReportsUnknownOutcome(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Member(t, "personal", "private-token", "refresh")
	h.Transport.PushError(errors.New("timeout"))

	client, err := h.Client.ForProfile("personal")
	mustNoError(t, err)

	_, err = client.Basket().Add(background(), 129400, 1)

	apiErr := expectReason(t, err, albertheijn.ReasonConnection)
	equal(t, apiErr.OutcomeUnknown, true)
	equal(t, albertheijn.IsOutcomeUnknown(err), true)
	equal(t, strings.Contains(err.Error(), "private-token"), false)
	equal(t, len(h.Transport.Requests()), 1)
	equal(t, len(sleeps(h)), 0)
}

func TestWritesAreNeverReplayedOnServerErrors(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	client := h.Member(t, "personal", "member", "refresh")
	h.Transport.PushJSON(503, `{}`).PushJSON(200, basketAddBody)

	_, err := client.Basket().Add(background(), 129400, 1)

	apiErr := expectReason(t, err, albertheijn.ReasonUpstream)
	equal(t, apiErr.Status, 503)
	equal(t, apiErr.OutcomeUnknown, true)
	equal(t, len(h.Transport.Requests()), 1)
	equal(t, len(sleeps(h)), 0)
	equal(t, h.Transport.Remaining(), 1)
}

func TestLongRetryAfterIsReportedWithoutSleepingOrRetrying(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody)
	h.Transport.PushResponse(albertheijn.NewResponse(429, `{}`).WithHeader("Retry-After", "120"))

	_, err := h.Client.Bonus().Periods(background())

	apiErr := expectReason(t, err, albertheijn.ReasonRateLimited)
	equal(t, apiErr.RetryAfter, 120*time.Second)
	equal(t, apiErr.HasRetryAfter, true)
	equal(t, apiErr.Status, 429)
	equal(t, len(h.Transport.Requests()), 2)
	equal(t, len(sleeps(h)), 0)
}

func TestHTTPDateRetryAfterDoesNotCauseAnEarlyRetry(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody)
	h.Transport.PushResponse(albertheijn.NewResponse(429, `{}`).WithHeader("Retry-After", "Mon, 14 Sep 2026 12:02:00 GMT"))

	_, err := h.Client.Bonus().Periods(background())

	apiErr := expectReason(t, err, albertheijn.ReasonRateLimited)
	equal(t, apiErr.RetryAfter, 120*time.Second)
	equal(t, len(sleeps(h)), 0)
}

func TestHTTPStatusMapping(t *testing.T) {
	t.Parallel()

	cases := map[int]albertheijn.Reason{
		401: albertheijn.ReasonAuthentication,
		403: albertheijn.ReasonAccessDenied,
		404: albertheijn.ReasonNotFound,
		429: albertheijn.ReasonRateLimited,
		400: albertheijn.ReasonUpstream,
		500: albertheijn.ReasonUpstream,
		302: albertheijn.ReasonUpstream,
	}

	for status, reason := range cases {
		t.Run(string(reason)+"-"+itoa(status), func(t *testing.T) {
			t.Parallel()

			h := newHarness(t, albertheijn.WithReadAttempts(1))
			h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(status, `{"secret":"body"}`)

			if status == 401 {
				h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(status, `{"secret":"body"}`)
			}

			_, err := h.Client.Bonus().Periods(background())

			apiErr := expectReason(t, err, reason)
			equal(t, apiErr.Status, status)
			equal(t, apiErr.Message, "AH request failed (HTTP "+itoa(status)+").")
		})
	}
}

func TestSuccessStatusWithHTMLIsNotTreatedAsAPIData(t *testing.T) {
	t.Parallel()

	for name, body := range map[string]string{"html": `<html>Challenge</html>`, "scalar": `"text"`, "empty": ``, "list": `[1]`} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t)
			h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, body)

			_, err := h.Client.Bonus().Periods(background())

			expectReason(t, err, albertheijn.ReasonInvalidResponse)
			equal(t, len(h.Transport.Requests()), 2)
		})
	}
}

func TestEmptyBodiesAreEmptyObjects(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	client := h.Member(t, "personal", "member", "refresh")
	h.Transport.PushResponse(albertheijn.NewResponse(204, "")).PushJSON(200, `[]`)

	for range 2 {
		order, err := client.Account().ActiveOrder(background())

		mustNoError(t, err)
		equal(t, order.Len(), 0)
	}
}

func TestRejectedReadTokenIsRefreshedOnce(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	client := h.Member(t, "personal", "old", "refresh")
	h.Transport.PushJSON(401, `{}`).PushJSON(200, refreshedBody).PushJSON(200, memberQuery)

	profile, err := client.Account().Profile(background())

	mustNoError(t, err)
	id, _ := profile.GetInt("id")
	equal(t, id, int64(123))

	saved, _ := stored(t, h, "personal")
	equal(t, saved.RefreshToken, "refresh")

	requests := h.Transport.Requests()
	equal(t, len(requests), 3)
	equal(t, requests[0].Header("Authorization"), "Bearer old")
	equal(t, requests[1].Path(), "/mobile-auth/v1/auth/token/refresh")
	equal(t, requests[2].Header("Authorization"), "Bearer new")
}

func TestSecondRejectionOfAReadFails(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	client := h.Member(t, "personal", "old", "refresh")
	h.Transport.PushJSON(401, `{}`).PushJSON(200, refreshedBody).PushJSON(401, `{}`)

	_, err := client.Account().Profile(background())

	expectReason(t, err, albertheijn.ReasonAuthentication)
	equal(t, len(h.Transport.Requests()), 3)

	saved, _ := stored(t, h, "personal")
	equal(t, saved.Usable(h.Clock.Now()), false)
}

func TestGraphQLAuthenticationErrorsRefreshReadsOnce(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	client := h.Member(t, "personal", "old", "refresh")
	h.Transport.PushJSON(200, authRequired).PushJSON(200, refreshedBody).PushJSON(200, memberQuery)

	_, err := client.Account().Profile(background())

	mustNoError(t, err)
	equal(t, len(h.Transport.Requests()), 3)
}

func TestRepeatedGraphQLAuthenticationRejectionsStopAfterOneRefresh(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	client := h.Member(t, "personal", "old", "refresh")
	h.Transport.PushJSON(200, authRequired).PushJSON(200, refreshedBody).PushJSON(200, authRequired)

	_, err := client.Account().Profile(background())

	expectReason(t, err, albertheijn.ReasonAuthentication)
	equal(t, len(h.Transport.Requests()), 3)

	saved, _ := stored(t, h, "personal")
	equal(t, saved.Usable(h.Clock.Now()), false)
}

func TestRejectedMutationsOnlyRefreshOnTheNextExplicitCall(t *testing.T) {
	t.Parallel()

	for _, status := range []int{401, 200} {
		t.Run(itoa(status), func(t *testing.T) {
			t.Parallel()

			h := newHarness(t)
			client := h.Member(t, "personal", "old", "refresh")
			h.Transport.PushJSON(status, authRequired).PushJSON(200, refreshedBody).PushJSON(200, basketAddBody)

			_, err := client.Basket().Add(background(), 129400, 1)

			expectReason(t, err, albertheijn.ReasonAuthentication)
			equal(t, len(h.Transport.Requests()), 1)

			saved, _ := stored(t, h, "personal")
			equal(t, saved.Usable(h.Clock.Now()), false)

			basket, err := client.Basket().Add(background(), 129400, 1)

			mustNoError(t, err)
			items, _ := basket.GetArray("itemsInList")
			equal(t, len(items), 0)
			equal(t, len(h.Transport.Requests()), 3)
		})
	}
}

func TestRequestShape(t *testing.T) {
	t.Parallel()

	h := newHarness(t, albertheijn.WithUserAgent("Test/1"))
	h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, albertheijntest.SearchJSON(0, 30, 0, 0))

	_, err := h.Client.Products().Search(background(), albertheijn.SearchOptions{Query: "melk vol & meer", TaxonomyID: 6401, Brand: "AH"})
	mustNoError(t, err)

	token, search := h.Transport.Requests()[0], h.Transport.Requests()[1]

	equal(t, token.Method, "POST")
	equal(t, token.Header("Authorization"), "")
	equal(t, token.URL, "https://api.ah.nl/mobile-auth/v1/auth/token/anonymous")
	equal(t, string(token.Body), `{"clientId":"appie-ios"}`)

	equal(t, search.Method, "GET")
	equal(t, search.URL, "https://api.ah.nl/mobile-services/product/search/v2?query=melk%20vol%20%26%20meer&page=0&size=30&sortOn=RELEVANCE&taxonomyId=6401&brand=AH")
	equal(t, search.Header("Accept"), "application/json")
	equal(t, search.Header("content-type"), "application/json")
	equal(t, search.Header("User-Agent"), "Test/1")
	equal(t, search.Header("x-application"), "AHWEBSHOP")
	equal(t, search.Header("Authorization"), "Bearer anon")
	equal(t, len(search.Body), 0)
	equal(t, search.Query().Get("query"), "melk vol & meer")
}

func TestGraphQLRequestSerialisesEmptyVariablesAsAnObject(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	client := h.Member(t, "personal", "member", "refresh")
	h.Transport.PushJSON(200, `{"data":{"basket":{}}}`)

	_, err := client.Basket().Get(background())
	mustNoError(t, err)

	body := string(h.Transport.Requests()[0].Body)
	contains(t, body, `"variables":{}`)
	equal(t, strings.HasPrefix(body, `{"query":"query SdkBasket { basket { summary { orderId state quantity`), true)
}

func TestRawPathsOutsideTheAPIAreRejected(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	for _, path := range []string{"/other/path", "mobile-services/x", "/mobile-services/../x y", "/graphql/extra", "https://evil.example/mobile-services/x", "/mobile-services/x?y=1", ""} {
		expectReason(t, h.Client.Send(background(), "GET", path), albertheijn.ReasonInvalidArgument)
	}

	equal(t, len(h.Transport.Requests()), 0)
}

func TestCancellationAbortsRetrySleepsImmediately(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	ctx, cancel := context.WithCancel(background())

	h.Transport.PushJSON(200, anonymousTokenBody)
	h.Transport.PushResponder(func(*albertheijn.Request) (*albertheijn.Response, error) {
		cancel()

		return albertheijn.NewResponse(503, `{}`), nil
	})

	_, err := h.Client.Bonus().Periods(ctx)

	expectReason(t, err, albertheijn.ReasonConnection)
	equal(t, errors.Is(err, context.Canceled), true)
	equal(t, len(sleeps(h)), 0)
}

func TestCancellationDuringARequestIsInterruptionNotConnectionFailure(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	client := h.Member(t, "personal", "member", "refresh")
	ctx, cancel := context.WithCancel(background())

	h.Transport.PushResponder(func(*albertheijn.Request) (*albertheijn.Response, error) {
		cancel()

		return nil, ctx.Err()
	})

	_, err := client.Basket().Add(ctx, 129400, 1)

	apiErr := expectReason(t, err, albertheijn.ReasonConnection)
	equal(t, apiErr.OutcomeUnknown, true)
	equal(t, errors.Is(err, context.Canceled), true)
	equal(t, len(h.Transport.Requests()), 1)
}

func TestRequestAndResponseStringsHideSecrets(t *testing.T) {
	t.Parallel()

	request := &albertheijn.Request{
		Method:  "POST",
		URL:     "https://api.ah.nl/graphql?x=1",
		Headers: []albertheijn.Header{{Name: "Authorization", Value: "Bearer secret"}},
		Body:    []byte(`{"code":"secret"}`),
	}
	response := albertheijn.NewResponse(200, `{"access_token":"secret"}`).WithHeader("Set-Cookie", "secret")

	for _, text := range []string{request.String(), request.GoString(), response.String(), response.GoString()} {
		equal(t, strings.Contains(text, "secret"), false)
	}

	contains(t, request.String(), "POST /graphql headers: [Authorization] body: 17 bytes")
	contains(t, response.String(), "albertheijn.Response{200 headers: [Set-Cookie] body: 25 bytes}")
	equal(t, response.Header("set-cookie"), "secret")
}

func TestHTTPTransportAgainstALocalServer(t *testing.T) {
	t.Parallel()

	server := newLocalServer(t)

	client, err := albertheijn.New(albertheijn.WithBaseURL(server.URL))
	mustNoError(t, err)

	periods, err := client.Bonus().Periods(background())

	mustNoError(t, err)
	equal(t, len(periods), 1)
	equal(t, server.sawHeader("X-Application"), "AHWEBSHOP")
}
