package albertheijn_test

import (
	"strconv"
	"strings"
	"testing"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
	"github.com/NiekNijland/albert-heijn-go/albertheijntest"
)

func TestSearchReturnsProductCardsAndUpstreamPagination(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, string(readFixture(t, "search.json")))

	page, err := h.Client.Products().Search(background(), albertheijn.SearchOptions{Query: "melk", Size: 2})

	mustNoError(t, err)
	equal(t, page.Number, 0)
	equal(t, page.TotalPages, 455)
	equal(t, page.Products[0].ID, 582865)
	equal(t, *page.Products[0].PriceCents, 510)
	equal(t, *page.Products[0].PreviousPriceCents, 537)
	equal(t, page.HasNextPage(), true)
	equal(t, strings.HasPrefix(*page.Products[0].ImageURL, "https://static.ah.nl/"), true)
	equal(t, page.Products[0].IsSponsored, true)
	equal(t, page.Products[0].URL(), "https://www.ah.nl/producten/product/wi582865")
	equal(t, page.Products[0].Description, "Melk van Arla biologisch. Goed voor de natuur en goed voor jou. Gewoon puur natuur, daar hoeven we niets aan toe te voegen.Arla Biologisch halfvolle melk 1L 3x")
	equal(t, len(page.Categories) > 0, true)

	request := h.Transport.Requests()[1]
	equal(t, request.Query().Get("query"), "melk")
	equal(t, request.Header("Authorization"), "Bearer anon")
}

func TestProductDetailsUseGraphQLAndMapTheRealResponse(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, string(readFixture(t, "ah-2026-12/product-129400.json")))

	product, err := h.Client.Products().Get(background(), 129400)

	mustNoError(t, err)
	equal(t, product.ID, 129400)
	equal(t, product.Title, "AH Avocado eetrijp")
	equal(t, *product.PriceCents, 319)
	equal(t, *product.PreviousPriceCents, 319)
	equal(t, product.Unit, "2 stuks")
	equal(t, *product.Brand, "AH")
	equal(t, *product.Category, "Groente, aardappelen")
	equal(t, *product.NutriScore, "A")
	equal(t, product.IsOrderable, true)
	equal(t, product.AvailableOnline, true)
	equal(t, product.IsBonus, false)
	equal(t, product.BonusDescription == nil, true)
	equal(t, product.IsSponsored, false)
	equal(t, *product.ImageURL, "https://static.ah.nl/dam/product/AHI_43545239393339323834?revLabel=1&rendition=800x800_WEBP&fileType=binary")
	equal(t, strings.HasPrefix(product.Description, "Avocado is een zachte"), true)

	gtin, _ := product.TradeItem.GetString("gtin")
	equal(t, gtin, "08710400388142")
	equal(t, len(h.Transport.Requests()), 2)

	request := h.Transport.Requests()[1]
	equal(t, request.Path(), "/graphql")
	contains(t, requestQuery(t, request), "query ProductDetail($productId: Int!) {\n  product(id: $productId) {")
	equal(t, compact(t, requestVariables(t, request)), `{"productId":129400}`)
}

func TestProductDetailMapsAllRealSamples(t *testing.T) {
	t.Parallel()

	for name, expected := range map[string]struct {
		title    string
		bonus    bool
		age      bool
		hasTrade bool
	}{
		"1525":   {"AH Halfvolle melk", false, false, true},
		"582865": {"", true, false, false},
		"584740": {"", true, true, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t)
			h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, string(readFixture(t, "ah-2026-12/product-"+name+".json")))

			id, _ := strconv.Atoi(name)
			product, err := h.Client.Products().Get(background(), id)

			mustNoError(t, err)
			equal(t, product.ID, id)
			equal(t, product.IsBonus, expected.bonus)
			equal(t, product.AgeRestricted, expected.age)
			equal(t, product.TradeItem != nil, expected.hasTrade)
			equal(t, expected.title == "" || product.Title == expected.title, true)
		})
	}
}

