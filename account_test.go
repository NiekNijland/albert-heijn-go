package albertheijn_test

import (
	"strings"
	"testing"
	"time"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
	"github.com/NiekNijland/albert-heijn-go/albertheijntest"
)

func TestFavoriteListMutationsUseListItemIDsAndCheckSuccess(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	favorites := h.Member(t, "personal", "member", "refresh").Favorites()
	h.Transport.PushJSON(200, `{"data":{"favoriteListAddV2":{"status":"SUCCESS","result":{"id":"LIST-1","description":"Weekmenu"}}}}`)
	h.Transport.PushJSON(200, `{"data":{"favoriteListProductsAddV2":{"status":"SUCCESS"}}}`)
	h.Transport.PushJSON(200, `{"data":{"favoriteListProductsDeleteV2":{"status":"SUCCESS"}}}`)

	list, err := favorites.Create(background(), "Weekmenu")
	mustNoError(t, err)

	id, _ := list.GetString("id")
	equal(t, id, "LIST-1")

	mustNoError(t, favorites.AddProduct(background(), id, 129400, 2))
	mustNoError(t, favorites.RemoveItems(background(), id, []string{"item-7", "Item-8"}))

	requests := h.Transport.Requests()
	equal(t, len(requests), 3)
	contains(t, requestQuery(t, requests[0]), "mutation SdkFavoriteCreate($name: String!) { favoriteListAddV2(description: $name) { status errorMessage result { id description totalSize items { id productId quantity } } } }")
	equal(t, compact(t, requestVariables(t, requests[0])), `{"name":"Weekmenu"}`)
	equal(t, compact(t, requestVariables(t, requests[1])), `{"id":"LIST-1","products":[{"productId":129400,"quantity":2}]}`)
	contains(t, requestQuery(t, requests[2]), "favoriteListProductsDeleteV2(id: $id, itemIds: $items)")
	equal(t, compact(t, requestVariables(t, requests[2])), `{"id":"LIST-1","items":["ITEM-7","ITEM-8"]}`)
}

func TestFavoriteReads(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	favorites := h.Member(t, "personal", "member", "refresh").Favorites()
	h.Transport.PushJSON(200, `{"data":{"favoriteListV2":[{"id":"A"},{"id":"B"}]}}`)
	h.Transport.PushJSON(200, `{"data":{"favoriteListV2":[{"id":"A"}]}}`)
	h.Transport.PushJSON(200, `{"data":{"favoriteListV2":[]}}`)

	all, err := favorites.All(background())
	mustNoError(t, err)
	equal(t, len(all), 2)

	list, err := favorites.Get(background(), "a")
	mustNoError(t, err)
	id, _ := list.GetString("id")
	equal(t, id, "A")

	_, err = favorites.Get(background(), "missing")
	expectReason(t, err, albertheijn.ReasonNotFound)

	requests := h.Transport.Requests()
	equal(t, compact(t, requestVariables(t, requests[0])), `{"ids":[]}`)
	equal(t, compact(t, requestVariables(t, requests[1])), `{"ids":["A"]}`)
}

func TestFavoriteValidationHappensBeforeAnyRequest(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	favorites := h.Member(t, "personal", "member", "refresh").Favorites()

	fiftyOne := make([]string, 51)
	for index := range fiftyOne {
		fiftyOne[index] = "ID"
	}

	calls := map[string]func() error{
		"get bad id":      func() error { _, err := favorites.Get(background(), "bad id"); return err },
		"get empty":       func() error { _, err := favorites.Get(background(), ""); return err },
		"get long":        func() error { _, err := favorites.Get(background(), strings.Repeat("a", 101)); return err },
		"create blank":    func() error { _, err := favorites.Create(background(), "  "); return err },
		"create long":     func() error { _, err := favorites.Create(background(), strings.Repeat("a", 101)); return err },
		"add product":     func() error { return favorites.AddProduct(background(), "L", 0, 1) },
		"add quantity":    func() error { return favorites.AddProduct(background(), "L", 1, 100) },
		"add list id":     func() error { return favorites.AddProduct(background(), "L!", 1, 1) },
		"remove none":     func() error { return favorites.RemoveItems(background(), "L", nil) },
		"remove too many": func() error { return favorites.RemoveItems(background(), "L", fiftyOne) },
		"remove bad item": func() error { return favorites.RemoveItems(background(), "L", []string{"ok", "bad!"}) },
		"remove bad list": func() error { return favorites.RemoveItems(background(), "L_", []string{"ok"}) },
	}

	for name, call := range calls {
		if err := call(); err == nil {
			t.Errorf("%s: expected failure", name)
		} else {
			expectReason(t, err, albertheijn.ReasonInvalidArgument)
		}
	}

	equal(t, len(h.Transport.Requests()), 0)
}

