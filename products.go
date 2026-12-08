package albertheijn

import (
	"context"
	"iter"
	"strings"
)

const (
	maxManyProducts     = 20
	defaultIteratePages = 5
	maxIteratePages     = 100
	defaultCrossSells   = 10
	maxCrossSells       = 50
	defaultAlternatives = 10
	maxAlternatives     = 100
)

// Products is the product catalogue, readable without an account.
type Products struct {
	client *Client
}

// Search searches products. The first page is page zero.
func (p Products) Search(ctx context.Context, options SearchOptions) (ProductPage, error) {
	if err := options.Validate(); err != nil {
		return ProductPage{}, err
	}

	data, err := p.client.get(ctx, "/mobile-services/product/search/v2", options.parameters(), false)
	if err != nil {
		return ProductPage{}, err
	}

	return productPageFromObject(data)
}

// Get returns one product, with its trade item data (gtin, ingredients, allergens, nutrition) when
// AH has it. An unknown product gives ReasonNotFound.
func (p Products) Get(ctx context.Context, id int) (Product, error) {
	if err := checkID(id, "Product IDs"); err != nil {
		return Product{}, err
	}

	node, err := p.client.lookup(ctx, productDetailDocument, obj("productId", id), "product", "product")
	if err != nil {
		return Product{}, err
	}

	return productFromDetail(node)
}

// TradeItem returns the raw trade item of a product (gtin, contents, ingredients, allergens,
// nutrition, storage, origin, usage, contact, marketing) with AH's key order. It is nil for virtual
// bundles, which have no trade item. An unknown product gives ReasonNotFound.
func (p Products) TradeItem(ctx context.Context, id int) (*Object, error) {
	if err := checkID(id, "Product IDs"); err != nil {
		return nil, err
	}

	node, err := p.client.lookup(ctx, productTradeItemDocument, obj("productId", id), "product", "product")
	if err != nil {
		return nil, err
	}

	value := valueOf(node, "tradeItem")
	if value == nil {
		return nil, nil //nolint:nilnil // a virtual bundle has no trade item, which is a valid result
	}

	return asObject(value, false)
}

// Many returns at most 20 distinct products in one request, in input order. Unknown ids are
// skipped without an error. Duplicate ids are looked up once. The products come from the search
// card shape, so they have no trade item.
func (p Products) Many(ctx context.Context, ids []int) ([]Product, error) {
	if len(ids) > maxManyProducts {
		return nil, invalidArgument("Supply a list of at most 20 product IDs.")
	}

	distinct := make([]any, 0, len(ids))
	seen := make(map[int]struct{}, len(ids))

	for _, id := range ids {
		if id < 1 || id > maxGraphQLInt {
			return nil, invalidArgument("Product IDs must be positive integers.")
		}

		if _, duplicate := seen[id]; !duplicate {
			seen[id] = struct{}{}

			distinct = append(distinct, id)
		}
	}

	if len(distinct) == 0 {
		return []Product{}, nil
	}

	data, err := p.client.getList(ctx, "/mobile-services/product/search/v2/products", obj("ids", distinct, "sortOn", "INPUT_PRODUCT_IDS"))
	if err != nil {
		return nil, err
	}

	cards, err := asObjects(data)
	if err != nil {
		return nil, err
	}

	products := make([]Product, 0, len(cards))

	for _, card := range cards {
		product, err := productFromCard(card, nil)
		if err != nil {
			return nil, err
		}

		products = append(products, product)
	}

	return products, nil
}

// CrossSells returns complementary products of a product as AH's JSON: a model name and version and
// a list of product summaries. The limit is 1 to 50; zero means 10.
func (p Products) CrossSells(ctx context.Context, id, limit int) (*Object, error) {
	if limit == 0 {
		limit = defaultCrossSells
	}

	if err := checkID(id, "Product IDs"); err != nil {
		return nil, err
	}

	if err := checkRange(limit, maxCrossSells, "The cross-sell limit"); err != nil {
		return nil, err
	}

	root, err := p.client.root(ctx, productCrossSellsDocument, obj("productId", id, "limit", limit, "offset", 0), "productCrossSellsV2")
	if err != nil {
		return nil, err
	}

	return asObject(root, false)
}

