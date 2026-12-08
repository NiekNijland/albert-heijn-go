package albertheijn_test

import (
	"errors"
	"strings"
	"sync"
	"testing"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
	"github.com/NiekNijland/albert-heijn-go/albertheijntest"
)

func basketOK(operation, items string) string {
	return `{"data":{"` + operation + `":{"status":"SUCCESS","result":{"itemsInList":` + items + `}}}}`
}

func TestAddUpdateAndRemoveUseDistinctOperations(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	basket := h.Member(t, "personal", "member", "refresh").Basket()
	h.Transport.PushJSON(200, basketOK("basketItemsAdd", `[{"id":129400,"quantity":3}]`))
	h.Transport.PushJSON(200, basketOK("basketItemsUpdate", `[{"id":129400,"quantity":2}]`))
	h.Transport.PushJSON(200, basketOK("basketItemsDelete", `[]`))
	h.Transport.PushJSON(200, basketOK("basketItemsDelete", `[]`))

	added, err := basket.Add(background(), 129400, 1)
	mustNoError(t, err)
	items, _ := added.GetArray("itemsInList")
	equal(t, len(items), 1)

	_, err = basket.SetQuantity(background(), 129400, 2)
	mustNoError(t, err)

	_, err = basket.SetQuantity(background(), 129400, 0)
	mustNoError(t, err)

	_, err = basket.Remove(background(), 129400)
	mustNoError(t, err)

	requests := h.Transport.Requests()

	contains(t, requestQuery(t, requests[0]), "mutation SdkBasketChange($items: [BasketMutation!]!) { basketItemsAdd(items: $items) { status errorMessage result { summary { orderId")
	equal(t, compact(t, requestVariables(t, requests[0])), `{"items":[{"id":129400,"quantity":1,"description":null}]}`)
	contains(t, requestQuery(t, requests[1]), "basketItemsUpdate(")
	equal(t, compact(t, requestVariables(t, requests[1])), `{"items":[{"id":129400,"quantity":2,"description":null}]}`)

	for _, request := range requests[2:] {
		contains(t, requestQuery(t, request), "[BasketDelete!]!) { basketItemsDelete(")
		equal(t, compact(t, requestVariables(t, request)), `{"items":[{"id":129400,"description":null}]}`)
	}

	equal(t, requests[0].Header("Authorization"), "Bearer member")
}

func TestBasketGetUsesTheExactDocument(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	basket := h.Member(t, "personal", "member", "refresh").Basket()
	h.Transport.PushJSON(200, `{"data":{"basket":{"summary":{}}}}`)

	_, err := basket.Get(background())
	mustNoError(t, err)

	equal(t, requestQuery(t, h.Transport.Requests()[0]),
		"query SdkBasket { basket { summary { orderId state quantity price { totalPrice { amount } discount { amount } } } itemsInList { id quantity } itemsInOrder { id quantity isClosed } } }")
}

func TestGraphQLPartialDataAndBusinessFailuresAreNotReportedAsSuccess(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	basket := h.Member(t, "personal", "member", "refresh").Basket()
	h.Transport.PushJSON(200, `{"data":{"basketItemsAdd":{"result":[]}},"errors":[{"message":"private body","extensions":{"code":"INTERNAL_SERVER_ERROR"}}]}`)
	h.Transport.PushJSON(200, `{"data":{"basketItemsAdd":{"status":"FAILURE","errorMessage":"private body"}}}`)

	for _, reason := range []albertheijn.Reason{albertheijn.ReasonGraphQL, albertheijn.ReasonMutationRejected} {
		_, err := basket.Add(background(), 129400, 1)

		apiErr := expectReason(t, err, reason)
		equal(t, strings.Contains(apiErr.Message, "private body"), false)
		equal(t, apiErr.OutcomeUnknown, true)
	}

	equal(t, len(h.Transport.Requests()), 2)
}

