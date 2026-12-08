package albertheijn_test

import (
	"math"
	"strings"
	"testing"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
)

func TestProductExtrasUseTheirDocumentsAndVariables(t *testing.T) {
	t.Parallel()

	h := graphqlHarness(t, "productCrossSellsV2.json")
	crossSells, err := h.Client.Products().CrossSells(background(), 129400, 0)
	mustNoError(t, err)

	products, _ := crossSells.GetArray("products")
	equal(t, len(products) > 0, true)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"productId":129400,"limit":10,"offset":0}`)

	h = graphqlHarness(t, "productAlternatives.json")
	alternatives, err := h.Client.Products().Alternatives(background(), 1525, 0)
	mustNoError(t, err)

	products, _ = alternatives.GetArray("products")
	equal(t, len(products) > 0, true)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"productId":1525,"size":10}`)

	h = graphqlHarness(t, "productOtherSorts.json")
	sorts, err := h.Client.Products().OtherSorts(background(), 1525)
	mustNoError(t, err)
	equal(t, len(sorts) > 0, true)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"productId":1525}`)

	h = newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, `{"data":{"productConvertId":129400}}`)
	converted, err := h.Client.Products().ConvertID(background(), 571118)
	mustNoError(t, err)
	equal(t, converted, 129400)
	equal(t, compact(t, requestVariables(t, h.Transport.Requests()[1])), `{"sourceId":571118}`)
}

func TestProductExtrasValidateAndRejectBadShapes(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	products := h.Client.Products()

	_, err := products.CrossSells(background(), 0, 5)
	expectReason(t, err, albertheijn.ReasonInvalidArgument)

	for _, limit := range []int{-1, 51} {
		_, err = products.CrossSells(background(), 1, limit)
		expectReason(t, err, albertheijn.ReasonInvalidArgument)
	}

	_, err = products.CrossSells(background(), 1<<31, 5)
	expectReason(t, err, albertheijn.ReasonInvalidArgument)

	for _, size := range []int{-1, 101} {
		_, err = products.Alternatives(background(), 1, size)
		expectReason(t, err, albertheijn.ReasonInvalidArgument)
	}

	_, err = products.Alternatives(background(), 0, 5)
	expectReason(t, err, albertheijn.ReasonInvalidArgument)

	_, err = products.OtherSorts(background(), 0)
	expectReason(t, err, albertheijn.ReasonInvalidArgument)

	_, err = products.ConvertID(background(), 0)
	expectReason(t, err, albertheijn.ReasonInvalidArgument)
	equal(t, len(h.Transport.Requests()), 0)

	h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, `{"data":{"productConvertId":null}}`)
	_, err = products.ConvertID(background(), 5)
	expectReason(t, err, albertheijn.ReasonNotFound)

	h.Transport.PushJSON(200, `{"data":{"productConvertId":"x"}}`)
	_, err = products.ConvertID(background(), 5)
	expectReason(t, err, albertheijn.ReasonInvalidResponse)

	h.Transport.PushJSON(200, `{"data":{"productCrossSellsV2":[1]}}`)
	_, err = products.CrossSells(background(), 5, 5)
	expectReason(t, err, albertheijn.ReasonInvalidResponse)

	h.Transport.PushJSON(200, `{"data":{"productOtherSorts":null}}`)
	_, err = products.OtherSorts(background(), 5)
	expectReason(t, err, albertheijn.ReasonInvalidResponse)
}

func TestCategories(t *testing.T) {
	t.Parallel()

	h := graphqlHarness(t, "productTopLevelTaxonomies.json")
	top, err := h.Client.Categories().TopLevel(background())
	mustNoError(t, err)
	equal(t, len(top), 30)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{}`)

	h = graphqlHarness(t, "productTaxonomyById-6401.json")
	tree, err := h.Client.Categories().Tree(background(), 6401)
	mustNoError(t, err)
	equal(t, len(tree), 156)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"id":6401}`)

	h = graphqlHarness(t, "productTaxonomyByName-kaas.json")
	byName, err := h.Client.Categories().ByName(background(), "kaas")
	mustNoError(t, err)
	equal(t, len(byName) > 0, true)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"slug":"kaas"}`)

	h = graphqlHarness(t, "productTaxonomyPath.json")
	path, err := h.Client.Categories().Path(background(), []int{129400, 1525})
	mustNoError(t, err)
	equal(t, len(path) > 0, true)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"productIds":[129400,1525]}`)
}

func TestCategoryProductsUseTheRestSearchWithAnEmptyQuery(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, string(readFixture(t, "ah-2026-12/rest-search-v2.json")))

	page, err := h.Client.Categories().Products(background(), 2390, albertheijn.SearchOptions{Size: 5})

	mustNoError(t, err)
	equal(t, len(page.Products) > 0, true)

	query := h.Transport.Requests()[1].Query()
	equal(t, query.Get("taxonomyId"), "2390")
	equal(t, query.Get("query"), "")
	equal(t, query.Get("size"), "5")

	_, err = h.Client.Categories().Products(background(), 0, albertheijn.SearchOptions{})
	expectReason(t, err, albertheijn.ReasonInvalidArgument)

	_, err = h.Client.Categories().Products(background(), 5, albertheijn.SearchOptions{Size: 101})
	expectReason(t, err, albertheijn.ReasonInvalidArgument)
}

func TestCategoryValidation(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	categories := h.Client.Categories()

	_, err := categories.Tree(background(), 0)
	expectReason(t, err, albertheijn.ReasonInvalidArgument)

	for _, slug := range []string{"", "Kaas", "a b", "-kaas", strings.Repeat("a", 101), "kaas\n"} {
		_, err = categories.ByName(background(), slug)
		expectReason(t, err, albertheijn.ReasonInvalidArgument)
	}

	for _, ids := range [][]int{nil, make([]int, 51), {0}} {
		_, err = categories.Path(background(), ids)
		expectReason(t, err, albertheijn.ReasonInvalidArgument)
	}

	equal(t, len(h.Transport.Requests()), 0)
}

func TestBonusPromotions(t *testing.T) {
	t.Parallel()

	h := graphqlHarness(t, "bonusPromotions.json")
	promotions, err := h.Client.Bonus().Promotions(background(), albertheijn.BonusPromotionOptions{})
	mustNoError(t, err)
	equal(t, len(promotions), 15)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"i":{}}`)
	contains(t, requestQuery(t, graphqlRequest(h)), "query BonusPromos($i: PromotionSearchInput) {")

	h = graphqlHarness(t, "bonusPromotions-spotlight.json")
	_, err = h.Client.Bonus().Promotions(background(), albertheijn.BonusPromotionOptions{
		PeriodStart: "2026-12-07", PeriodEnd: "2026-12-13", Spotlight: true, PromotionType: "NATIONAL",
	})
	mustNoError(t, err)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"i":{"periodStart":"2026-12-07","periodEnd":"2026-12-13","spotlight":true,"promotionType":"NATIONAL"}}`)

	h = graphqlHarness(t, "bonusPromotions-group-821736.json")
	group, err := h.Client.Bonus().Promotions(background(), albertheijn.BonusPromotionOptions{GroupID: "821736"})
	mustNoError(t, err)
	equal(t, len(group), 1)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"i":{"id":"821736"}}`)
	contains(t, requestQuery(t, graphqlRequest(h)), "query BonusGroup($i: PromotionSearchInput) {")

	h = graphqlHarness(t, "bonusCategories.json")
	categories, err := h.Client.Bonus().Categories(background())
	mustNoError(t, err)
	equal(t, len(categories) > 0, true)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"i":{}}`)
}

func TestBonusPromotionValidation(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	for name, options := range map[string]albertheijn.BonusPromotionOptions{
		"bad date":      {PeriodStart: "2026-13-01", PeriodEnd: "2026-13-02"},
		"bad end":       {PeriodEnd: "2026-02-30"},
		"unpadded":      {PeriodStart: "2026-1-1", PeriodEnd: "2026-1-2"},
		"reversed":      {PeriodStart: "2026-12-13", PeriodEnd: "2026-12-07"},
		"lowercase":     {PromotionType: "national"},
		"long type":     {PromotionType: strings.Repeat("A", 51)},
		"segment":       {SegmentType: "ah"},
		"group":         {GroupID: "a b"},
		"long group id": {GroupID: strings.Repeat("1", 101)},
		"group+spot":    {GroupID: "821736", Spotlight: true},
	} {
		_, err := h.Client.Bonus().Promotions(background(), options)
		if err == nil {
			t.Errorf("%s: expected failure", name)

			continue
		}

		expectReason(t, err, albertheijn.ReasonInvalidArgument)
	}

	equal(t, len(h.Transport.Requests()), 0)
}

func TestStores(t *testing.T) {
	t.Parallel()

	h := graphqlHarness(t, "storesSearch-postalcode.json")
	result, err := h.Client.Stores().Search(background(), albertheijn.StoreQuery{PostalCode: "1012 js", Limit: 3})
	mustNoError(t, err)

	stores, _ := result.GetArray("result")
	equal(t, len(stores), 3)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"f":{"postalCode":"1012JS"},"l":3,"s":0}`)

	h = graphqlHarness(t, "storesSearch-location.json")
	_, err = h.Client.Stores().Search(background(), albertheijn.StoreQuery{Location: &albertheijn.Location{Latitude: 52.0919, Longitude: 5.1229}, Start: 2})
	mustNoError(t, err)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"f":{"location":{"latitude":52.0919,"longitude":5.1229}},"l":10,"s":2}`)

	h = graphqlHarness(t, "storesInformation-5606.json")
	store, err := h.Client.Stores().Get(background(), 5606)
	mustNoError(t, err)

	name, _ := store.GetString("name")
	equal(t, name, "Amsterdam Damrak")
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"id":5606}`)

	h = graphqlHarness(t, "storesGeoLocationSuggestions.json")
	places, err := h.Client.Stores().SuggestLocations(background(), "Utrecht")
	mustNoError(t, err)
	equal(t, len(places) > 0, true)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"search":"Utrecht"}`)
}

func TestUnknownStoreIsNotFound(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, `{"data":{"storesInformation":null}}`)

	_, err := h.Client.Stores().Get(background(), 1)

	apiErr := expectReason(t, err, albertheijn.ReasonNotFound)
	equal(t, apiErr.Message, "AH did not return the requested store.")
}

func TestStoreValidation(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	stores := h.Client.Stores()
	here := &albertheijn.Location{Latitude: 52, Longitude: 5}

	for name, query := range map[string]albertheijn.StoreQuery{
		"nothing":        {},
		"both":           {PostalCode: "1012JS", Location: here},
		"postal code":    {PostalCode: "0123AB"},
		"short code":     {PostalCode: "101JS"},
		"code newline":   {PostalCode: "1012JS\n"},
		"latitude":       {Location: &albertheijn.Location{Latitude: 91}},
		"longitude":      {Location: &albertheijn.Location{Longitude: -181}},
		"nan":            {Location: &albertheijn.Location{Latitude: math.NaN()}},
		"limit":          {PostalCode: "1012JS", Limit: 51},
		"negative limit": {PostalCode: "1012JS", Limit: -1},
		"start":          {PostalCode: "1012JS", Start: 1 << 31},
		"negative start": {PostalCode: "1012JS", Start: -1},
	} {
		_, err := stores.Search(background(), query)
		if err == nil {
			t.Errorf("%s: expected failure", name)

			continue
		}

		expectReason(t, err, albertheijn.ReasonInvalidArgument)
	}

	_, err := stores.Get(background(), 0)
	expectReason(t, err, albertheijn.ReasonInvalidArgument)

	for _, text := range []string{"", " ", strings.Repeat("a", 101)} {
		_, err = stores.SuggestLocations(background(), text)
		expectReason(t, err, albertheijn.ReasonInvalidArgument)
	}

	equal(t, len(h.Transport.Requests()), 0)
}

func TestDelivery(t *testing.T) {
	t.Parallel()

	h := graphqlHarness(t, "addressSearch.json")
	address, err := h.Client.Delivery().Address(background(), "1506 ma", 11, "")
	mustNoError(t, err)

	available, _ := address.GetBool("isDeliveryAvailable")
	equal(t, available, true)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"a":{"postalCode":"1506MA","houseNumber":11,"countryCode":"NLD"}}`)

	completed, err := albertheijn.DeliveryAddressFrom(address)
	mustNoError(t, err)
	equal(t, completed.HouseNumber, 11)
	equal(t, completed.PostalCode, "1506MA")

	h = graphqlHarness(t, "orderDeliverySlots.json")
	days, err := h.Client.Delivery().Slots(background(), completed)
	mustNoError(t, err)
	equal(t, len(days), 3)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))),
		`{"a":{"postalCode":"1506MA","houseNumber":11,"city":"`+completed.City+`","street":"`+completed.Street+`","countryCode":"NLD"}}`)

	h = newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, `{"data":{"addressSearch":{}}}`)
	_, err = h.Client.Delivery().Address(background(), "1506MA", 11, "bis")
	mustNoError(t, err)
	equal(t, compact(t, requestVariables(t, h.Transport.Requests()[1])), `{"a":{"postalCode":"1506MA","houseNumber":11,"houseNumberExtra":"bis","countryCode":"NLD"}}`)
}

