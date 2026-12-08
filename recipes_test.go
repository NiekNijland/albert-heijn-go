package albertheijn_test

import (
	"slices"
	"strings"
	"testing"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
)

func TestRecipeSearchReturnsAHsSummariesUnchanged(t *testing.T) {
	t.Parallel()

	h := graphqlHarness(t, "recipeSearchV2.json")

	result, err := h.Client.Recipes().Search(background(), albertheijn.RecipeSearchOptions{Query: "pasta", Size: 2})

	mustNoError(t, err)

	page, _ := result.GetObject("page")
	total, _ := page.GetInt("total")
	equal(t, total > 1000, true)

	summaries, _ := result.GetArray("result")
	equal(t, len(summaries), 2)

	first, _ := summaries[0].(*albertheijn.Object)
	keys := first.Keys()
	equal(t, keys[len(keys)-1], "matchedIngredientsNumber")
	equal(t, slices.Contains(keys, "href"), false)

	req := graphqlRequest(h)
	contains(t, requestQuery(t, req), "recipeSearchV2(searchText: $text, start: $start, size: $size, filters: $filters, sortBy: $sortBy, sortOrder: $sortOrder)")
	equal(t, compact(t, requestVariables(t, req)), `{"text":"pasta","start":0,"size":2}`)
}

func TestRecipeSearchOptionsBecomeVariables(t *testing.T) {
	t.Parallel()

	h := graphqlHarness(t, "recipeSearchV2.json")

	_, err := h.Client.Recipes().Search(background(), albertheijn.RecipeSearchOptions{
		Filters: []albertheijn.RecipeFilter{{Group: "menugang", Values: []string{"voorgerecht"}}},
		Sort:    albertheijn.RecipeSortNewest,
		Order:   albertheijn.SortDescending,
		Start:   4,
	})

	mustNoError(t, err)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))),
		`{"start":4,"size":10,"filters":[{"group":"menugang","values":["voorgerecht"]}],"sortBy":"NEWEST","sortOrder":"DESC"}`)
}

func TestRecipeSearchValidation(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	for name, options := range map[string]albertheijn.RecipeSearchOptions{
		"long query":     {Query: strings.Repeat("a", 201)},
		"blank query":    {Query: "  "},
		"negative start": {Start: -1},
		"start too big":  {Start: 1 << 31},
		"negative size":  {Size: -1},
		"size too big":   {Size: 101},
		"sort":           {Sort: "RANDOM"},
		"order":          {Sort: albertheijn.RecipeSortNewest, Order: "UP"},
		"long group":     {Filters: []albertheijn.RecipeFilter{{Group: strings.Repeat("g", 101), Values: []string{"v"}}}},
		"blank group":    {Filters: []albertheijn.RecipeFilter{{Group: " ", Values: []string{"v"}}}},
		"no values":      {Filters: []albertheijn.RecipeFilter{{Group: "g"}}},
		"blank value":    {Filters: []albertheijn.RecipeFilter{{Group: "g", Values: []string{""}}}},
		"long value":     {Filters: []albertheijn.RecipeFilter{{Group: "g", Values: []string{strings.Repeat("v", 101)}}}},
	} {
		_, err := h.Client.Recipes().Search(background(), options)
		if err == nil {
			t.Errorf("%s: expected failure", name)

			continue
		}

		expectReason(t, err, albertheijn.ReasonInvalidArgument)
	}

	equal(t, len(h.Transport.Requests()), 0)
}

