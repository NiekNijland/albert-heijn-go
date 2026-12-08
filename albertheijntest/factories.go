package albertheijntest

import (
	"strconv"
	"strings"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
)

// TokenJSON builds an AH token endpoint response body. An empty refresh token omits the field.
func TokenJSON(accessToken, refreshToken string, expiresIn int) string {
	body := `{"access_token":` + quote(accessToken)
	if refreshToken != "" {
		body += `,"refresh_token":` + quote(refreshToken)
	}

	return body + `,"expires_in":` + strconv.Itoa(expiresIn) + `}`
}

// ProductCardJSON builds a search card with the given webshop id, title and price in euros.
func ProductCardJSON(id int, title string, price float64, bonus bool) string {
	return `{"webshopId":` + strconv.Itoa(id) + `,"title":` + quote(title) +
		`,"currentPrice":` + strconv.FormatFloat(price, 'f', -1, 64) +
		`,"salesUnitSize":"1 stuk","isBonus":` + strconv.FormatBool(bonus) +
		`,"availableOnline":true,"isOrderable":true}`
}

// SearchJSON builds a product search response body from card documents.
func SearchJSON(number, size, totalElements, totalPages int, cards ...string) string {
	return `{"page":{"size":` + strconv.Itoa(size) + `,"totalElements":` + strconv.Itoa(totalElements) +
		`,"totalPages":` + strconv.Itoa(totalPages) + `,"number":` + strconv.Itoa(number) +
		`},"products":[` + strings.Join(cards, ",") + `]}`
}

// GraphQLJSON wraps a JSON document as the data of a GraphQL response.
func GraphQLJSON(data string) string {
	return `{"data":` + data + `}`
}

// GraphQLErrorJSON builds a GraphQL response with one error code.
func GraphQLErrorJSON(code string) string {
	return `{"errors":[{"message":"private","extensions":{"code":` + quote(code) + `}}]}`
}

// BasketJSON builds a basket document. Pass orderID and state as JSON (for example "null" or
// "\"ORDER-1\"") and itemsInOrder as a JSON array or "null".
func BasketJSON(orderID, state, itemsInList, itemsInOrder string) string {
	return `{"summary":{"orderId":` + orderID + `,"state":` + state + `,"quantity":0},"itemsInList":` +
		itemsInList + `,"itemsInOrder":` + itemsInOrder + `}`
}

const (
	fictionalProductID  = 129400
	fictionalPriceCents = 319
	fictionalPageSize   = 30
)

// ProductDetailJSON builds the product node of a GraphQL product lookup with the given webshop id,
// title and price in euros. The product is not on Bonus, orderable and has no trade item.
func ProductDetailJSON(id int, title string, price float64) string {
	amount := strconv.FormatFloat(price, 'f', -1, 64)

	return `{"id":` + strconv.Itoa(id) + `,"title":` + quote(title) + `,"brand":"AH","salesUnitSize":"1 stuk",` +
		`"icons":[],"ageCheck":false,"priceV2":{"now":{"amount":` + amount + `},"was":{"amount":` + amount + `},` +
		`"unitInfo":null,"discount":null},"availability":{"isOrderable":true,"online":{"status":"AVAILABLE"}},` +
		`"imagePack":[],"taxonomyPath":[],"tradeItem":null}`
}

// ProductLookupJSON wraps a product node, or "null" for an unknown product, as a GraphQL response.
func ProductLookupJSON(product string) string {
	return GraphQLJSON(`{"product":` + product + `}`)
}

// LookupMissingJSON builds the response AH gives for an unknown id: data null and a redacted
// resolver error on the field. The library maps it to ReasonNotFound for lookups by id.
func LookupMissingJSON(field string) string {
	return `{"data":null,"errors":[{"message":"Subgraph errors redacted","path":[` + quote(field) + `]}]}`
}

// RecipeSummaryJSON builds a recipe summary as found in a recipe search result.
func RecipeSummaryJSON(id int, title, slug string) string {
	return `{"id":` + strconv.Itoa(id) + `,"title":` + quote(title) + `,"slug":` + quote(slug) + `}`
}

// RecipeSearchJSON builds a recipeSearchV2 response from summaries.
func RecipeSearchJSON(total int, summaries ...string) string {
	return GraphQLJSON(`{"recipeSearchV2":{"page":{"total":` + strconv.Itoa(total) +
		`,"hasNextPage":false},"correctedSearchTerm":null,"result":[` + strings.Join(summaries, ",") + `]}}`)
}

// StoreJSON builds a store as found in a store search result.
func StoreJSON(id int, name, postalCode string) string {
	return `{"id":` + strconv.Itoa(id) + `,"name":` + quote(name) + `,"storeType":"AH","address":{"postalCode":` +
		quote(postalCode) + `,"countryCode":"NLD"}}`
}

// StoreSearchJSON builds a storesSearch response from stores.
func StoreSearchJSON(stores ...string) string {
	return GraphQLJSON(`{"storesSearch":{"pageInfo":{"total":` + strconv.Itoa(len(stores)) +
		`,"hasNextPage":false},"result":[` + strings.Join(stores, ",") + `]}}`)
}

// Product returns a fictional product.
func Product() albertheijn.Product {
	price := fictionalPriceCents
	brand := "AH"

	return albertheijn.Product{
		ID:              fictionalProductID,
		Title:           "AH Avocado eetrijp",
		PriceCents:      &price,
		Unit:            "2 stuks",
		Brand:           &brand,
		AvailableOnline: true,
		IsOrderable:     true,
	}
}

// ProductPage returns a fictional single-page result with one product.
func ProductPage() albertheijn.ProductPage {
	return albertheijn.ProductPage{
		Products:      []albertheijn.Product{Product()},
		Number:        0,
		Size:          fictionalPageSize,
		TotalElements: 1,
		TotalPages:    1,
		Filters:       []*albertheijn.Object{},
		Categories:    []*albertheijn.Object{},
	}
}

func quote(text string) string {
	object := albertheijn.NewObject()
	object.Set("v", text)

	raw, _ := object.MarshalJSON()

	return strings.TrimSuffix(strings.TrimPrefix(string(raw), `{"v":`), "}")
}
