---
title: Usage
weight: 3
---

Every method takes a `context.Context` first. Reads work anonymously; a client is bound to one profile (`anonymous` by default) and `ForProfile` returns another client that shares the configuration, transport and token store.

```go
member, err := client.ForProfile("personal")
```

## Products

```go
page, err := client.Products().Search(ctx, albertheijn.SearchOptions{Query: "melk", Size: 30, Sort: albertheijn.SortPriceLow})
product, err := client.Products().Get(ctx, 129400)
item, err := client.Products().TradeItem(ctx, 129400) // nil for virtual bundles
many, err := client.Products().Many(ctx, []int{1525, 129400})

for product, err := range client.Products().Iterate(ctx, albertheijn.SearchOptions{Query: "kaas"}, albertheijn.IterateOptions{MaxPages: 3, BonusOnly: true}) {
	if err != nil {
		return err
	}

	fmt.Println(product.Title)
}
```

- `SearchOptions`: `Query` (up to 200 characters, may be empty with a `TaxonomyID`), `Page` (zero-based), `Size` (1 to 100, default 30), `TaxonomyID`, `Sort`, `Brand`.
- `Get` uses a GraphQL `product(id:)` lookup. An unknown id gives reason `not_found`. The `Product` has prices in integer cents, `PriceCents` and `PreviousPriceCents` are `nil` when AH sends none, and `TradeItem` holds AH's raw trade item (gtin, contents, ingredients, allergens, nutrition, storage, origin) with its key order.
- `Many` makes one request for at most 20 distinct ids, keeps the input order and skips unknown ids. The products have the search card shape, so no trade item.
- `Iterate` scans at most `MaxPages` pages (default 5, at most 100), yields every product id once and yields an error as its last element.
- `CrossSells` (limit 1 to 50, default 10), `Alternatives` (size 1 to 100, default 10) and `OtherSorts` return AH's JSON. `ConvertID` turns a headquarters id (`hqId`) into the webshop id.

## Recipes

```go
result, err := client.Recipes().Search(ctx, albertheijn.RecipeSearchOptions{
	Query:   "pasta",
	Filters: []albertheijn.RecipeFilter{{Group: "menugang", Values: []string{"voorgerecht"}}},
	Sort:    albertheijn.RecipeSortNewest,
	Order:   albertheijn.SortDescending,
	Size:    10,
})
recipe, err := client.Recipes().Get(ctx, "https://www.ah.nl/allerhande/recept/R-R1303275/pasta") // or "1303275"
shopping, err := client.Recipes().IngredientProducts(ctx, 1303275, 8) // scaled to 8 servings
```

`Start` is an item offset, `Size` is 1 to 100 (default 10). A query that is given must not be blank. `Order` can be set without `Sort`. The filter groups and values come from the `filters` of a previous result. `Get` accepts a recipe id or an http(s) URL on `www.ah.nl` or `ah.nl`, or a path, with `/allerhande/recept/R-R<id>`; anything else is `invalid_argument`. `Suggest`, `Related` and `ForProduct` are small lookups. `IngredientProducts` maps every ingredient to a purchasable product (null for pantry items) and never touches the basket.

## Categories

`TopLevel` lists the top categories. `Tree(id)` returns a category and its whole subtree as AH's flat list: the requested node first, then every descendant. The `parents` and `children` of a node are lists of ids, and some child ids are not in the list. `ByName(slug)` is the same by slug, `Path(productIDs)` returns breadcrumbs as one flat list, `Products(id, SearchOptions)` lists the products of a category through the product search.

## Bonus

```go
periods, err := client.Bonus().Periods(ctx)
section, err := client.Bonus().Section(ctx, "Kaas", "")        // empty date means today in Europe/Amsterdam
promotions, err := client.Bonus().Promotions(ctx, albertheijn.BonusPromotionOptions{PromotionType: "NATIONAL"})
group, err := client.Bonus().Promotions(ctx, albertheijn.BonusPromotionOptions{GroupID: "821736"}) // with products
```

`Promotions` returns the whole week in one response, including the ETOS and Gall & Gall offers. Filter on `promotionType` `NATIONAL` for the AH Bonus page. `PeriodStart` and `PeriodEnd` (YYYY-MM-DD) can be given separately, `SegmentType` filters on a segment such as `AH`, and `GroupID` cannot be combined with `Spotlight`.

## Stores, delivery and search