func TestMalformedAndRejectedFavoriteChangesPreserveUnknownOutcome(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	favorites := h.Member(t, "personal", "member", "refresh").Favorites()
	h.Transport.PushJSON(200, `{"data":{"favoriteListAddV2":{"status":"SUCCESS","result":null}}}`)
	h.Transport.PushJSON(200, `{"data":{"favoriteListAddV2":{"status":"FAILURE"}}}`)
	h.Transport.PushJSON(200, `{"data":{"favoriteListProductsAddV2":{"status":"NOPE"}}}`)
	h.Transport.PushJSON(200, `{"data":{"favoriteListProductsDeleteV2":null}}`)

	_, err := favorites.Create(background(), "Weekmenu")
	apiErr := expectReason(t, err, albertheijn.ReasonInvalidResponse)
	equal(t, apiErr.OutcomeUnknown, true)

	_, err = favorites.Create(background(), "Weekmenu")
	apiErr = expectReason(t, err, albertheijn.ReasonMutationRejected)
	equal(t, apiErr.OutcomeUnknown, true)

	apiErr = expectReason(t, favorites.AddProduct(background(), "L", 1, 1), albertheijn.ReasonMutationRejected)
	equal(t, apiErr.OutcomeUnknown, true)

	apiErr = expectReason(t, favorites.RemoveItems(background(), "L", []string{"I"}), albertheijn.ReasonInvalidResponse)
	equal(t, apiErr.OutcomeUnknown, true)

	equal(t, len(h.Transport.Requests()), 4)
}

func TestReceiptsPreserveUpstreamAmountsAndUseTheSelectedProfile(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	account := h.Member(t, "personal", "selected-account", "refresh").Account()
	h.Transport.PushJSON(200, `{"data":{"posReceiptsPage":{"posReceipts":[{"id":"receipt-1","totalAmount":{"amount":12.34}}]}}}`)

	receipts, err := account.Receipts(background(), 10, 5)

	mustNoError(t, err)
	total, _ := receipts[0].GetObject("totalAmount")
	amount, _ := total.GetFloat("amount")
	equal(t, amount, 12.34)

	request := h.Transport.Requests()[0]
	equal(t, request.Header("Authorization"), "Bearer selected-account")
	equal(t, compact(t, requestVariables(t, request)), `{"offset":10,"limit":5}`)
	equal(t, requestQuery(t, request), "query SdkReceipts($offset: Int!, $limit: Int!) { posReceiptsPage(pagination: {offset: $offset, limit: $limit}) { posReceipts { id dateTime totalAmount { amount } } } }")
}

func TestAccountReads(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	account := h.Member(t, "personal", "member", "refresh").Account()
	h.Transport.PushJSON(200, `{"data":{"member":{"id":1,"name":{"first":"A","last":"B"}}}}`)
	h.Transport.PushJSON(200, `{"data":{"posReceiptDetails":{"id":"r1","products":[]}}}`)
	h.Transport.PushJSON(200, `{"id":"order-1"}`)

	profile, err := account.Profile(background())
	mustNoError(t, err)
	equal(t, compact(t, profile), `{"id":1,"name":{"first":"A","last":"B"}}`)

	receipt, err := account.Receipt(background(), "r1")
	mustNoError(t, err)
	equal(t, compact(t, receipt), `{"id":"r1","products":[]}`)

	order, err := account.ActiveOrder(background())
	mustNoError(t, err)
	equal(t, compact(t, order), `{"id":"order-1"}`)

	requests := h.Transport.Requests()
	equal(t, requestQuery(t, requests[0]), "query SdkMember { member { id name { first last } } }")
	equal(t, requests[2].URL, "https://api.ah.nl/mobile-services/order/v1/summaries/active?sortBy=DEFAULT")
	equal(t, requests[2].Header("Authorization"), "Bearer member")
}