func TestProductDetailMapsDiscountsAndMissingParts(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody)
	h.Transport.PushJSON(200, `{"data":{"product":{"id":7,"title":"Sale","category":"Main/Leaf","icons":["VEGETARIAN","NUTRISCORE_C"],"isSponsored":true,"priceV2":{"now":{"amount":1.5},"was":{"amount":2},"discount":{"description":"2 voor 3"}},"availability":{"isOrderable":false,"online":{"status":"UNAVAILABLE"}},"ageCheck":true,"imagePack":[{"large":[{"url":"https://evil.example/x"}]}]}}}`)

	product, err := h.Client.Products().Get(background(), 7)

	mustNoError(t, err)
	equal(t, *product.PriceCents, 150)
	equal(t, *product.PreviousPriceCents, 200)
	equal(t, product.IsBonus, true)
	equal(t, *product.BonusDescription, "2 voor 3")
	equal(t, product.AvailableOnline, false)
	equal(t, product.AgeRestricted, true)
	equal(t, product.ImageURL == nil, true)
	equal(t, product.TradeItem == nil, true)
	equal(t, product.Unit, "")
	equal(t, *product.Category, "Main")
	equal(t, *product.NutriScore, "C")
	equal(t, product.IsSponsored, true)
}

func TestUnknownProductIsNotFound(t *testing.T) {
	t.Parallel()

	for name, response := range map[string]string{
		"null root":      `{"data":{"product":null}}`,
		"null data":      `{"data":null}`,
		"redacted error": string(readFixture(t, "ah-2026-12/product-missing-error.json")),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t)
			h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, response)

			_, err := h.Client.Products().Get(background(), 1)

			apiErr := expectReason(t, err, albertheijn.ReasonNotFound)
			equal(t, apiErr.Message, "AH did not return the requested product.")
		})
	}
}

func TestOtherGraphQLErrorsAreNotMistakenForAMissingProduct(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, `{"data":null,"errors":[{"message":"x","path":["other"]}]}`)

	_, err := h.Client.Products().Get(background(), 1)
	expectReason(t, err, albertheijn.ReasonGraphQL)

	h = newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, `{"data":{}}`)

	_, err = h.Client.Products().Get(background(), 1)
	expectReason(t, err, albertheijn.ReasonInvalidResponse)

	h = newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(400, `{"errors":[{"message":"validation"}]}`)

	_, err = h.Client.Products().Get(background(), 1)
	expectReason(t, err, albertheijn.ReasonGraphQL)
}