```go
stores, err := client.Stores().Search(ctx, albertheijn.StoreQuery{PostalCode: "1012 JS", Limit: 3})
places, err := client.Stores().SuggestLocations(ctx, "Utrecht") // coordinates for StoreQuery.Location

address, err := client.Delivery().Address(ctx, "1506 MA", 11, "")
complete, err := albertheijn.DeliveryAddressFrom(address)
days, err := client.Delivery().Slots(ctx, complete) // read-only, never books

sections, err := client.Search().Suggest(ctx, "melk")
found, err := client.Search().Products(ctx, albertheijn.SearchProductsOptions{Query: "kaas", BonusOnly: true, NutriScores: []string{"A", "B"}})
```

Store search ranks all stores by distance; it is not a radius. Slot timestamps are UTC. `Slots` needs a street and a city (and takes an optional `CountryCode`, default `NLD`), so build the address with `DeliveryAddressFrom` or fill every field; `DeliveryAddressFrom` rejects a result that is not valid. The delivery address is supplied by the caller and is never stored or logged. `SearchProductsOptions` pages are zero-based and the size is 1 to 40 (default 20); brands and diets are lower-case slugs; promoted products can repeat across pages.

## Account, basket and favourites

These need a connected profile ([Login flow](login-flow.md)).

```go
basket, err := member.Basket().Get(ctx)
basket, err = member.Basket().AddChecked(ctx, 129400, 2)
profile, err := member.Account().Profile(ctx)
lists, err := member.Favorites().All(ctx)
```

Product ids are positive, quantities are 1 to 99 (0 to 99 for `SetQuantity`), a basket change holds 1 to 50 distinct items. `AddChecked` and `SetQuantityChecked` read the basket first and fail with reason `order_protected` when `summary.orderId` or `summary.state` is set, when `itemsInOrder` has items, or when those keys are missing from a basket that otherwise looks fine. A missing `itemsInOrder` key is `invalid_response`; only an explicit `null` or `[]` passes. `AssertNoOrderContext(basket)` is the same check as a pure function. It is a precheck, not an atomic guarantee: the AH app or another process can still change the basket between the read and the write. A second checked operation on the same client and profile at the same moment fails with `token_busy`.

## Data types

- `Product` and `ProductPage` serialise to JSON with camelCase keys in declaration order; `Product` adds `url` and `currency` after `tradeItem`, `ProductPage` adds `hasNextPage` after `categories`.
- `Object` is an ordered JSON object (`Get`, `GetString`, `GetInt`, `GetFloat`, `GetBool`, `GetObject`, `GetArray`, `Keys`, `Set`). Numbers that are not integers are `Number` literals.
- `CanonicalJSON(value)` writes two-space indented JSON without HTML or Unicode escaping and with a trailing newline. It is what the `golden/` files use.
- Money in AH's own JSON is `{"amount": <euros>}`; in `Product` it is integer cents.

## Errors

Every failure is a `*Error` with `Reason`, `Message`, optional `Status`, `RetryAfter` and `HasRetryAfter`, and `OutcomeUnknown`. The message never holds response bodies, headers, tokens or URLs with secrets.

```go
if errors.Is(err, albertheijn.ErrRateLimited) {
	var apiErr *albertheijn.Error
	if errors.As(err, &apiErr) && apiErr.HasRetryAfter {
		time.Sleep(apiErr.RetryAfter)
	}
}
```

| Reason | Meaning |
|---|---|
| `authentication` | 401, a rejected account session or a profile that is not connected |
| `access_denied` | 403 |
| `not_found` | 404 or an unknown id |
| `rate_limited` | 429 |
| `upstream` | any other non-2xx status |
| `connection` | the request could not complete (also a cancelled context, which stays visible to `errors.Is`) |
| `transport` | the website fetcher failed |
| `invalid_response` | AH sent something the library cannot read |
| `graphql` | AH rejected the GraphQL operation, including HTTP 400 validation errors and redacted resolver errors |
| `mutation_rejected` | AH did not confirm a write |
| `token_storage` | the token store failed |
| `token_busy` | another caller holds the profile lock, or another cart operation is running |
| `redirect` | too many redirects on a website page |
| `order_protected` | the basket is linked to an order |
| `invalid_argument` | invalid caller input, checked before any I/O |
| `configuration` | invalid options, checked by `New` |

`IsOutcomeUnknown(err)` is true for write attempts that lost the connection, got a 5xx, got a malformed response or were not confirmed: read the basket before you try again.
