//go:build live

//nolint:paralleltest // live tests share the network and run sequentially
package albertheijn_test

import (
	"context"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
)

// Live tests call the real AH API anonymously and read-only. They use every GraphQL document of
// the Phase 2 accessors at least once, with at least 1.1 seconds between two requests, including
// the anonymous token requests:
//
//	go test -tags live -run Live -count=1 -p 1 .
//
// Set AH_LIVE_WEBSITE=1 to include the best-effort website page, which AH mostly blocks.

const livePause = 1100 * time.Millisecond

// pacedTransport spaces the requests of all live tests.
type pacedTransport struct {
	inner albertheijn.Transport

	mu   sync.Mutex
	last time.Time
}

func (p *pacedTransport) Do(ctx context.Context, req *albertheijn.Request) (*albertheijn.Response, error) {
	p.mu.Lock()

	if wait := livePause - time.Since(p.last); wait > 0 {
		time.Sleep(wait)
	}

	p.last = time.Now()
	p.mu.Unlock()

	return p.inner.Do(ctx, req)
}

var livePacer = &pacedTransport{inner: albertheijn.NewHTTPTransport(30*time.Second, 10*time.Second)}

func liveClient(t *testing.T) *albertheijn.Client {
	t.Helper()

	client, err := albertheijn.New(albertheijn.WithTransport(livePacer))
	if err != nil {
		t.Fatalf("client builds: %v", err)
	}

	return client
}

func TestLiveProducts(t *testing.T) {
	client := liveClient(t)
	products := client.Products()

	page, err := products.Search(background(), albertheijn.SearchOptions{Query: "melk", Size: 3})
	mustNoError(t, err)
	equal(t, len(page.Products) > 0, true)

	// ProductDetail
	product, err := products.Get(background(), 129400)
	mustNoError(t, err)
	equal(t, product.ID, 129400)

	_, err = products.Get(background(), 2147483000)
	expectReason(t, err, albertheijn.ReasonNotFound)

	// ProductTradeItem
	item, err := products.TradeItem(background(), 1525)
	mustNoError(t, err)
	equal(t, item != nil, true)

	many, err := products.Many(background(), []int{1525, 129400})
	mustNoError(t, err)
	equal(t, len(many), 2)

	// ProductCrossSells
	crossSells, err := products.CrossSells(background(), 129400, 0)
	mustNoError(t, err)

	_, present := crossSells.GetArray("products")
	equal(t, present, true)

	// ProductAlternatives
	alternatives, err := products.Alternatives(background(), 1525, 3)
	mustNoError(t, err)

	_, present = alternatives.GetArray("products")
	equal(t, present, true)

	// ProductOtherSorts
	_, err = products.OtherSorts(background(), 1525)
	mustNoError(t, err)

	// ProductConvertId
	converted, err := products.ConvertID(background(), 571118)
	mustNoError(t, err)
	equal(t, converted, 129400)
}

func TestLiveRecipes(t *testing.T) {
	client := liveClient(t)
	recipes := client.Recipes()

	// RecipeSearch, with the extra variables
	result, err := recipes.Search(background(), albertheijn.RecipeSearchOptions{Query: "pasta", Size: 2})
	mustNoError(t, err)

	summaries, _ := result.GetArray("result")
	equal(t, len(summaries) > 0, true)

	filtered, err := recipes.Search(background(), albertheijn.RecipeSearchOptions{
		Filters: []albertheijn.RecipeFilter{{Group: "menugang", Values: []string{"voorgerecht"}}},
		Sort:    albertheijn.RecipeSortNewest,
		Order:   albertheijn.SortDescending,
		Start:   2,
		Size:    2,
	})
	mustNoError(t, err)

	_, present := filtered.GetArray("result")
	equal(t, present, true)

	// RecipeDetail
	_, err = recipes.Get(background(), "1303275")
	mustNoError(t, err)

	_, err = recipes.Get(background(), "https://www.ah.nl/allerhande/recept/R-R1303275/pasta-pesto")
	mustNoError(t, err)

	// RecipeAutoSuggestions
	suggestions, err := recipes.Suggest(background(), "past")
	mustNoError(t, err)
	equal(t, len(suggestions) > 0, true)

	// RecipesRelated
	_, err = recipes.Related(background(), 1303275)
	mustNoError(t, err)

	// RecipesForProduct
	_, err = recipes.ForProduct(background(), 1525)
	mustNoError(t, err)

	// RecipeShoppable, with and without servings
	_, err = recipes.IngredientProducts(background(), 1303275, 0)
	mustNoError(t, err)

	_, err = recipes.IngredientProducts(background(), 1303275, 8)
	mustNoError(t, err)
}

func TestLiveCategories(t *testing.T) {
	client := liveClient(t)
	categories := client.Categories()

	// TopLevelTaxonomies
	top, err := categories.TopLevel(background())
	mustNoError(t, err)
	equal(t, len(top) > 0, true)

	// TaxonomyById
	tree, err := categories.Tree(background(), 6401)
	mustNoError(t, err)
	equal(t, len(tree) > 0, true)

	// TaxonomyByName
	byName, err := categories.ByName(background(), "kaas")
	mustNoError(t, err)
	equal(t, len(byName) > 0, true)

	// TaxonomyPath
	path, err := categories.Path(background(), []int{129400})
	mustNoError(t, err)
	equal(t, len(path) > 0, true)

	_, err = categories.Products(background(), 2390, albertheijn.SearchOptions{Size: 3})
	mustNoError(t, err)
}