func TestAccountValidationAndMalformedShapes(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	account := h.Member(t, "personal", "member", "refresh").Account()

	for name, call := range map[string]func() error{
		"offset":     func() error { _, err := account.Receipts(background(), -1, 1); return err },
		"limit zero": func() error { _, err := account.Receipts(background(), 0, 0); return err },
		"limit big":  func() error { _, err := account.Receipts(background(), 0, 101); return err },
		"id blank":   func() error { _, err := account.Receipt(background(), " "); return err },
		"id long":    func() error { _, err := account.Receipt(background(), strings.Repeat("x", 201)); return err },
	} {
		if err := call(); err == nil {
			t.Errorf("%s: expected failure", name)
		} else {
			expectReason(t, err, albertheijn.ReasonInvalidArgument)
		}
	}

	equal(t, len(h.Transport.Requests()), 0)

	for _, body := range []string{`{"data":{"member":null}}`, `{"data":{"member":[1]}}`, `{"data":{}}`} {
		h.Transport.PushJSON(200, body)

		_, err := account.Profile(background())
		expectReason(t, err, albertheijn.ReasonInvalidResponse)
	}

	h.Transport.PushJSON(200, `{"data":{"posReceiptsPage":{"posReceipts":"x"}}}`)

	_, err := account.Receipts(background(), 0, 1)
	expectReason(t, err, albertheijn.ReasonInvalidResponse)

	h.Transport.PushJSON(200, `{"data":{"posReceiptsPage":null}}`)

	_, err = account.Receipts(background(), 0, 1)
	expectReason(t, err, albertheijn.ReasonInvalidResponse)
}

func TestBonusPeriodsAndSectionsKeepGroupOffersSeparateFromProducts(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody)
	h.Transport.PushJSON(200, string(readFixture(t, "bonus.json")))
	h.Transport.PushJSON(200, `{"bonusGroups":[{"title":"Groente","id":77}]}`)

	periods, err := h.Client.Bonus().Periods(background())
	mustNoError(t, err)

	start, _ := periods[0].GetString("bonusStartDate")
	equal(t, start, "2026-09-14")

	section, err := h.Client.Bonus().Section(background(), "Groente & fruit", "2026-09-14")
	mustNoError(t, err)

	groups, _ := section.GetArray("bonusGroups")
	equal(t, len(groups), 1)

	request := h.Transport.Requests()[2]
	equal(t, request.URL, "https://api.ah.nl/mobile-services/bonuspage/v2/section?application=AHWEBSHOP&date=2026-09-14&promotionType=NATIONAL&category=Groente%20%26%20fruit")
}

func TestBonusSectionDefaultsToTodayInAmsterdam(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"2026-09-14T23:30:00Z": "2026-09-15",
		"2026-09-14T21:59:00Z": "2026-09-14",
		"2026-12-31T23:30:00Z": "2027-01-01",
		"2026-01-15T22:59:00Z": "2026-01-15",
		"2026-01-15T23:00:00Z": "2026-01-16",
		"2026-03-29T00:59:00Z": "2026-03-29",
		"2026-03-29T01:00:00Z": "2026-03-29",
		"2026-03-28T22:30:00Z": "2026-03-28",
		"2026-10-25T00:30:00Z": "2026-10-25",
		"2026-10-25T22:30:00Z": "2026-10-25",
		"2026-10-25T23:30:00Z": "2026-10-26",
	}

	for instant, date := range cases {
		t.Run(instant, func(t *testing.T) {
			t.Parallel()

			now, err := time.Parse(time.RFC3339, instant)
			mustNoError(t, err)

			h := newHarness(t)
			h.Clock.SetNow(now)
			h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, `{}`)

			_, err = h.Client.Bonus().Section(background(), "Groente", "")
			mustNoError(t, err)

			equal(t, h.Transport.Requests()[1].Query().Get("date"), date)
		})
	}
}

func TestBonusValidation(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	for name, args := range map[string][2]string{
		"blank category": {" ", "2026-09-14"},
		"long category":  {strings.Repeat("a", 201), "2026-09-14"},
		"not a date":     {"Groente", "tomorrow"},
		"not padded":     {"Groente", "2026-9-1"},
		"impossible":     {"Groente", "2026-02-30"},
		"slashes":        {"Groente", "2026/09/14"},
	} {
		_, err := h.Client.Bonus().Section(background(), args[0], args[1])
		if err == nil {
			t.Errorf("%s: expected failure", name)

			continue
		}

		expectReason(t, err, albertheijn.ReasonInvalidArgument)
	}

	equal(t, len(h.Transport.Requests()), 0)

	h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, `{"periods":{"a":1}}`)

	_, err := h.Client.Bonus().Periods(background())
	expectReason(t, err, albertheijn.ReasonInvalidResponse)
}

func TestForProfileNeverChangesAnotherClient(t *testing.T) {
	t.Parallel()

	h := albertheijntest.NewHarness(t)

	personal, err := h.Client.ForProfile("personal")
	mustNoError(t, err)

	equal(t, h.Client.Profile(), "anonymous")
	equal(t, personal.Profile(), "personal")
	equal(t, personal.Auth() == h.Client.Auth(), true)
	equal(t, personal.Config().ClientID, "appie-ios")
}
