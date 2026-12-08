package albertheijn

import (
	"context"
	"regexp"
	"slices"
	"strings"
)

var facetSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,99}$`)

const (
	defaultSearchProductsSize = 20
	maxSearchProductsSize     = 40
	facetBrand                = "product.brand.name"
	facetNutriScore           = "product.properties.nutri-score"
	facetDiet                 = "product.properties.dieet"
	facetBonus                = "bonus"
)

// SearchSort is a sort order of the faceted product search.
type SearchSort string

// The verified sort orders.
const (
	SearchSortRelevance SearchSort = "RELEVANCE"
	SearchSortPriceLow  SearchSort = "PRICE_LOW_HIGH"
)

// SearchProductsOptions describe a faceted product search. Different filters apply together.
type SearchProductsOptions struct {
	// Query is the search text, 1 to 200 characters.
	Query string
	// Sort is the sort order. Empty means SearchSortRelevance.
	Sort SearchSort
	// Page is the zero-based page.
	Page int
	// Size is the page size, 1 to 40. Zero means 20.
	Size int
	// Brands are brand slugs such as "old-amsterdam", as listed in the facets of a result.
	Brands []string
	// BonusOnly keeps only products on Bonus.
	BonusOnly bool
	// NutriScores are the wanted nutri-score letters, A to E.
	NutriScores []string
	// Diets are diet values as listed in the facets of a result.
	Diets []string
}

// Validate checks the options and returns an Error with ReasonInvalidArgument when one is invalid.
func (o SearchProductsOptions) Validate() error {
	if err := checkText(o.Query, "The search query", maxQueryLength); err != nil {
		return err
	}

	if err := checkOffset(o.Page, "The search page"); err != nil {
		return err
	}

	size := o.Size
	if size == 0 {
		size = defaultSearchProductsSize
	}

	if err := checkRange(size, maxSearchProductsSize, "The search page size"); err != nil {
		return err
	}

	if !slices.Contains([]SearchSort{"", SearchSortRelevance, SearchSortPriceLow}, o.Sort) {
		return invalidArgument("The search sort must be one of RELEVANCE, PRICE_LOW_HIGH.")
	}

	return o.validateFacets()
}

func (o SearchProductsOptions) validateFacets() error {
	for _, score := range o.NutriScores {
		if len(score) != 1 || strings.IndexByte("abcdeABCDE", score[0]) < 0 {
			return invalidArgument("Facet values must be lower-case slugs (nutri scores: a to e).")
		}
	}

	for _, value := range slices.Concat(o.Brands, o.Diets) {
		if !facetSlugPattern.MatchString(value) {
			return invalidArgument("Facet values must be lower-case slugs (nutri scores: a to e).")
		}
	}

	return nil
}

func facet(label string, values []string) *Object {
	list := make([]any, 0, len(values))
	for _, value := range values {
		list = append(list, value)
	}

	return obj("label", label, "values", obj("values", list))
}

func (o SearchProductsOptions) variables() *Object {
	size := o.Size
	if size == 0 {
		size = defaultSearchProductsSize
	}

	sort := o.Sort
	if sort == "" {
		sort = SearchSortRelevance
	}

	facets := []any{}

	if len(o.Brands) > 0 {
		facets = append(facets, facet(facetBrand, o.Brands))
	}

	if o.BonusOnly {
		facets = append(facets, obj("label", facetBonus, "values", obj("values", []any{true})))
	}

	if len(o.NutriScores) > 0 {
		scores := make([]string, 0, len(o.NutriScores))
		for _, score := range o.NutriScores {
			scores = append(scores, strings.ToLower(score))
		}

		facets = append(facets, facet(facetNutriScore, scores))
	}

	if len(o.Diets) > 0 {
		facets = append(facets, facet(facetDiet, o.Diets))
	}

	searchInput := obj("page", obj("number", o.Page, "size", size))
	if len(facets) > 0 {
		searchInput.Set("facets", facets)
	}

	return obj("input", obj("query", o.Query, "sortType", string(sort), "searchInput", searchInput))
}

// Search holds the search extras of AH's API: suggestions and the faceted product search.
type Search struct {
	client *Client
}

// Suggest returns search suggestions for products and recipes: sections with label, value, href,
// type, icon and nested suggestions. The hrefs are website paths and only useful as text.
func (s Search) Suggest(ctx context.Context, query string) ([]*Object, error) {
	if err := checkText(query, "The search query", maxQueryLength); err != nil {
		return nil, err
	}

	root, err := s.client.root(ctx, searchSuggestionsDocument, obj("query", query), "search")
	if err != nil {
		return nil, err
	}

	return asObjects(root)
}

// Products searches products with facets and returns AH's JSON: totalFound, searchId, products and
// the facets that are usable for the query. Products repeat across pages when AH promotes them.
func (s Search) Products(ctx context.Context, options SearchProductsOptions) (*Object, error) {
	if err := options.Validate(); err != nil {
		return nil, err
	}

	root, err := s.client.root(ctx, searchProductsDocument, options.variables(), "searchProducts")
	if err != nil {
		return nil, err
	}

	return asObject(root, false)
}
