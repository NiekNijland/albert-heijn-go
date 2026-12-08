package albertheijn

import (
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Sort is the sort order of a product search.
type Sort string

// The sort orders AH supports.
const (
	SortRelevance  Sort = "RELEVANCE"
	SortPriceHigh  Sort = "PRICEHIGHLOW"
	SortPriceLow   Sort = "PRICELOWHIGH"
	SortTaxonomy   Sort = "TAXONOMY"
	SortNutriScore Sort = "NUTRISCORE"
)

// Search option bounds.
const (
	DefaultSearchSize = 30
	maxSearchSize     = 100
	maxQueryLength    = 200
)

// SearchOptions are the parameters of a product search. The zero value searches everything with
// the default size and sort.
type SearchOptions struct {
	// Query is the search text, up to 200 characters.
	Query string
	// Page is the zero-based page.
	Page int
	// Size is the page size, 1 to 100. Zero means 30.
	Size int
	// TaxonomyID restricts the search to a category. Zero means all categories.
	TaxonomyID int
	// Sort is the sort order. Empty means SortRelevance.
	Sort Sort
	// Brand restricts the search to a brand. Empty means all brands.
	Brand string
}

const searchMessage = "Use a query up to 200 characters, page >= 0, size 1–100, and a positive category ID."

func (o SearchOptions) normalized() SearchOptions {
	if o.Size == 0 {
		o.Size = DefaultSearchSize
	}

	if o.Sort == "" {
		o.Sort = SortRelevance
	}

	return o
}

// Validate checks the options and returns an Error with ReasonInvalidArgument when one is invalid.
func (o SearchOptions) Validate() error {
	o = o.normalized()

	if utf8.RuneCountInString(o.Query) > maxQueryLength || o.Page < 0 || o.Size < 1 || o.Size > maxSearchSize || o.TaxonomyID < 0 {
		return invalidArgument(searchMessage)
	}

	switch o.Sort {
	case SortRelevance, SortPriceHigh, SortPriceLow, SortTaxonomy, SortNutriScore:
		return nil
	default:
		return invalidArgument("Unsupported product sort order.")
	}
}

func (o SearchOptions) parameters() *Object {
	o = o.normalized()
	params := obj("query", o.Query, "page", o.Page, "size", o.Size, "sortOn", string(o.Sort))

	if o.TaxonomyID != 0 {
		params.Set("taxonomyId", o.TaxonomyID)
	}

	if o.Brand != "" {
		params.Set("brand", o.Brand)
	}

	return params
}

// Product is a product card. Prices are integer cents. The JSON form lists the fields in
// declaration order followed by url and currency.
type Product struct {
	ID                 int     `json:"id"`
	Title              string  `json:"title"`
	PriceCents         *int    `json:"priceCents"`
	PreviousPriceCents *int    `json:"previousPriceCents"`
	Unit               string  `json:"unit"`
	ImageURL           *string `json:"imageUrl"`
	Brand              *string `json:"brand"`
	Category           *string `json:"category"`
	NutriScore         *string `json:"nutriScore"`
	IsBonus            bool    `json:"isBonus"`
	BonusDescription   *string `json:"bonusDescription"`
	AvailableOnline    bool    `json:"availableOnline"`
	IsOrderable        bool    `json:"isOrderable"`
	IsSponsored        bool    `json:"isSponsored"`
	AgeRestricted      bool    `json:"ageRestricted"`
	Description        string  `json:"description"`
	// TradeItem is the raw trade item data (gtin, ingredients, allergens, nutrition) with AH's key
	// order, present on product details only.
	TradeItem *Object `json:"tradeItem"`
}

// URL returns the product page on www.ah.nl.
func (p Product) URL() string {
	return "https://www.ah.nl/producten/product/wi" + strconv.Itoa(p.ID)
}

// MarshalJSON encodes the product with url and currency after tradeItem.
func (p Product) MarshalJSON() ([]byte, error) {
	type plain Product

	return marshalPlain(struct {
		plain

		URL      string `json:"url"`
		Currency string `json:"currency"`
	}{plain(p), p.URL(), "EUR"})
}

// ProductPage is one page of search results. Pages are zero-based.
type ProductPage struct {
	Products      []Product
	Number        int
	Size          int
	TotalElements int
	TotalPages    int
	// Filters are the raw filter definitions with AH's key order.
	Filters []*Object
	// Categories are the raw taxonomy nodes with AH's key order.
	Categories []*Object
}

// HasNextPage reports whether a page after this one exists.
func (p ProductPage) HasNextPage() bool {
	return p.Number+1 < p.TotalPages
}

// MarshalJSON encodes the page with hasNextPage after categories.
func (p ProductPage) MarshalJSON() ([]byte, error) {
	if p.Products == nil {
		p.Products = []Product{}
	}

	if p.Filters == nil {
		p.Filters = []*Object{}
	}

	if p.Categories == nil {
		p.Categories = []*Object{}
	}

	return marshalPlain(struct {
		Products      []Product `json:"products"`
		Number        int       `json:"number"`
		Size          int       `json:"size"`
		TotalElements int       `json:"totalElements"`
		TotalPages    int       `json:"totalPages"`
		Filters       []*Object `json:"filters"`
		Categories    []*Object `json:"categories"`
		HasNextPage   bool      `json:"hasNextPage"`
	}{p.Products, p.Number, p.Size, p.TotalElements, p.TotalPages, p.Filters, p.Categories, p.HasNextPage()})
}

func productPageFromObject(data *Object) (ProductPage, error) {
	page, err := asObject(valueOf(data, "page"), false)
	if err != nil {
		return ProductPage{}, err
	}

	cards, err := asObjects(valueOf(data, "products"))
	if err != nil {
		return ProductPage{}, err
	}

	products := make([]Product, 0, len(cards))

	for _, card := range cards {
		product, err := productFromCard(card, nil)
		if err != nil {
			return ProductPage{}, err
		}

		products = append(products, product)
	}

	result := ProductPage{Products: products}

	for _, field := range []struct {
		target  *int
		key     string
		minimum int64
	}{{&result.Number, "number", 0}, {&result.Size, "size", 1}, {&result.TotalElements, "totalElements", 0}, {&result.TotalPages, "totalPages", 0}} {
		if *field.target, err = requiredInt(valueOf(page, field.key), field.minimum); err != nil {
			return ProductPage{}, err
		}
	}

	if result.Filters, err = objectsOrEmpty(valueOf(data, "filters")); err != nil {
		return ProductPage{}, err
	}

	if result.Categories, err = objectsOrEmpty(valueOf(data, "taxonomyNodes")); err != nil {
		return ProductPage{}, err
	}

	return result, nil
}

// productFromCard maps a search card (and the card of a product detail) to a Product.
func productFromCard(data, tradeItem *Object) (Product, error) {
	images, err := objectsOrEmpty(valueOf(data, "images"))
	if err != nil {
		return Product{}, err
	}

	image, err := firstImage(images)
	if err != nil {
		return Product{}, err
	}

	product := Product{ImageURL: image, TradeItem: tradeItem}

	if product.ID, err = requiredInt(valueOf(data, "webshopId"), 1); err != nil {
		return Product{}, err
	}

	if product.Title, err = requiredString(valueOf(data, "title")); err != nil {
		return Product{}, err
	}

	current := valueOf(data, "currentPrice")
	if current == nil {
		current = valueOf(data, "priceBeforeBonus")
	}

	if product.PriceCents, err = cents(current); err != nil {
		return Product{}, err
	}

	if product.PreviousPriceCents, err = cents(valueOf(data, "priceBeforeBonus")); err != nil {
		return Product{}, err
	}

	if err := fillCardFlags(&product, data); err != nil {
		return Product{}, err
	}

	return product, nil
}

func fillCardFlags(product *Product, data *Object) error {
	var err error

	if product.Unit, err = stringOr(valueOf(data, "salesUnitSize"), ""); err != nil {
		return err
	}

	for _, field := range []struct {
		target **string
		key    string
	}{{&product.Brand, "brand"}, {&product.Category, "mainCategory"}, {&product.NutriScore, "nutriscore"}, {&product.BonusDescription, "bonusMechanism"}} {
		if *field.target, err = optionalString(valueOf(data, field.key)); err != nil {
			return err
		}
	}

	for _, field := range []struct {
		target *bool
		key    string
	}{
		{&product.IsBonus, "isBonus"},
		{&product.AvailableOnline, "availableOnline"},
		{&product.IsOrderable, "isOrderable"},
		{&product.IsSponsored, "isSponsored"},
		{&product.AgeRestricted, "nix18"},
	} {
		if *field.target, err = optionalBool(valueOf(data, field.key)); err != nil {
			return err
		}
	}

	description, err := stringOr(valueOf(data, "descriptionHighlights"), "")
	if err != nil {
		return err
	}

	product.Description = cleanDescription(description)

	return nil
}

// firstImage returns the URL of the first image when it is an https URL on static.ah.nl.
func firstImage(images []*Object) (*string, error) {
	if len(images) == 0 {
		return nil, nil //nolint:nilnil // no image is a valid result
	}

	value := valueOf(images[0], "url")
	if value == nil {
		return nil, nil //nolint:nilnil // no image is a valid result
	}

	address, err := requiredString(value)
	if err != nil {
		return nil, err
	}

	return trustedImage(address), nil
}

func trustedImage(address string) *string {
	parsed, err := url.Parse(address)
	if err != nil || !strings.HasPrefix(address, "https://") || parsed.Scheme != schemeHTTPS || parsed.Hostname() != "static.ah.nl" {
		return nil
	}

	return &address
}

// ParseProductPage maps a raw product search response (page, products, filters, taxonomyNodes) to a
// ProductPage. Malformed data gives ReasonInvalidResponse.
func ParseProductPage(data *Object) (ProductPage, error) {
	return productPageFromObject(data)
}