func TestMalformedProductDetailsAreInvalidResponses(t *testing.T) {
	t.Parallel()

	for name, product := range map[string]string{
		"id string":      `{"id":"x","title":"T"}`,
		"no title":       `{"id":1}`,
		"not an object":  `"x"`,
		"price shape":    `{"id":1,"title":"T","priceV2":{"now":3}}`,
		"negative price": `{"id":1,"title":"T","priceV2":{"now":{"amount":-1}}}`,
		"image shape":    `{"id":1,"title":"T","imagePack":7}`,
		"trade item":     `{"id":1,"title":"T","tradeItem":[1]}`,
		"availability":   `{"id":1,"title":"T","availability":{"isOrderable":"yes"}}`,
		"status type":    `{"id":1,"title":"T","availability":{"online":{"status":1}}}`,
		"discount type":  `{"id":1,"title":"T","priceV2":{"discount":{"description":5}}}`,
		"brand type":     `{"id":1,"title":"T","brand":5}`,
		"icons type":     `{"id":1,"title":"T","icons":"x"}`,
		"icon type":      `{"id":1,"title":"T","icons":[1]}`,
		"taxonomy type":  `{"id":1,"title":"T","taxonomyPath":[{"name":5}]}`,
		"sponsored type": `{"id":1,"title":"T","isSponsored":"yes"}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t)
			h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, `{"data":{"product":`+product+`}}`)

			_, err := h.Client.Products().Get(background(), 1)

			expectReason(t, err, albertheijn.ReasonInvalidResponse)
		})
	}
}

func TestTradeItemReturnsTheRawObjectOrNilForBundles(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, string(readFixture(t, "ah-2026-12/product-1525.json")))
	h.Transport.PushJSON(200, string(readFixture(t, "ah-2026-12/product-582865.json")))

	item, err := h.Client.Products().TradeItem(background(), 1525)
	mustNoError(t, err)

	keys := strings.Join(item.Keys(), ",")
	equal(t, keys, "gtin,gln,contents,ingredients,nutritions,storage,origin,usage,contact,marketing")

	bundle, err := h.Client.Products().TradeItem(background(), 582865)
	mustNoError(t, err)
	equal(t, bundle == nil, true)

	_, err = h.Client.Products().TradeItem(background(), 0)
	expectReason(t, err, albertheijn.ReasonInvalidArgument)
}

func TestManyIsOneRequestInInputOrderWithUnknownIdsSkipped(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, string(readFixture(t, "ah-2026-12/rest-products-by-ids.json")))

	products, err := h.Client.Products().Many(background(), []int{582865, 1525, 582865, 129400, 9999999})

	mustNoError(t, err)
	equal(t, len(products) > 0, true)
	equal(t, products[0].ID, 582865)
	equal(t, len(h.Transport.Requests()), 2)

	request := h.Transport.Requests()[1]
	equal(t, request.Path(), "/mobile-services/product/search/v2/products")
	equal(t, request.URL, "https://api.ah.nl/mobile-services/product/search/v2/products?ids=582865&ids=1525&ids=129400&ids=9999999&sortOn=INPUT_PRODUCT_IDS")

	empty, err := h.Client.Products().Many(background(), nil)
	mustNoError(t, err)
	equal(t, len(empty), 0)
	equal(t, len(h.Transport.Requests()), 2)
}

func TestManyValidatesBeforeAnyRequestAndRejectsBadResponses(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	_, err := h.Client.Products().Many(background(), make([]int, 21))
	expectReason(t, err, albertheijn.ReasonInvalidArgument)

	_, err = h.Client.Products().Many(background(), []int{1, 0})
	expectReason(t, err, albertheijn.ReasonInvalidArgument)

	_, err = h.Client.Products().Get(background(), 0)
	expectReason(t, err, albertheijn.ReasonInvalidArgument)
	equal(t, len(h.Transport.Requests()), 0)

	h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, `{"a":1}`)

	_, err = h.Client.Products().Many(background(), []int{1, 2})
	expectReason(t, err, albertheijn.ReasonInvalidResponse)

	h.Transport.PushJSON(200, `[1]`)

	_, err = h.Client.Products().Many(background(), []int{1})
	expectReason(t, err, albertheijn.ReasonInvalidResponse)

	h.Transport.PushJSON(200, `[]`)

	none, err := h.Client.Products().Many(background(), []int{1})
	mustNoError(t, err)
	equal(t, len(none), 0)
}

func TestPaginationDeduplicatesSponsoredProductsAndFiltersBonusWithinTheScan(t *testing.T) {
	t.Parallel()

	first := albertheijntest.ProductCardJSON(1, "Melk", 1.99, true)
	second := albertheijntest.ProductCardJSON(2, "Brood", 1.49, false)
	third := albertheijntest.ProductCardJSON(3, "Eieren", 2.59, true)

	h := newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody)
	h.Transport.PushJSON(200, albertheijntest.SearchJSON(0, 2, 4, 2, first, second))
	h.Transport.PushJSON(200, albertheijntest.SearchJSON(1, 2, 4, 2, first, third))

	var ids []int

	for product, err := range h.Client.Products().Iterate(background(), albertheijn.SearchOptions{Size: 2}, albertheijn.IterateOptions{MaxPages: 5, BonusOnly: true}) {
		mustNoError(t, err)

		ids = append(ids, product.ID)
	}

	equal(t, len(ids), 2)
	equal(t, ids[0], 1)
	equal(t, ids[1], 3)
	equal(t, len(h.Transport.Requests()), 3)
	equal(t, h.Transport.Requests()[2].Query().Get("page"), "1")
}

func TestIterationStopsAtMaxPagesEmptyPagesAndEarlyBreaks(t *testing.T) {
	t.Parallel()

	card := func(id int) string { return albertheijntest.ProductCardJSON(id, "P", 1, false) }

	t.Run("max pages", func(t *testing.T) {
		t.Parallel()

		h := newHarness(t)
		h.Transport.PushJSON(200, anonymousTokenBody)
		h.Transport.PushJSON(200, albertheijntest.SearchJSON(0, 1, 9, 9, card(1)))
		h.Transport.PushJSON(200, albertheijntest.SearchJSON(1, 1, 9, 9, card(2)))

		count := 0

		for _, err := range h.Client.Products().Iterate(background(), albertheijn.SearchOptions{Size: 1}, albertheijn.IterateOptions{MaxPages: 2}) {
			mustNoError(t, err)

			count++
		}

		equal(t, count, 2)
		equal(t, len(h.Transport.Requests()), 3)
	})

	t.Run("empty page", func(t *testing.T) {
		t.Parallel()

		h := newHarness(t)
		h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, albertheijntest.SearchJSON(0, 1, 9, 9))

		for _, err := range h.Client.Products().Iterate(background(), albertheijn.SearchOptions{Size: 1}, albertheijn.IterateOptions{}) {
			t.Fatalf("no products expected, got %v", err)
		}

		equal(t, len(h.Transport.Requests()), 2)
	})

	t.Run("early break is lazy", func(t *testing.T) {
		t.Parallel()

		h := newHarness(t)
		h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, albertheijntest.SearchJSON(0, 2, 9, 9, card(1), card(2)))

		for product, err := range h.Client.Products().Iterate(background(), albertheijn.SearchOptions{Size: 2}, albertheijn.IterateOptions{}) {
			mustNoError(t, err)
			equal(t, product.ID, 1)

			break
		}

		equal(t, len(h.Transport.Requests()), 2)
	})

	t.Run("errors are yielded", func(t *testing.T) {
		t.Parallel()

		h := newHarness(t)
		h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, `{}`)

		var got error

		for _, err := range h.Client.Products().Iterate(background(), albertheijn.SearchOptions{}, albertheijn.IterateOptions{}) {
			got = err
		}

		expectReason(t, got, albertheijn.ReasonInvalidResponse)
	})

	t.Run("invalid arguments", func(t *testing.T) {
		t.Parallel()

		h := newHarness(t)

		for _, options := range []albertheijn.IterateOptions{{MaxPages: -1}, {MaxPages: 101}} {
			for _, err := range h.Client.Products().Iterate(background(), albertheijn.SearchOptions{}, options) {
				expectReason(t, err, albertheijn.ReasonInvalidArgument)
			}
		}

		for _, err := range h.Client.Products().Iterate(background(), albertheijn.SearchOptions{Size: 500}, albertheijn.IterateOptions{}) {
			expectReason(t, err, albertheijn.ReasonInvalidArgument)
		}

		equal(t, len(h.Transport.Requests()), 0)
	})
}

func TestZeroAndMissingPricesRemainDistinctAndExternalImagesAreRemoved(t *testing.T) {
	t.Parallel()

	page, err := albertheijn.ParseProductPage(mustParse(t, `{"page":{"number":0,"size":1,"totalElements":2,"totalPages":1},"products":[
		{"webshopId":1,"title":"Sample","currentPrice":0,"priceBeforeBonus":2.99},
		{"webshopId":2,"title":"Unknown","images":[{"url":"https://untrusted.example/tracker"}]},
		{"webshopId":3,"title":"Http","images":[{"url":"http://static.ah.nl/x"}]},
		{"webshopId":4,"title":"Upper","images":[{"url":"HTTPS://static.ah.nl/x"}]},
		{"webshopId":5,"title":"Mix","priceBeforeBonus":1.005,"images":[{"url":"https://static.ah.nl/ok"}],"descriptionHighlights":"<p>A &amp; B &lt;3</p>  <!-- c --> x &nbsp;"}
	]}`))

	mustNoError(t, err)
	equal(t, *page.Products[0].PriceCents, 0)
	equal(t, *page.Products[0].PreviousPriceCents, 299)
	equal(t, page.Products[1].PriceCents == nil, true)
	equal(t, page.Products[1].ImageURL == nil, true)
	equal(t, page.Products[2].ImageURL == nil, true)
	equal(t, page.Products[3].ImageURL == nil, true)
	equal(t, *page.Products[4].PriceCents, 100)
	equal(t, *page.Products[4].ImageURL, "https://static.ah.nl/ok")
	equal(t, page.Products[4].Description, "A & B <3   x")
}

func TestInvalidProductShapesFailInsteadOfCoercingValues(t *testing.T) {
	t.Parallel()

	const head = `{"page":{"number":0,"size":1,"totalElements":1,"totalPages":1},"products":[`

	for name, document := range map[string]string{
		"string id":        head + `{"webshopId":"not-an-id","title":"Broken"}]}`,
		"float id":         head + `{"webshopId":1.0,"title":"Broken"}]}`,
		"zero id":          head + `{"webshopId":0,"title":"Broken"}]}`,
		"no title":         head + `{"webshopId":1}]}`,
		"negative price":   head + `{"webshopId":1,"title":"T","currentPrice":-1}]}`,
		"string price":     head + `{"webshopId":1,"title":"T","currentPrice":"3"}]}`,
		"bool flag":        head + `{"webshopId":1,"title":"T","isBonus":"yes"}]}`,
		"brand type":       head + `{"webshopId":1,"title":"T","brand":3}]}`,
		"image list":       head + `{"webshopId":1,"title":"T","images":"x"}]}`,
		"image url type":   head + `{"webshopId":1,"title":"T","images":[{"url":5}]}]}`,
		"description type": head + `{"webshopId":1,"title":"T","descriptionHighlights":5}]}`,
		"unit type":        head + `{"webshopId":1,"title":"T","salesUnitSize":5}]}`,
		"no page":          `{"products":[]}`,
		"page number":      `{"page":{"number":-1,"size":1,"totalElements":1,"totalPages":1},"products":[]}`,
		"page size zero":   `{"page":{"number":0,"size":0,"totalElements":1,"totalPages":1},"products":[]}`,
		"products":         `{"page":{"number":0,"size":1,"totalElements":1,"totalPages":1}}`,
		"filters":          `{"page":{"number":0,"size":1,"totalElements":1,"totalPages":1},"products":[],"filters":3}`,
		"taxonomy":         `{"page":{"number":0,"size":1,"totalElements":1,"totalPages":1},"products":[],"taxonomyNodes":[1]}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := albertheijn.ParseProductPage(mustParse(t, document))

			expectReason(t, err, albertheijn.ReasonInvalidResponse)
		})
	}
}