func TestDeliveryValidationAndShapes(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	delivery := h.Client.Delivery()

	for name, address := range map[string]albertheijn.DeliveryAddress{
		"code":       {PostalCode: "x", HouseNumber: 1},
		"number":     {PostalCode: "1506MA", HouseNumber: 0},
		"big number": {PostalCode: "1506MA", HouseNumber: 100000},
		"long extra": {PostalCode: "1506MA", HouseNumber: 1, HouseNumberExtra: "12345678901", Street: "a", City: "b"},
		"no street":  {PostalCode: "1506MA", HouseNumber: 1, City: "b"},
		"no city":    {PostalCode: "1506MA", HouseNumber: 1, Street: "a"},
		"street":     {PostalCode: "1506MA", HouseNumber: 1, Street: strings.Repeat("a", 101), City: "b"},
		"country":    {PostalCode: "1506MA", HouseNumber: 1, Street: "a", City: "b", CountryCode: "nl"},
	} {
		_, err := delivery.Slots(background(), address)
		if err == nil {
			t.Errorf("%s: expected failure", name)

			continue
		}

		expectReason(t, err, albertheijn.ReasonInvalidArgument)
	}

	_, err := delivery.Address(background(), "bad", 1, "")
	expectReason(t, err, albertheijn.ReasonInvalidArgument)
	equal(t, len(h.Transport.Requests()), 0)

	for _, document := range []string{
		`{}`, `{"isValid":false,"address":{}}`, `{"isValid":true}`, `{"isValid":true,"address":5}`, `{"isValid":"yes","address":{}}`,
		`{"isValid":true,"address":{"postalCode":1}}`, `{"isValid":true,"address":{"postalCode":"1506MA","street":"a","city":"b","houseNumber":"x"}}`,
		`{"isValid":true,"address":{"postalCode":"1506MA","street":"a","city":"b","houseNumber":1,"houseNumberExtra":5}}`,
		`{"isValid":true,"address":{"postalCode":"1506MA","street":5,"city":"b","houseNumber":1}}`,
		`{"isValid":true,"address":{"postalCode":"1506MA","street":"a","city":5,"houseNumber":1}}`,
		`{"isValid":true,"address":{"postalCode":"nope","street":"a","city":"b","houseNumber":1}}`,
	} {
		_, err = albertheijn.DeliveryAddressFrom(mustParse(t, document))
		expectReason(t, err, albertheijn.ReasonInvalidArgument)
	}
}