// Alternatives returns similar products of a product as AH's JSON: a list of product summaries
// under products. The size is 1 to 100; zero means 10.
func (p Products) Alternatives(ctx context.Context, id, size int) (*Object, error) {
	if size == 0 {
		size = defaultAlternatives
	}

	if err := checkID(id, "Product IDs"); err != nil {
		return nil, err
	}

	if err := checkRange(size, maxAlternatives, "The alternatives size"); err != nil {
		return nil, err
	}

	root, err := p.client.root(ctx, productAlternativesDocument, obj("productId", id, "size", size), "productAlternatives")
	if err != nil {
		return nil, err
	}

	return asObject(root, false)
}

// OtherSorts returns the other pack sizes of a product: a list of id, title and salesUnitSize.
func (p Products) OtherSorts(ctx context.Context, id int) ([]*Object, error) {
	if err := checkID(id, "Product IDs"); err != nil {
		return nil, err
	}

	root, err := p.client.root(ctx, productOtherSortsDocument, obj("productId", id), "productOtherSorts")
	if err != nil {
		return nil, err
	}

	return asObjects(root)
}

// ConvertID converts a headquarters product id (hqId) to the webshop product id.
func (p Products) ConvertID(ctx context.Context, sourceID int) (int, error) {
	if err := checkID(sourceID, "Product IDs"); err != nil {
		return 0, err
	}

	root, err := p.client.root(ctx, productConvertIDDocument, obj("sourceId", sourceID), "productConvertId")
	if err != nil {
		return 0, err
	}

	if root == nil {
		return 0, &Error{Reason: ReasonNotFound, Message: "AH knows no webshop product for that ID."}
	}

	return requiredInt(root, 1)
}

// IterateOptions bound a pagination.
type IterateOptions struct {
	// MaxPages is the number of pages to scan, 1 to 100. Zero means 5.
	MaxPages int
	// BonusOnly yields only Bonus products, still within the scanned pages.
	BonusOnly bool
}

// Iterate lazily walks the search pages starting at options.Page. It stops after MaxPages pages,
// when there is no next page or when a page is empty, and yields every product id once, which
// removes sponsored repeats. An error is yielded as the last element.
func (p Products) Iterate(ctx context.Context, options SearchOptions, iterate IterateOptions) iter.Seq2[Product, error] {
	return func(yield func(Product, error) bool) {
		pages := iterate.MaxPages
		if pages == 0 {
			pages = defaultIteratePages
		}

		if pages < 1 || pages > maxIteratePages {
			yield(Product{}, invalidArgument("maxPages must be between 1 and 100."))

			return
		}

		seen := map[int]struct{}{}

		for offset := range pages {
			next := options
			next.Page = options.Page + offset

			page, err := p.Search(ctx, next)
			if err != nil {
				yield(Product{}, err)

				return
			}

			if !yieldFresh(page.Products, seen, iterate.BonusOnly, yield) || !page.HasNextPage() || len(page.Products) == 0 {
				return
			}
		}
	}
}

// yieldFresh yields the products that were not seen before and reports whether the consumer wants
// more.
func yieldFresh(products []Product, seen map[int]struct{}, bonusOnly bool, yield func(Product, error) bool) bool {
	for index := range products {
		product := products[index]

		if _, duplicate := seen[product.ID]; duplicate || (bonusOnly && !product.IsBonus) {
			continue
		}

		seen[product.ID] = struct{}{}

		if !yield(product, nil) {
			return false
		}
	}

	return true
}

// productFromDetail maps the GraphQL product to a Product.
func productFromDetail(node *Object) (Product, error) {
	id, err := requiredInt(valueOf(node, "id"), 1)
	if err != nil {
		return Product{}, err
	}

	product := Product{ID: id, TradeItem: nil}

	if err := fillDetailStrings(&product, node); err != nil {
		return Product{}, err
	}

	if err := fillDetailPrices(&product, node); err != nil {
		return Product{}, err
	}

	if err := fillDetailAvailability(&product, node); err != nil {
		return Product{}, err
	}

	if value := valueOf(node, "tradeItem"); value != nil {
		if product.TradeItem, err = asObject(value, false); err != nil {
			return Product{}, err
		}
	}

	return product, nil
}

