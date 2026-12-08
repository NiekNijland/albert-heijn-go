package albertheijn

import (
	"context"
	"strings"
	"unicode/utf8"
)

const (
	favoriteFields    = "id description totalSize items { id productId quantity }"
	maxFavoriteName   = 100
	maxFavoriteIDSize = 100
	maxRemoveItems    = 50
)

// Favorites reads and changes the favourite lists of the profile. It needs a connected profile.
// Changes are never retried.
type Favorites struct {
	client *Client
}

// All returns every favourite list.
func (f Favorites) All(ctx context.Context) ([]*Object, error) {
	data, err := f.client.query(ctx,
		"query SdkFavoriteLists($ids: [String!]!) { favoriteListV2(ids: $ids) { "+favoriteFields+" } }",
		obj("ids", []any{}), true)
	if err != nil {
		return nil, err
	}

	return asObjects(valueOf(data, "favoriteListV2"))
}

// Get returns one favourite list, or ReasonNotFound when AH does not return it.
func (f Favorites) Get(ctx context.Context, id string) (*Object, error) {
	listID, err := favoriteID(id)
	if err != nil {
		return nil, err
	}

	data, err := f.client.query(ctx,
		"query SdkFavoriteList($ids: [String!]!) { favoriteListV2(ids: $ids) { "+favoriteFields+" } }",
		obj("ids", []any{listID}), true)
	if err != nil {
		return nil, err
	}

	lists, err := asObjects(valueOf(data, "favoriteListV2"))
	if err != nil {
		return nil, err
	}

	if len(lists) == 0 {
		return nil, &Error{Reason: ReasonNotFound, Message: "AH did not return the requested favorite list."}
	}

	return lists[0], nil
}

// Create creates a list with a name of 1 to 100 characters and returns it.
func (f Favorites) Create(ctx context.Context, name string) (*Object, error) {
	if blank(name) || utf8.RuneCountInString(name) > maxFavoriteName {
		return nil, invalidArgument("A list name must contain 1–100 characters.")
	}

	data, err := f.client.mutation(ctx,
		"mutation SdkFavoriteCreate($name: String!) { favoriteListAddV2(description: $name) { status errorMessage result { "+favoriteFields+" } } }",
		obj("name", name))
	if err != nil {
		return nil, err
	}

	result, err := confirmed(data, "favoriteListAddV2")
	if err != nil {
		return nil, err
	}

	return asObject(valueOf(result, "result"), true)
}

// AddProduct adds a product to a list.
func (f Favorites) AddProduct(ctx context.Context, listID string, productID, quantity int) error {
	if productID < 1 || quantity < 1 || quantity > maxQuantity {
		return invalidArgument("Use a positive product ID and quantity 1–99.")
	}

	id, err := favoriteID(listID)
	if err != nil {
		return err
	}

	data, err := f.client.mutation(ctx,
		"mutation SdkFavoriteAdd($id: String!, $products: [FavoriteListProductMutation!]!) { favoriteListProductsAddV2(id: $id, products: $products) { status errorMessage } }",
		obj("id", id, "products", []any{obj("productId", productID, "quantity", quantity)}))
	if err != nil {
		return err
	}

	_, err = confirmed(data, "favoriteListProductsAddV2")

	return err
}

// RemoveItems removes 1 to 50 items from a list. It takes the list item ids returned by Get, not
// product ids.
func (f Favorites) RemoveItems(ctx context.Context, listID string, itemIDs []string) error {
	if len(itemIDs) == 0 || len(itemIDs) > maxRemoveItems {
		return invalidArgument("Supply 1–50 list item IDs.")
	}

	id, err := favoriteID(listID)
	if err != nil {
		return err
	}

	items := make([]any, 0, len(itemIDs))

	for _, itemID := range itemIDs {
		item, err := favoriteID(itemID)
		if err != nil {
			return err
		}

		items = append(items, item)
	}

	data, err := f.client.mutation(ctx,
		"mutation SdkFavoriteRemove($id: String!, $items: [String!]!) { favoriteListProductsDeleteV2(id: $id, itemIds: $items) { status errorMessage } }",
		obj("id", id, "items", items))
	if err != nil {
		return err
	}

	_, err = confirmed(data, "favoriteListProductsDeleteV2")

	return err
}

// favoriteID validates a list or item id (1 to 100 letters, digits or hyphens) and upper-cases it.
func favoriteID(id string) (string, error) {
	if id == "" || len(id) > maxFavoriteIDSize {
		return "", invalidArgument("Invalid favorite list or item ID.")
	}

	for index := range len(id) {
		char := id[index]
		if !isAlphanumeric(char) && char != '-' {
			return "", invalidArgument("Invalid favorite list or item ID.")
		}
	}

	return strings.ToUpper(id), nil
}

func confirmed(data *Object, operation string) (*Object, error) {
	result, err := asObject(valueOf(data, operation), true)
	if err != nil {
		return nil, err
	}

	if status, _ := valueOf(result, "status").(string); status != "SUCCESS" {
		return nil, &Error{
			Reason:         ReasonMutationRejected,
			Message:        "AH did not confirm the favorite-list change. Read the list before retrying.",
			OutcomeUnknown: true,
		}
	}

	return result, nil
}
