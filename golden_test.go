package albertheijn_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()

	content, err := os.ReadFile(filepath.Join("testdata", name)) //nolint:gosec // test fixture path
	if err != nil {
		t.Fatalf("reading fixture %s: %v", name, err)
	}

	return content
}

func fixtureObject(t *testing.T, name string) *albertheijn.Object {
	t.Helper()

	object := albertheijn.NewObject()
	if err := object.UnmarshalJSON(readFixture(t, name)); err != nil {
		t.Fatalf("decoding fixture %s: %v", name, err)
	}

	return object
}

func assertGolden(t *testing.T, name string, value any) {
	t.Helper()

	actual, err := albertheijn.CanonicalJSON(value)
	if err != nil {
		t.Fatalf("encoding %s: %v", name, err)
	}

	path := filepath.Join("golden", name)

	if os.Getenv("AH_UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(path, actual, 0o600); err != nil {
			t.Fatalf("writing golden %s: %v", name, err)
		}

		return
	}

	expected, err := os.ReadFile(path) //nolint:gosec // golden path
	if err != nil {
		t.Fatalf("reading golden %s: %v", name, err)
	}

	if !bytes.Equal(expected, actual) {
		t.Errorf("golden %s differs from the implementation output", name)
	}
}

// goldenFixtures maps golden files to a function that builds their value from a fixture.
func TestGoldenProductPages(t *testing.T) {
	t.Parallel()

	for golden, fixture := range map[string]string{
		"product-page.json":          "search.json",
		"product-category-page.json": "category.json",
	} {
		t.Run(golden, func(t *testing.T) {
			t.Parallel()

			page, err := albertheijn.ParseProductPage(fixtureObject(t, fixture))
			if err != nil {
				t.Fatalf("mapping %s: %v", fixture, err)
			}

			assertGolden(t, golden, page)
		})
	}
}

func TestGoldenBonusPeriods(t *testing.T) {
	t.Parallel()

	periods, ok := fixtureObject(t, "bonus.json").GetArray("periods")
	if !ok {
		t.Fatal("bonus fixture has no periods")
	}

	assertGolden(t, "bonus-periods.json", periods)
}

func TestGoldenRecipe(t *testing.T) {
	t.Parallel()

	assertGolden(t, "recipe.json", fixtureObject(t, "recipe.json"))
}

func TestGoldenPageResult(t *testing.T) {
	t.Parallel()

	result, err := albertheijn.ParsePage(string(readFixture(t, "category.html")))
	if err != nil {
		t.Fatalf("parsing category page: %v", err)
	}

	result.URL = "https://www.ah.nl/producten/6401/groente-aardappelen"

	assertGolden(t, "page-result.json", result)
}

func anyList(objects []*albertheijn.Object) []any {
	list := make([]any, 0, len(objects))
	for _, object := range objects {
		list = append(list, object)
	}

	return list
}

func TestGoldenPhaseTwoResults(t *testing.T) {
	t.Parallel()

	for golden, fetch := range map[string]struct {
		fixture string
		call    func(*albertheijn.Client) (any, error)
	}{
		"recipe-search.json": {"recipeSearchV2.json", func(c *albertheijn.Client) (any, error) {
			return c.Recipes().Search(background(), albertheijn.RecipeSearchOptions{Query: "pasta", Size: 2})
		}},
		"recipe-detail.json": {"recipe-1303275.json", func(c *albertheijn.Client) (any, error) {
			return c.Recipes().Get(background(), "1303275")
		}},
		"taxonomy-tree-6401.json": {"productTaxonomyById-6401.json", func(c *albertheijn.Client) (any, error) {
			nodes, err := c.Categories().Tree(background(), 6401)

			return anyList(nodes), err
		}},
		"store-search.json": {"storesSearch-postalcode.json", func(c *albertheijn.Client) (any, error) {
			return c.Stores().Search(background(), albertheijn.StoreQuery{PostalCode: "1012JS", Limit: 3})
		}},
		"bonus-promotions.json": {"bonusPromotions.json", func(c *albertheijn.Client) (any, error) {
			promotions, err := c.Bonus().Promotions(background(), albertheijn.BonusPromotionOptions{})

			return anyList(promotions), err
		}},
		"search-suggestions.json": {"search-suggestions.json", func(c *albertheijn.Client) (any, error) {
			sections, err := c.Search().Suggest(background(), "melk")

			return anyList(sections), err
		}},
	} {
		t.Run(golden, func(t *testing.T) {
			t.Parallel()

			h := graphqlHarness(t, fetch.fixture)

			value, err := fetch.call(h.Client)
			mustNoError(t, err)

			assertGolden(t, golden, value)
		})
	}
}