func TestInvalidBatchesAndItemsDoNotSendAnyRequest(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	basket := h.Member(t, "personal", "member", "refresh").Basket()

	tooMany := make([]albertheijn.BasketItem, 51)
	for index := range tooMany {
		tooMany[index] = albertheijn.BasketItem{ID: index + 1, Quantity: 1}
	}

	for name, items := range map[string][]albertheijn.BasketItem{
		"empty":     {},
		"duplicate": {{ID: 1, Quantity: 1}, {ID: 1, Quantity: 2}},
		"negative":  {{ID: 1, Quantity: -1}},
		"zero":      {{ID: 1, Quantity: 0}},
		"large":     {{ID: 1, Quantity: 100}},
		"bad id":    {{ID: 0, Quantity: 1}},
		"too many":  tooMany,
	} {
		_, err := basket.AddMany(background(), items)
		if err == nil {
			t.Errorf("%s: expected validation failure", name)

			continue
		}

		expectReason(t, err, albertheijn.ReasonInvalidArgument)
	}

	for _, call := range []func() error{
		func() error { _, err := basket.Add(background(), 0, 1); return err },
		func() error { _, err := basket.Add(background(), 1, 0); return err },
		func() error { _, err := basket.Add(background(), 1, 100); return err },
		func() error { _, err := basket.SetQuantity(background(), 1, -1); return err },
		func() error { _, err := basket.SetQuantity(background(), 1, 100); return err },
		func() error { _, err := basket.Remove(background(), 0); return err },
		func() error { _, err := basket.AddChecked(background(), 0, 1); return err },
		func() error { _, err := basket.SetQuantityChecked(background(), 1, 100); return err },
	} {
		expectReason(t, call(), albertheijn.ReasonInvalidArgument)
	}

	equal(t, len(h.Transport.Requests()), 0)
}

func TestAddManySendsEveryItem(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	basket := h.Member(t, "personal", "member", "refresh").Basket()
	h.Transport.PushJSON(200, basketOK("basketItemsAdd", `[]`))

	_, err := basket.AddMany(background(), []albertheijn.BasketItem{{ID: 129400, Quantity: 1}, {ID: 4160, Quantity: 2}})

	mustNoError(t, err)
	equal(t, compact(t, requestVariables(t, h.Transport.Requests()[0])),
		`{"items":[{"id":129400,"quantity":1,"description":null},{"id":4160,"quantity":2,"description":null}]}`)
}

func TestMalformedWriteResponsesPreserveUncertaintyWithoutReplaying(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	basket := h.Member(t, "personal", "member", "refresh").Basket()

	for _, body := range []string{
		`{"data":null}`,
		`{"errors":"malformed"}`,
		`{"data":{"basketItemsAdd":null}}`,
		`{"data":{"basketItemsAdd":{"status":"SUCCESS","result":null}}}`,
		`{"errors":[{"extensions":{"code":5}}]}`,
		`{"errors":[7]}`,
		`{"errors":[{"extensions":[1]}]}`,
	} {
		h.Transport.PushJSON(200, body)
	}

	for attempt := 1; attempt <= 7; attempt++ {
		_, err := basket.Add(background(), 129400, 1)

		apiErr := expectReason(t, err, albertheijn.ReasonInvalidResponse)
		equal(t, apiErr.OutcomeUnknown, true)
		equal(t, len(h.Transport.Requests()), attempt)
	}
}

