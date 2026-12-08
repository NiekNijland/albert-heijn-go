package albertheijn

import (
	"context"
	"unicode/utf8"
)

const (
	maxReceiptLimit  = 100
	maxReceiptIDSize = 200
)

// Account reads the account data of the profile. It needs a connected profile.
type Account struct {
	client *Client
}

// Profile returns the member id and name.
func (a Account) Profile(ctx context.Context) (*Object, error) {
	data, err := a.client.query(ctx, "query SdkMember { member { id name { first last } } }", nil, true)
	if err != nil {
		return nil, err
	}

	return asObject(valueOf(data, "member"), false)
}

// Receipts returns a page of point-of-sale receipts with AH's amounts and field names.
func (a Account) Receipts(ctx context.Context, offset, limit int) ([]*Object, error) {
	if offset < 0 || limit < 1 || limit > maxReceiptLimit {
		return nil, invalidArgument("Use offset >= 0 and limit 1–100.")
	}

	data, err := a.client.query(ctx,
		"query SdkReceipts($offset: Int!, $limit: Int!) { posReceiptsPage(pagination: {offset: $offset, limit: $limit}) { posReceipts { id dateTime totalAmount { amount } } } }",
		obj("offset", offset, "limit", limit), true)
	if err != nil {
		return nil, err
	}

	page, err := asObject(valueOf(data, "posReceiptsPage"), false)
	if err != nil {
		return nil, err
	}

	return asObjects(valueOf(page, "posReceipts"))
}

// Receipt returns the products and discounts of one receipt id returned by Receipts.
func (a Account) Receipt(ctx context.Context, id string) (*Object, error) {
	if blank(id) || utf8.RuneCountInString(id) > maxReceiptIDSize {
		return nil, invalidArgument("Supply a receipt ID from receipts().")
	}

	data, err := a.client.query(ctx,
		"query SdkReceipt($id: String!) { posReceiptDetails(id: $id) { id products { id quantity name price { amount } amount { amount } } discounts { name amount { amount } } } }",
		obj("id", id), true)
	if err != nil {
		return nil, err
	}

	return asObject(valueOf(data, "posReceiptDetails"), false)
}

// ActiveOrder returns the summary of the active order.
func (a Account) ActiveOrder(ctx context.Context) (*Object, error) {
	return a.client.get(ctx, "/mobile-services/order/v1/summaries/active", obj("sortBy", "DEFAULT"), true)
}
