package albertheijn

import (
	"context"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	defaultRecipePage   = 10
	maxRecipePage       = 100
	maxRecipeServings   = 100
	maxFilterTextLength = 100
)

const recipeInputMessage = "Supply a recipe ID or an AH recipe URL (/allerhande/recept/R-R<id>/...)."

var (
	recipeNumberPattern = regexp.MustCompile(`^\d{1,10}$`)
	recipeURLPattern    = regexp.MustCompile(`^/allerhande/recept/R-R([1-9]\d{0,9})(?:/[^/]*)?/?$`)
)

// RecipeSort is a sort field of recipe searches.
type RecipeSort string

// The verified recipe sort fields.
const (
	RecipeSortNewest    RecipeSort = "NEWEST"
	RecipeSortPopular   RecipeSort = "POPULAR"
	RecipeSortTotalTime RecipeSort = "TOTAL_TIME"
)

// SortOrder is the direction of a recipe sort.
type SortOrder string

// The sort directions.
const (
	SortAscending  SortOrder = "ASC"
	SortDescending SortOrder = "DESC"
)

// RecipeFilter restricts a recipe search to values of a filter group. The groups and their values
// come from the filters of a previous search result, for example group "menugang" with the value
// "voorgerecht".
type RecipeFilter struct {
	Group  string
	Values []string
}

// RecipeSearchOptions describe a recipe search.
type RecipeSearchOptions struct {
	// Query is the search text, up to 200 characters. Empty lists all recipes.
	Query string
	// Filters restrict the search. The filters apply together.
	Filters []RecipeFilter
	// Sort is the sort field. Empty means AH's relevance order.
	Sort RecipeSort
	// Order is the sort direction. Empty leaves it to AH.
	Order SortOrder
	// Start is the offset of the first result, not a page number.
	Start int
	// Size is the number of results, 1 to 100. Zero means 10.
	Size int
}

// Validate checks the options and returns an Error with ReasonInvalidArgument when one is invalid.
func (o RecipeSearchOptions) Validate() error {
	if o.Query != "" {
		if err := checkText(o.Query, "The recipe query", maxQueryLength); err != nil {
			return err
		}
	}

	if err := validateRecipeFilters(o.Filters); err != nil {
		return err
	}

	if !slices.Contains([]RecipeSort{"", RecipeSortNewest, RecipeSortPopular, RecipeSortTotalTime}, o.Sort) {
		return invalidArgument("The recipe sort must be one of NEWEST, POPULAR, TOTAL_TIME.")
	}

	if !slices.Contains([]SortOrder{"", SortAscending, SortDescending}, o.Order) {
		return invalidArgument("The recipe sort order must be one of ASC, DESC.")
	}

	if err := checkOffset(o.Start, "The recipe start offset"); err != nil {
		return err
	}

	size := o.Size
	if size == 0 {
		size = defaultRecipePage
	}

	return checkRange(size, maxRecipePage, "The recipe page size")
}

func validateRecipeFilters(filters []RecipeFilter) error {
	for _, filter := range filters {
		if blank(filter.Group) || utf8.RuneCountInString(filter.Group) > maxFilterTextLength || len(filter.Values) == 0 {
			return invalidArgument("Each recipe filter needs a group name and a non-empty list of values.")
		}

		for _, value := range filter.Values {
			if err := checkText(value, "A recipe filter value", maxFilterTextLength); err != nil {
				return err
			}
		}
	}

	return nil
}

func (o RecipeSearchOptions) variables() *Object {
	size := o.Size
	if size == 0 {
		size = defaultRecipePage
	}

	variables := NewObject()

	if !blank(o.Query) {
		variables.Set("text", o.Query)
	}

	variables.Set("start", o.Start)
	variables.Set("size", size)

	if len(o.Filters) > 0 {
		filters := make([]any, 0, len(o.Filters))

		for _, filter := range o.Filters {
			values := make([]any, 0, len(filter.Values))
			for _, value := range filter.Values {
				values = append(values, value)
			}

			filters = append(filters, obj("group", filter.Group, "values", values))
		}

		variables.Set("filters", filters)
	}

	if o.Sort != "" {
		variables.Set("sortBy", string(o.Sort))
	}

	if o.Order != "" {
		variables.Set("sortOrder", string(o.Order))
	}

	return variables
}

// Recipes reads Allerhande recipes through AH's API. Results are AH's own JSON.
type Recipes struct {
	client *Client
}

// Search searches recipes and returns AH's search result: page (total, hasNextPage),
// correctedSearchTerm, filters and result, a list of recipe summaries. Every summary has an id, a
// title and a slug; the website page of a recipe is /allerhande/recept/R-R<id>/<slug>.
func (r Recipes) Search(ctx context.Context, options RecipeSearchOptions) (*Object, error) {
	if err := options.Validate(); err != nil {
		return nil, err
	}

	root, err := r.client.root(ctx, recipeSearchDocument, options.variables(), "recipeSearchV2")
	if err != nil {
		return nil, err
	}

	return asObject(root, false)
}