func TestSearchSuggestAndProducts(t *testing.T) {
	t.Parallel()

	h := graphqlHarness(t, "search-suggestions.json")
	sections, err := h.Client.Search().Suggest(background(), "melk")
	mustNoError(t, err)
	equal(t, len(sections) > 0, true)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"query":"melk"}`)

	h = graphqlHarness(t, "searchProducts-bonus.json")
	result, err := h.Client.Search().Products(background(), albertheijn.SearchProductsOptions{
		Query: "kaas", Size: 3, Page: 1, Sort: albertheijn.SearchSortPriceLow, BonusOnly: true,
		Brands: []string{"old-amsterdam"}, NutriScores: []string{"A", "b"}, Diets: []string{"vegetarisch"},
	})
	mustNoError(t, err)

	found, _ := result.GetInt("totalFound")
	equal(t, found > 0, true)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))),
		`{"input":{"query":"kaas","sortType":"PRICE_LOW_HIGH","searchInput":{"page":{"number":1,"size":3},"facets":[`+
			`{"label":"product.brand.name","values":{"values":["old-amsterdam"]}},`+
			`{"label":"bonus","values":{"values":[true]}},`+
			`{"label":"product.properties.nutri-score","values":{"values":["a","b"]}},`+
			`{"label":"product.properties.dieet","values":{"values":["vegetarisch"]}}]}}}`)

	h = graphqlHarness(t, "searchProducts-brand.json")
	_, err = h.Client.Search().Products(background(), albertheijn.SearchProductsOptions{Query: "kaas"})
	mustNoError(t, err)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"input":{"query":"kaas","sortType":"RELEVANCE","searchInput":{"page":{"number":0,"size":20}}}}`)
}