func TestRecipeGetAcceptsIdsAndUrlsAndMapsMissingRecipes(t *testing.T) {
	t.Parallel()

	for _, input := range []string{
		"1303275",
		" 1303275 ",
		"/allerhande/recept/R-R1303275/pasta-pesto",
		"https://www.ah.nl/allerhande/recept/R-R1303275",
		"https://www.ah.nl/allerhande/recept/R-R1303275/pasta?x=1",
		"http://www.ah.nl/allerhande/recept/R-R1303275/pasta/",
		"https://ah.nl/allerhande/recept/R-R1303275",
	} {
		h := graphqlHarness(t, "recipe-1303275.json")

		recipe, err := h.Client.Recipes().Get(background(), input)
		mustNoError(t, err)

		title, _ := recipe.GetString("title")
		equal(t, title != "", true)
		equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"id":1303275}`)
		contains(t, requestQuery(t, graphqlRequest(h)), "query RecipeDetail($id: Int!) {")
	}

	h := newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, `{"data":{"recipe":null}}`)

	_, err := h.Client.Recipes().Get(background(), "5")
	apiErr := expectReason(t, err, albertheijn.ReasonNotFound)
	equal(t, apiErr.Message, "AH did not return the requested recipe.")
}

func TestRecipeGetRejectsOtherInput(t *testing.T) {
	t.Parallel()

	h := newHarness(t)

	for _, input := range []string{
		"", "  ", "0", "-5", "+5", "abc", "2147483648", "%zz",
		"https://www.ah.nl/producten/product/wi1",
		"https://evil.example/allerhande/recept/R-R1/x",
		"https://user@www.ah.nl/allerhande/recept/R-R1/x",
		"https://www.ah.nl:8443/allerhande/recept/R-R1/x",
		"/allerhande/recept/R-Rabc",
		"/allerhande/recept/R-R99999999999",
		"/allerhande/recept/R-R0",
		"/allerhande/recept/R-R1\nx",
	} {
		_, err := h.Client.Recipes().Get(background(), input)
		if err == nil {
			t.Errorf("%q: expected failure", input)

			continue
		}

		expectReason(t, err, albertheijn.ReasonInvalidArgument)
	}

	equal(t, len(h.Transport.Requests()), 0)
}

func TestRecipeSuggestRelatedForProductAndIngredientProducts(t *testing.T) {
	t.Parallel()

	h := graphqlHarness(t, "recipeAutoSuggestions.json")

	suggestions, err := h.Client.Recipes().Suggest(background(), "past")
	mustNoError(t, err)
	equal(t, len(suggestions) > 0, true)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"query":"past"}`)

	h = graphqlHarness(t, "recipesRelatedToRecipe.json")
	related, err := h.Client.Recipes().Related(background(), 1303275)
	mustNoError(t, err)
	equal(t, len(related), 4)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"recipeId":1303275}`)

	h = graphqlHarness(t, "recipeSuggestionsForProductId.json")
	forProduct, err := h.Client.Recipes().ForProduct(background(), 1525)
	mustNoError(t, err)
	equal(t, len(forProduct), 5)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"productId":1525}`)

	h = graphqlHarness(t, "recipeProductSuggestionsV2.json")
	shoppable, err := h.Client.Recipes().IngredientProducts(background(), 1303275, 8)
	mustNoError(t, err)
	equal(t, len(shoppable) > 0, true)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"o":{"recipeId":1303275,"numberOfServings":8}}`)

	h = graphqlHarness(t, "recipeProductSuggestionsV2.json")
	_, err = h.Client.Recipes().IngredientProducts(background(), 1303275, 0)
	mustNoError(t, err)
	equal(t, compact(t, requestVariables(t, graphqlRequest(h))), `{"o":{"recipeId":1303275}}`)
}

func TestRecipeSimpleOperationsValidateAndRejectBadShapes(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	recipes := h.Client.Recipes()

	_, err := recipes.Suggest(background(), " ")
	expectReason(t, err, albertheijn.ReasonInvalidArgument)

	_, err = recipes.Suggest(background(), strings.Repeat("a", 201))
	expectReason(t, err, albertheijn.ReasonInvalidArgument)

	_, err = recipes.Related(background(), 0)
	expectReason(t, err, albertheijn.ReasonInvalidArgument)

	_, err = recipes.ForProduct(background(), 0)
	expectReason(t, err, albertheijn.ReasonInvalidArgument)

	for _, servings := range []int{-1, 101} {
		_, err = recipes.IngredientProducts(background(), 1, servings)
		expectReason(t, err, albertheijn.ReasonInvalidArgument)
	}

	_, err = recipes.IngredientProducts(background(), 0, 1)
	expectReason(t, err, albertheijn.ReasonInvalidArgument)
	equal(t, len(h.Transport.Requests()), 0)

	h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, `{"data":{"recipeAutoSuggestions":"x"}}`)
	_, err = recipes.Suggest(background(), "a")
	expectReason(t, err, albertheijn.ReasonInvalidResponse)

	h.Transport.PushJSON(200, `{"data":{"recipeAutoSuggestions":[1]}}`)
	_, err = recipes.Suggest(background(), "a")
	expectReason(t, err, albertheijn.ReasonInvalidResponse)

	h.Transport.PushJSON(200, `{"data":{"recipeAutoSuggestions":null}}`)
	_, err = recipes.Suggest(background(), "a")
	expectReason(t, err, albertheijn.ReasonInvalidResponse)

	h.Transport.PushJSON(200, `{"data":{"other":1}}`)
	_, err = recipes.Suggest(background(), "a")
	expectReason(t, err, albertheijn.ReasonInvalidResponse)
}