// Get returns a recipe with its ingredients, preparation steps, nutrition, times and servings. It
// accepts a recipe id such as "1303275" or a URL or path of the form
// https://www.ah.nl/allerhande/recept/R-R1303275/pasta-pesto. An unknown recipe gives
// ReasonNotFound.
func (r Recipes) Get(ctx context.Context, idOrURL string) (*Object, error) {
	id, err := recipeID(idOrURL)
	if err != nil {
		return nil, err
	}

	return r.client.lookup(ctx, recipeDetailDocument, obj("id", id), "recipe", "recipe")
}

func recipeID(idOrURL string) (int, error) {
	invalid := invalidArgument(recipeInputMessage)

	text := strings.TrimSpace(idOrURL)
	if text == "" || controlCharacters(text) {
		return 0, invalid
	}

	if recipeNumberPattern.MatchString(text) {
		return recipeNumber(text)
	}

	parsed, err := url.Parse(text)
	if err != nil || !ownRecipeHost(parsed) {
		return 0, invalid
	}

	match := recipeURLPattern.FindStringSubmatch(parsed.EscapedPath())
	if match == nil {
		return 0, invalid
	}

	return recipeNumber(match[1])
}

func recipeNumber(digits string) (int, error) {
	id, err := strconv.Atoi(digits)
	if err != nil {
		return 0, invalidArgument(recipeInputMessage)
	}

	if invalid := checkID(id, "Recipe IDs"); invalid != nil {
		return 0, invalid
	}

	return id, nil
}

// ownRecipeHost accepts a bare path or an http(s) URL on www.ah.nl or ah.nl without credentials or
// a port.
func ownRecipeHost(parsed *url.URL) bool {
	if parsed.User != nil || parsed.Port() != "" {
		return false
	}

	if parsed.Scheme == "" && parsed.Host == "" {
		return true
	}

	return (parsed.Scheme == schemeHTTPS || parsed.Scheme == "http") && (parsed.Hostname() == "www.ah.nl" || parsed.Hostname() == "ah.nl")
}

// Suggest returns recipe search suggestions for a text, as a list of strings.
func (r Recipes) Suggest(ctx context.Context, query string) ([]string, error) {
	if err := checkText(query, "The recipe query", maxQueryLength); err != nil {
		return nil, err
	}

	root, err := r.client.root(ctx, recipeSuggestionsDocument, obj("query", query), "recipeAutoSuggestions")
	if err != nil {
		return nil, err
	}

	list, ok := root.([]any)
	if !ok {
		return nil, malformed(false)
	}

	suggestions := make([]string, 0, len(list))

	for _, item := range list {
		text, err := requiredString(item)
		if err != nil {
			return nil, err
		}

		suggestions = append(suggestions, text)
	}

	return suggestions, nil
}

// Related returns recipes related to a recipe: a list of id and title.
func (r Recipes) Related(ctx context.Context, id int) ([]*Object, error) {
	if err := checkID(id, "Recipe IDs"); err != nil {
		return nil, err
	}

	root, err := r.client.root(ctx, recipeRelatedDocument, obj("recipeId", id), "recipesRelatedToRecipe")
	if err != nil {
		return nil, err
	}

	return asObjects(root)
}

// ForProduct returns recipes that use a product: a list of id and title.
func (r Recipes) ForProduct(ctx context.Context, productID int) ([]*Object, error) {
	if err := checkID(productID, "Product IDs"); err != nil {
		return nil, err
	}

	root, err := r.client.root(ctx, recipesForProductDocument, obj("productId", productID), "recipeSuggestionsForProductId")
	if err != nil {
		return nil, err
	}

	return asObjects(root)
}

// IngredientProducts maps the ingredients of a recipe to purchasable products, one entry per
// ingredient. The productSuggestion of an entry is null for pantry items. Servings scales the
// quantities; zero keeps the servings of the recipe. It never changes the basket.
func (r Recipes) IngredientProducts(ctx context.Context, id, servings int) ([]*Object, error) {
	if err := checkID(id, "Recipe IDs"); err != nil {
		return nil, err
	}

	options := obj("recipeId", id)

	if servings != 0 {
		if err := checkRange(servings, maxRecipeServings, "The number of servings"); err != nil {
			return nil, err
		}

		options.Set("numberOfServings", servings)
	}

	root, err := r.client.root(ctx, recipeShoppableDocument, obj("o", options), "recipeProductSuggestionsV2")
	if err != nil {
		return nil, err
	}

	return asObjects(root)
}