func TestLiveBonus(t *testing.T) {
	client := liveClient(t)
	bonus := client.Bonus()

	_, err := bonus.Periods(background())
	mustNoError(t, err)

	// BonusCategories
	categories, err := bonus.Categories(background())
	mustNoError(t, err)
	equal(t, len(categories) > 0, true)

	// BonusPromotions: the whole week, then with every option
	promotions, err := bonus.Promotions(background(), albertheijn.BonusPromotionOptions{})
	mustNoError(t, err)
	equal(t, len(promotions) > 0, true)

	_, err = bonus.Promotions(background(), albertheijn.BonusPromotionOptions{Spotlight: true})
	mustNoError(t, err)

	today := time.Now().UTC()
	_, err = bonus.Promotions(background(), albertheijn.BonusPromotionOptions{
		PeriodStart:   today.Format(time.DateOnly),
		PeriodEnd:     today.AddDate(0, 0, 6).Format(time.DateOnly),
		PromotionType: "NATIONAL",
		SegmentType:   "AH",
	})
	mustNoError(t, err)

	// BonusGroup, for a group id of the current week
	group, err := bonus.Promotions(background(), albertheijn.BonusPromotionOptions{GroupID: liveGroupID(t, promotions)})
	mustNoError(t, err)
	equal(t, len(group) > 0, true)
}

// liveGroupID returns the id of the first promotion that is a group of several products.
func liveGroupID(t *testing.T, promotions []*albertheijn.Object) string {
	t.Helper()

	for _, promotion := range promotions {
		count, _ := promotion.GetInt("productCount")
		if count < 2 {
			continue
		}

		if id, ok := promotion.GetString("id"); ok && id != "" {
			return id
		}

		if id, ok := promotion.GetInt("id"); ok {
			return strconv.FormatInt(id, 10)
		}
	}

	t.Fatal("no promotion group found in this week's Bonus promotions")

	return ""
}

func TestLiveStoresAndDelivery(t *testing.T) {
	client := liveClient(t)

	// StoresSearch, by postal code and by location
	_, err := client.Stores().Search(background(), albertheijn.StoreQuery{PostalCode: "1012JS", Limit: 2})
	mustNoError(t, err)

	_, err = client.Stores().Search(background(), albertheijn.StoreQuery{
		Location: &albertheijn.Location{Latitude: 52.0919, Longitude: 5.1229}, Limit: 2, Start: 1,
	})
	mustNoError(t, err)

	// StoresInformation
	store, err := client.Stores().Get(background(), 5606)
	mustNoError(t, err)

	_, present := store.GetString("name")
	equal(t, present, true)

	// StoresGeoLocationSuggestions
	places, err := client.Stores().SuggestLocations(background(), "Utrecht")
	mustNoError(t, err)
	equal(t, len(places) > 0, true)

	// AddressSearch, without and with a house number addition
	address, err := client.Delivery().Address(background(), "1506MA", 11, "")
	mustNoError(t, err)

	_, err = client.Delivery().Address(background(), "1506MA", 11, "A")
	mustNoError(t, err)

	// DeliverySlots
	completed, err := albertheijn.DeliveryAddressFrom(address)
	mustNoError(t, err)

	days, err := client.Delivery().Slots(background(), completed)
	mustNoError(t, err)
	equal(t, len(days) > 0, true)
}

func TestLiveSearch(t *testing.T) {
	client := liveClient(t)

	// SearchSuggestions
	sections, err := client.Search().Suggest(background(), "melk")
	mustNoError(t, err)
	equal(t, len(sections) > 0, true)

	// SearchProducts, plain and with every facet
	plain, err := client.Search().Products(background(), albertheijn.SearchProductsOptions{Query: "kaas", Size: 3})
	mustNoError(t, err)

	found, _ := plain.GetInt("totalFound")
	equal(t, found > 0, true)

	_, err = client.Search().Products(background(), albertheijn.SearchProductsOptions{
		Query: "kaas", Size: 3, Page: 1, Sort: albertheijn.SearchSortPriceLow, BonusOnly: true,
		Brands: []string{"old-amsterdam"}, NutriScores: []string{"a", "b"}, Diets: []string{"vegetarisch"},
	})
	mustNoError(t, err)
}

func TestLiveWebsiteIsBestEffort(t *testing.T) {
	if os.Getenv("AH_LIVE_WEBSITE") != "1" {
		t.Skip("set AH_LIVE_WEBSITE=1 and install curl-impersonate to try the website reader")
	}

	client := liveClient(t)

	page, err := client.Website().Page(background(), "/bonus")
	if err != nil {
		t.Logf("the website reader failed, which AH causes for most pages: %v", err)

		return
	}

	t.Logf("fetched %s with %d links", page.URL, len(page.Links))
}
