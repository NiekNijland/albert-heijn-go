package albertheijn

import (
	"context"
	"regexp"
)

const (
	maxPathProducts = 20
	maxSlugLength   = 100
)

var taxonomySlugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// Categories reads the product category tree, readable without an account.
type Categories struct {
	client *Client
}

// TopLevel returns the top-level categories: a list of id, name and slug.
func (c Categories) TopLevel(ctx context.Context) ([]*Object, error) {
	root, err := c.client.root(ctx, topLevelTaxonomiesDocument, nil, "productTopLevelTaxonomies")
	if err != nil {
		return nil, err
	}

	return asObjects(root)
}

// Tree returns a category with its whole subtree as AH's flat list: the requested node first, then
// every descendant at all depths. The parents and children of a node are lists of ids, and some
// child ids are not in the list.
func (c Categories) Tree(ctx context.Context, id int) ([]*Object, error) {
	if err := checkID(id, "Category IDs"); err != nil {
		return nil, err
	}

	root, err := c.client.root(ctx, taxonomyByIDDocument, obj("id", id), "productTaxonomyById")
	if err != nil {
		return nil, err
	}

	return asObjects(root)
}

// ByName is Tree for a category slug such as "kaas".
func (c Categories) ByName(ctx context.Context, slug string) ([]*Object, error) {
	if !taxonomySlugPattern.MatchString(slug) || len(slug) > maxSlugLength {
		return nil, invalidArgument("A category slug is lower-case letters and digits separated by \"-\".")
	}

	root, err := c.client.root(ctx, taxonomyByNameDocument, obj("slug", slug), "productTaxonomyByName")
	if err != nil {
		return nil, err
	}

	return asObjects(root)
}

// Path returns the breadcrumbs of 1 to 20 products as one flat list of id, name, slugifiedName and
// active. AH gives no product id per entry, so ask for one product at a time to tell them apart.
// Duplicate ids are sent once.
func (c Categories) Path(ctx context.Context, productIDs []int) ([]*Object, error) {
	distinct, invalid := checkIDs(productIDs, "product IDs", maxPathProducts)
	if invalid != nil {
		return nil, invalid
	}

	ids := make([]any, 0, len(distinct))
	for _, id := range distinct {
		ids = append(ids, id)
	}

	root, err := c.client.root(ctx, taxonomyPathDocument, obj("productIds", ids), "productTaxonomyPath")
	if err != nil {
		return nil, err
	}

	return asObjects(root)
}

// Products lists the products of a category through the product search. The query of the options
// may be empty. The category of the options is replaced by id.
func (c Categories) Products(ctx context.Context, id int, options SearchOptions) (ProductPage, error) {
	if err := checkID(id, "Category IDs"); err != nil {
		return ProductPage{}, err
	}

	options.TaxonomyID = id

	return c.client.Products().Search(ctx, options)
}