func TestTokenFailuresBeforeAWriteDoNotReportAnUnknownCartOutcome(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		push   func(*albertheijntest.FakeTransport)
		reason albertheijn.Reason
		status int
	}{
		"malformed token":    {func(tr *albertheijntest.FakeTransport) { tr.PushJSON(200, `{"access_token":null}`) }, albertheijn.ReasonInvalidResponse, 0},
		"refresh 503":        {func(tr *albertheijntest.FakeTransport) { tr.PushJSON(503, `{}`) }, albertheijn.ReasonUpstream, 503},
		"refresh connection": {func(tr *albertheijntest.FakeTransport) { tr.PushError(errors.New("down")) }, albertheijn.ReasonConnection, 0},
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t)
			seed(t, h, albertheijn.TokenSet{AccessToken: "expired", RefreshToken: "refresh", Authenticated: true})
			test.push(h.Transport)

			client, err := h.Client.ForProfile("personal")
			mustNoError(t, err)

			_, err = client.Basket().Add(background(), 129400, 1)

			apiErr := expectReason(t, err, test.reason)
			equal(t, apiErr.OutcomeUnknown, false)
			equal(t, apiErr.Status, test.status)
			equal(t, len(h.Transport.Requests()), 1)
			equal(t, h.Transport.Requests()[0].Path(), "/mobile-auth/v1/auth/token/refresh")
		})
	}
}

func TestAssertNoOrderContext(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		basket string
		want   albertheijn.Reason
	}{
		"clean null items":    {albertheijntest.BasketJSON("null", "null", "[]", "null"), ""},
		"clean empty items":   {albertheijntest.BasketJSON("null", "null", "[]", "[]"), ""},
		"order id":            {albertheijntest.BasketJSON(`"ORDER-1"`, "null", "[]", "null"), albertheijn.ReasonOrderProtected},
		"state":               {albertheijntest.BasketJSON("null", `"OPEN"`, "[]", "null"), albertheijn.ReasonOrderProtected},
		"items in order":      {albertheijntest.BasketJSON("null", "null", "[]", `[{"id":1,"quantity":1}]`), albertheijn.ReasonOrderProtected},
		"order id missing":    {`{"summary":{"state":null},"itemsInOrder":null}`, albertheijn.ReasonOrderProtected},
		"state missing":       {`{"summary":{"orderId":null},"itemsInOrder":null}`, albertheijn.ReasonOrderProtected},
		"items key missing":   {`{"summary":{"orderId":null,"state":null}}`, albertheijn.ReasonInvalidResponse},
		"summary missing":     {`{"itemsInOrder":null}`, albertheijn.ReasonInvalidResponse},
		"summary wrong shape": {`{"summary":3,"itemsInOrder":null}`, albertheijn.ReasonInvalidResponse},
		"items wrong shape":   {`{"summary":{"orderId":null,"state":null},"itemsInOrder":"x"}`, albertheijn.ReasonInvalidResponse},
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := albertheijn.AssertNoOrderContext(mustParse(t, test.basket))

			if test.want == "" {
				mustNoError(t, err)

				return
			}

			apiErr := expectReason(t, err, test.want)

			if test.want == albertheijn.ReasonOrderProtected {
				equal(t, apiErr.Message, "This basket is linked to an order or its separate shopping-list context could not be established. Cart changes are blocked.")
			}
		})
	}
}

func TestCheckedChangesReadTheBasketFirst(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	basket := h.Member(t, "personal", "member", "refresh").Basket()
	clean := albertheijntest.GraphQLJSON(`{"basket":` + albertheijntest.BasketJSON("null", "null", "[]", "null") + `}`)

	h.Transport.PushJSON(200, clean).PushJSON(200, basketOK("basketItemsAdd", `[]`))
	h.Transport.PushJSON(200, clean).PushJSON(200, basketOK("basketItemsUpdate", `[]`))
	h.Transport.PushJSON(200, clean).PushJSON(200, basketOK("basketItemsDelete", `[]`))

	_, err := basket.AddChecked(background(), 1, 2)
	mustNoError(t, err)
	_, err = basket.SetQuantityChecked(background(), 1, 3)
	mustNoError(t, err)
	_, err = basket.SetQuantityChecked(background(), 1, 0)
	mustNoError(t, err)

	var operations []string

	for _, request := range h.Transport.Requests() {
		query := requestQuery(t, request)

		switch {
		case strings.Contains(query, "SdkBasket {"):
			operations = append(operations, "read")
		case strings.Contains(query, "basketItemsAdd"):
			operations = append(operations, "add")
		case strings.Contains(query, "basketItemsUpdate"):
			operations = append(operations, "update")
		default:
			operations = append(operations, "delete")
		}
	}

	equal(t, strings.Join(operations, ","), "read,add,read,update,read,delete")
}