func TestSearchOptionsValidation(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("é", 201)

	for name, options := range map[string]albertheijn.SearchOptions{
		"long query": {Query: long},
		"page":       {Page: -1},
		"size":       {Size: 101},
		"negative":   {Size: -1},
		"taxonomy":   {TaxonomyID: -1},
		"sort":       {Sort: "RANDOM"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			expectReason(t, options.Validate(), albertheijn.ReasonInvalidArgument)

			h := newHarness(t)

			_, err := h.Client.Products().Search(background(), options)
			expectReason(t, err, albertheijn.ReasonInvalidArgument)
			equal(t, len(h.Transport.Requests()), 0)
		})
	}

	mustNoError(t, albertheijn.SearchOptions{Query: strings.Repeat("é", 200), Size: 100, Sort: albertheijn.SortNutriScore}.Validate())
	mustNoError(t, albertheijn.SearchOptions{Sort: albertheijn.SortPriceHigh}.Validate())
	mustNoError(t, albertheijn.SearchOptions{Sort: albertheijn.SortPriceLow}.Validate())
	mustNoError(t, albertheijn.SearchOptions{Sort: albertheijn.SortTaxonomy}.Validate())
}

func TestProductAndPageJSONFieldOrder(t *testing.T) {
	t.Parallel()

	encoded, err := albertheijn.CanonicalJSON(albertheijntest.ProductPage())
	mustNoError(t, err)

	text := string(encoded)
	last := -1

	for _, key := range []string{`"products"`, `"id"`, `"title"`, `"priceCents"`, `"previousPriceCents"`, `"unit"`, `"imageUrl"`, `"brand"`, `"category"`, `"nutriScore"`, `"isBonus"`, `"bonusDescription"`, `"availableOnline"`, `"isOrderable"`, `"isSponsored"`, `"ageRestricted"`, `"description"`, `"tradeItem"`, `"url"`, `"currency"`, `"number"`, `"size"`, `"totalElements"`, `"totalPages"`, `"filters"`, `"categories"`, `"hasNextPage"`} {
		index := strings.Index(text, key)
		if index <= last {
			t.Fatalf("key %s out of order in %s", key, text)
		}

		last = index
	}

	contains(t, text, `"priceCents": 319`)
	contains(t, text, `"imageUrl": null`)
	contains(t, text, `"currency": "EUR"`)
	contains(t, text, `"hasNextPage": false`)

	empty, err := albertheijn.CanonicalJSON(albertheijn.ProductPage{})
	mustNoError(t, err)
	contains(t, string(empty), `"products": []`)
	contains(t, string(empty), `"categories": []`)
}

func TestGoldenProductDetail(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, string(readFixture(t, "ah-2026-12/product-129400.json")))

	product, err := h.Client.Products().Get(background(), 129400)
	mustNoError(t, err)

	assertGolden(t, "product-detail.json", product)
}