func fillDetailStrings(product *Product, node *Object) error {
	var err error

	if product.Title, err = requiredString(valueOf(node, "title")); err != nil {
		return err
	}

	if product.Unit, err = stringOr(valueOf(node, "salesUnitSize"), ""); err != nil {
		return err
	}

	if product.Brand, err = optionalString(valueOf(node, "brand")); err != nil {
		return err
	}

	if product.Category, err = detailCategory(node); err != nil {
		return err
	}

	if product.NutriScore, err = detailNutriScore(valueOf(node, "icons")); err != nil {
		return err
	}

	if product.IsSponsored, err = optionalBool(valueOf(node, "isSponsored")); err != nil {
		return err
	}

	summary, err := stringOr(valueOf(node, "summary"), "")
	if err != nil {
		return err
	}

	product.Description = cleanDescription(summary)

	if product.AgeRestricted, err = optionalBool(valueOf(node, "ageCheck")); err != nil {
		return err
	}

	product.ImageURL, err = detailImage(valueOf(node, "imagePack"))

	return err
}

func fillDetailPrices(product *Product, node *Object) error {
	value := valueOf(node, "priceV2")
	if value == nil {
		return nil
	}

	price, err := asObject(value, false)
	if err != nil {
		return err
	}

	if product.PriceCents, err = amountCents(valueOf(price, "now")); err != nil {
		return err
	}

	if product.PreviousPriceCents, err = amountCents(valueOf(price, "was")); err != nil {
		return err
	}

	discount := valueOf(price, "discount")
	if discount == nil {
		return nil
	}

	entry, err := asObject(discount, false)
	if err != nil {
		return err
	}

	product.IsBonus = true
	product.BonusDescription, err = optionalString(valueOf(entry, "description"))

	return err
}

func amountCents(value any) (*int, error) {
	if value == nil {
		return nil, nil //nolint:nilnil // an absent price is a valid result
	}

	amount, err := asObject(value, false)
	if err != nil {
		return nil, err
	}

	return cents(valueOf(amount, "amount"))
}

func fillDetailAvailability(product *Product, node *Object) error {
	value := valueOf(node, "availability")
	if value == nil {
		return nil
	}

	availability, err := asObject(value, false)
	if err != nil {
		return err
	}

	if product.IsOrderable, err = optionalBool(valueOf(availability, "isOrderable")); err != nil {
		return err
	}

	online := valueOf(availability, "online")
	if online == nil {
		return nil
	}

	entry, err := asObject(online, false)
	if err != nil {
		return err
	}

	status, err := stringOr(valueOf(entry, "status"), "")
	if err != nil {
		return err
	}

	product.AvailableOnline = status == "AVAILABLE"

	return nil
}

// detailImage finds the first image URL in an imagePack, which may be a list or a single entry,
// each holding a large rendition that is a list or a single object.
func detailImage(value any) (*string, error) {
	switch typed := value.(type) {
	case nil:
		return nil, nil //nolint:nilnil // no image is a valid result
	case []any:
		for _, item := range typed {
			if image, err := detailImage(item); image != nil || err != nil {
				return image, err
			}
		}

		return nil, nil //nolint:nilnil // no image is a valid result
	case *Object:
		if large := valueOf(typed, "large"); large != nil {
			return detailImage(large)
		}

		address := valueOf(typed, "url")
		if address == nil {
			return nil, nil //nolint:nilnil // no image is a valid result
		}

		text, err := requiredString(address)
		if err != nil {
			return nil, err
		}

		return trustedImage(text), nil
	default:
		return nil, malformed(false)
	}
}

// detailCategory is the main category: the first entry of taxonomyPath, else the part of category
// before the slash.
func detailCategory(node *Object) (*string, error) {
	path, err := objectsOrEmpty(valueOf(node, "taxonomyPath"))
	if err != nil {
		return nil, err
	}

	if len(path) > 0 {
		if name := valueOf(path[0], "name"); name != nil {
			return optionalString(name)
		}
	}

	category, err := optionalString(valueOf(node, "category"))
	if err != nil || category == nil {
		return nil, err
	}

	main, _, _ := strings.Cut(*category, "/")

	return &main, nil
}

const nutriScorePrefix = "NUTRISCORE_"

// detailNutriScore reads the letter of the NUTRISCORE_x icon.
func detailNutriScore(value any) (*string, error) {
	if value == nil {
		return nil, nil //nolint:nilnil // no icons means no score
	}

	icons, ok := value.([]any)
	if !ok {
		return nil, malformed(false)
	}

	for _, icon := range icons {
		name, ok := icon.(string)
		if !ok {
			return nil, malformed(false)
		}

		if letter, found := strings.CutPrefix(name, nutriScorePrefix); found && letter != "" {
			return &letter, nil
		}
	}

	return nil, nil //nolint:nilnil // no score icon
}