func TestCheckedChangesAreBlockedForOrderBaskets(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	basket := h.Member(t, "personal", "member", "refresh").Basket()
	locked := albertheijntest.GraphQLJSON(`{"basket":` + albertheijntest.BasketJSON(`"ORDER-1"`, `"OPEN"`, "[]", `[{"id":1,"quantity":1,"isClosed":false}]`) + `}`)
	h.Transport.PushJSON(200, locked).PushJSON(200, locked)

	_, err := basket.AddChecked(background(), 1, 1)
	expectReason(t, err, albertheijn.ReasonOrderProtected)

	_, err = basket.SetQuantityChecked(background(), 1, 1)
	expectReason(t, err, albertheijn.ReasonOrderProtected)

	equal(t, len(h.Transport.Requests()), 2)
	equal(t, h.Transport.Remaining(), 0)
}

func TestCheckedChangesPropagateReadFailures(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	basket := h.Member(t, "personal", "member", "refresh").Basket()
	h.Transport.PushJSON(200, `{"data":{"basket":3}}`)

	_, err := basket.AddChecked(background(), 1, 1)

	apiErr := expectReason(t, err, albertheijn.ReasonInvalidResponse)
	equal(t, apiErr.OutcomeUnknown, false)
	equal(t, len(h.Transport.Requests()), 1)
}

func TestConcurrentCheckedChangesFailWithTokenBusyInsteadOfInterleaving(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	client := h.Member(t, "personal", "member", "refresh")
	other, err := client.ForProfile("other")
	mustNoError(t, err)

	entered := make(chan struct{})
	release := make(chan struct{})

	var (
		mu     sync.Mutex
		events []string
	)

	respond := func(req *albertheijn.Request) (*albertheijn.Response, error) {
		query := requestQuery(t, req)

		mu.Lock()
		defer mu.Unlock()

		if strings.Contains(query, "SdkBasket {") {
			events = append(events, "read")

			close(entered)
			mu.Unlock()
			<-release
			mu.Lock()

			return albertheijn.NewResponse(200, albertheijntest.GraphQLJSON(`{"basket":`+albertheijntest.BasketJSON("null", "null", "[]", "null")+`}`)), nil
		}

		events = append(events, "write")

		return albertheijn.NewResponse(200, basketOK("basketItemsAdd", `[]`)), nil
	}

	h.Transport.PushResponder(respond).PushResponder(respond)

	done := make(chan error)

	go func() {
		_, err := client.Basket().AddChecked(background(), 1, 1)
		done <- err
	}()

	<-entered

	_, err = client.Basket().SetQuantityChecked(background(), 1, 2)
	apiErr := expectReason(t, err, albertheijn.ReasonTokenBusy)
	equal(t, apiErr.Message, "Another cart operation is running. Read the basket before retrying.")
	equal(t, apiErr.OutcomeUnknown, false)

	close(release)
	mustNoError(t, <-done)

	// The lock is released afterwards, and another profile never contended.
	mu.Lock()
	defer mu.Unlock()

	equal(t, strings.Join(events, ","), "read,write")
	equal(t, other.Profile(), "other")
}

func TestCheckedChangeGivesUpWaitingWhenTheContextEnds(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	basket := h.Member(t, "personal", "member", "refresh").Basket()
	ctx, cancel := contextWithCancel()

	cancel()

	_, err := basket.AddChecked(ctx, 1, 1)

	expectReason(t, err, albertheijn.ReasonConnection)
	equal(t, errors.Is(err, ctx.Err()), true)
	equal(t, len(h.Transport.Requests()), 0)
}