func TestSearchValidation(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	for name, options := range map[string]albertheijn.SearchProductsOptions{
		"blank":         {Query: " "},
		"long":          {Query: strings.Repeat("a", 201)},
		"page":          {Query: "a", Page: -1},
		"size":          {Query: "a", Size: 41},
		"negative size": {Query: "a", Size: -1},
		"sort":          {Query: "a", Sort: "NEWEST"},
		"score":         {Query: "a", NutriScores: []string{"F"}},
		"score long":    {Query: "a", NutriScores: []string{"AB"}},
		"upper brand":   {Query: "a", Brands: []string{"Old"}},
		"blank brand":   {Query: "a", Brands: []string{""}},
		"diet newline":  {Query: "a", Diets: []string{"a\nb"}},
	} {
		_, err := h.Client.Search().Products(background(), options)
		if err == nil {
			t.Errorf("%s: expected failure", name)

			continue
		}

		expectReason(t, err, albertheijn.ReasonInvalidArgument)
	}

	_, err := h.Client.Search().Suggest(background(), " ")
	expectReason(t, err, albertheijn.ReasonInvalidArgument)

	equal(t, len(h.Transport.Requests()), 0)
}

func TestGraphQLReadsAreAnonymousSafeAndRetried(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(503, `{}`).PushJSON(200, `{"data":{"productTopLevelTaxonomies":[]}}`)

	_, err := h.Client.Categories().TopLevel(background())
	mustNoError(t, err)
	equal(t, len(h.Transport.Requests()), 3)
	equal(t, h.Transport.Requests()[1].Header("Authorization"), "Bearer anon")
	equal(t, len(h.Clock.Sleeps()), 1)
}

func TestRedactedResolverErrorsOutsideLookupsAreGraphQLErrors(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, `{"data":null,"errors":[{"message":"Subgraph errors redacted","path":["storesSearch"]}]}`)

	_, err := h.Client.Stores().Search(background(), albertheijn.StoreQuery{PostalCode: "1012JS"})

	expectReason(t, err, albertheijn.ReasonGraphQL)
}
