package albertheijn

import (
	"context"
	"strconv"
)

const (
	basketFields = "summary { orderId state quantity price { totalPrice { amount } discount { amount } } } itemsInList { id quantity } itemsInOrder { id quantity isClosed }"

	maxQuantity       = 99
	maxBasketItems    = 50
	orderProtectedMsg = "This basket is linked to an order or its separate shopping-list context could not be established. Cart changes are blocked."
)

// BasketItem is a product and quantity of a basket change.
type BasketItem struct {
	ID       int
	Quantity int
}

// Basket reads and changes the basket of the profile. It needs a connected profile. Changes are
// never retried: if a change fails with an unknown outcome, read the basket before trying again.
type Basket struct {
	client *Client
}

// Get returns the basket with AH's field names.
func (b Basket) Get(ctx context.Context) (*Object, error) {
	data, err := b.client.query(ctx, "query SdkBasket { basket { "+basketFields+" } }", nil, true)
	if err != nil {
		return nil, err
	}

	return asObject(valueOf(data, "basket"), false)
}

// Add increments the quantity of a product.
func (b Basket) Add(ctx context.Context, productID, quantity int) (*Object, error) {
	if err := validateBasketItem(productID, quantity, 1); err != nil {
		return nil, err
	}

	return b.change(ctx, "basketItemsAdd", "BasketMutation", []any{basketItem(productID, quantity)})
}

// SetQuantity sets the absolute quantity of a product; zero removes it.
func (b Basket) SetQuantity(ctx context.Context, productID, quantity int) (*Object, error) {
	if err := validateBasketItem(productID, quantity, 0); err != nil {
		return nil, err
	}

	if quantity == 0 {
		return b.Remove(ctx, productID)
	}

	return b.change(ctx, "basketItemsUpdate", "BasketMutation", []any{basketItem(productID, quantity)})
}

// Remove removes a product from the basket.
func (b Basket) Remove(ctx context.Context, productID int) (*Object, error) {
	if err := validateBasketItem(productID, 0, 0); err != nil {
		return nil, err
	}

	return b.change(ctx, "basketItemsDelete", "BasketDelete", []any{obj("id", productID, "description", nil)})
}

// AddMany increments the quantities of 1 to 50 distinct products in one change.
func (b Basket) AddMany(ctx context.Context, items []BasketItem) (*Object, error) {
	if len(items) == 0 || len(items) > maxBasketItems {
		return nil, invalidArgument("Supply between 1 and 50 basket items.")
	}

	seen := make(map[int]struct{}, len(items))
	payload := make([]any, 0, len(items))

	for _, item := range items {
		if err := validateBasketItem(item.ID, item.Quantity, 1); err != nil {
			return nil, err
		}

		if _, duplicate := seen[item.ID]; duplicate {
			return nil, invalidArgument("Duplicate product IDs are not allowed in one basket operation.")
		}

		seen[item.ID] = struct{}{}
		payload = append(payload, basketItem(item.ID, item.Quantity))
	}

	return b.change(ctx, "basketItemsAdd", "BasketMutation", payload)
}

// AddChecked is Add behind the order protection precheck: it reads the basket first and fails with
// ReasonOrderProtected when the basket is linked to an order or its list context cannot be
// established. The precheck and the change are serialised per client and profile inside the
// process. It is a precheck, not an atomic guarantee: another process or the AH app can still
// change the basket between the read and the write.
func (b Basket) AddChecked(ctx context.Context, productID, quantity int) (*Object, error) {
	if err := validateBasketItem(productID, quantity, 1); err != nil {
		return nil, err
	}

	return b.checked(ctx, func() (*Object, error) { return b.Add(ctx, productID, quantity) })
}

// SetQuantityChecked is SetQuantity behind the order protection precheck, see AddChecked.
func (b Basket) SetQuantityChecked(ctx context.Context, productID, quantity int) (*Object, error) {
	if err := validateBasketItem(productID, quantity, 0); err != nil {
		return nil, err
	}

	return b.checked(ctx, func() (*Object, error) { return b.SetQuantity(ctx, productID, quantity) })
}

func (b Basket) checked(ctx context.Context, change func() (*Object, error)) (*Object, error) {
	if err := ctx.Err(); err != nil {
		return nil, cancelled(ctx, err, false)
	}

	release, locked := b.client.core.cartLocks.tryLock(b.client.profile)
	if !locked {
		return nil, &Error{Reason: ReasonTokenBusy, Message: "Another cart operation is running. Read the basket before retrying."}
	}

	defer release()

	basket, err := b.Get(ctx)
	if err != nil {
		return nil, err
	}

	if err := AssertNoOrderContext(basket); err != nil {
		return nil, err
	}

	return change()
}

// AssertNoOrderContext is the pure order protection check on a basket returned by Basket.Get. It
// requires summary.orderId and summary.state to be present and null and itemsInOrder to be null or
// empty, and returns an Error with ReasonOrderProtected otherwise. A basket of the wrong shape,
// including a missing itemsInOrder key, gives ReasonInvalidResponse.
func AssertNoOrderContext(basket *Object) error {
	summary, err := asObject(valueOf(basket, "summary"), false)
	if err != nil {
		return err
	}

	protected := &Error{Reason: ReasonOrderProtected, Message: orderProtectedMsg}

	for _, key := range []string{"orderId", "state"} {
		value, present := summary.Get(key)
		if !present || value != nil {
			return protected
		}
	}

	items, present := basket.Get("itemsInOrder")
	if !present {
		return malformed(false)
	}

	if items == nil {
		return nil
	}

	list, err := asObjects(items)
	if err != nil {
		return err
	}

	if len(list) > 0 {
		return protected
	}

	return nil
}

func basketItem(id, quantity int) *Object {
	return obj("id", id, "quantity", quantity, "description", nil)
}

func (b Basket) change(ctx context.Context, operation, inputType string, items []any) (*Object, error) {
	query := "mutation SdkBasketChange($items: [" + inputType + "!]!) { " + operation + "(items: $items) { status errorMessage result { " + basketFields + " } } }"

	data, err := b.client.mutation(ctx, query, obj("items", items))
	if err != nil {
		return nil, err
	}

	result, err := asObject(valueOf(data, operation), true)
	if err != nil {
		return nil, err
	}

	if status, _ := valueOf(result, "status").(string); status != "SUCCESS" {
		return nil, &Error{
			Reason:         ReasonMutationRejected,
			Message:        "AH did not confirm the basket change. Read the basket before trying again.",
			OutcomeUnknown: true,
		}
	}

	return asObject(valueOf(result, "result"), true)
}

func validateBasketItem(id, quantity, minimum int) error {
	if id < 1 || quantity < minimum || quantity > maxQuantity {
		return invalidArgument("Use a positive product ID and quantity " + strconv.Itoa(minimum) + "–99.")
	}

	return nil
}
