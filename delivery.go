package albertheijn

import (
	"context"
	"regexp"
	"strconv"
)

const (
	countryNetherlands = "NLD"
	maxAddressText     = 100
	maxHouseNumber     = 99999
	maxHouseExtra      = 10
)

var countryCodePattern = regexp.MustCompile(`^[A-Z]{3}$`)

// DeliveryAddress is a Dutch address. The caller supplies it; the library never stores or logs it.
type DeliveryAddress struct {
	// PostalCode is a Dutch postal code such as 1506MA, with or without a space.
	PostalCode string
	// HouseNumber is the number of the house, 1 to 99999.
	HouseNumber int
	// HouseNumberExtra is the optional suffix, such as "A" or "bis", up to 10 characters.
	HouseNumberExtra string
	// Street and City are required by Slots. Address returns them for a postal code and house
	// number.
	Street string
	City   string
	// CountryCode is three upper-case letters. Empty means NLD.
	CountryCode string
}

// Validate checks the address for Slots, which needs a street and a city, and returns an Error with
// ReasonInvalidArgument when it is invalid.
func (a DeliveryAddress) Validate() error {
	if err := a.validateLocation(); err != nil {
		return err
	}

	if err := checkText(a.Street, "The street", maxAddressText); err != nil {
		return err
	}

	if err := checkText(a.City, "The city", maxAddressText); err != nil {
		return err
	}

	return a.validateCountry()
}

// validateLocation checks the parts that an address search needs: postal code, house number and
// the optional addition.
func (a DeliveryAddress) validateLocation() error {
	if _, err := checkPostalCode(a.PostalCode); err != nil {
		return err
	}

	if err := checkRange(a.HouseNumber, maxHouseNumber, "The house number"); err != nil {
		return err
	}

	if a.HouseNumberExtra != "" {
		if err := checkText(a.HouseNumberExtra, "The house number addition", maxHouseExtra); err != nil {
			return err
		}
	}

	return nil
}

func (a DeliveryAddress) validateCountry() error {
	if a.CountryCode != "" && !countryCodePattern.MatchString(a.CountryCode) {
		return invalidArgument("The country code must be three upper-case letters such as NLD.")
	}

	return nil
}

func (a DeliveryAddress) country() string {
	if a.CountryCode == "" {
		return countryNetherlands
	}

	return a.CountryCode
}

// searchInput is the AddressPartialInput of an address search.
func (a DeliveryAddress) searchInput() *Object {
	input := a.inputUntilExtra()
	input.Set("countryCode", countryNetherlands)

	return input
}

// slotsInput is the MemberAddressInput of a slots request.
func (a DeliveryAddress) slotsInput() *Object {
	input := a.inputUntilExtra()
	input.Set("city", a.City)
	input.Set("street", a.Street)
	input.Set("countryCode", a.country())

	return input
}

func (a DeliveryAddress) inputUntilExtra() *Object {
	code, _ := checkPostalCode(a.PostalCode)
	input := obj("postalCode", code, "houseNumber", a.HouseNumber)

	if a.HouseNumberExtra != "" {
		input.Set("houseNumberExtra", a.HouseNumberExtra)
	}

	return input
}

// DeliveryAddressFrom reads the completed address of a valid Address result, so that it can be
// passed to Slots.
func DeliveryAddressFrom(result *Object) (DeliveryAddress, error) {
	node, ok := valueOf(result, "address").(*Object)
	if valid, isBool := valueOf(result, "isValid").(bool); !isBool || !valid || !ok {
		return DeliveryAddress{}, invalidArgument("The address search result does not contain a valid address.")
	}

	incomplete := invalidArgument("The address search result is incomplete.")

	postalCode, okPostal := valueOf(node, "postalCode").(string)
	street, okStreet := valueOf(node, "street").(string)
	city, okCity := valueOf(node, "city").(string)
	houseNumber, okNumber := houseNumberOf(valueOf(node, "houseNumber"))

	extra, okExtra := nullableString(valueOf(node, "houseNumberExtra"))
	if !okPostal || !okStreet || !okCity || !okNumber || !okExtra {
		return DeliveryAddress{}, incomplete
	}

	address := DeliveryAddress{
		PostalCode:       postalCode,
		HouseNumber:      houseNumber,
		HouseNumberExtra: extra,
		Street:           street,
		City:             city,
	}

	if country, isString := valueOf(node, "countryCode").(string); isString {
		address.CountryCode = country
	}

	if err := address.Validate(); err != nil {
		return DeliveryAddress{}, err
	}

	return address, nil
}

// houseNumberOf accepts a JSON integer or a string of digits.
func houseNumberOf(value any) (int, bool) {
	switch number := value.(type) {
	case int64:
		return int(number), true
	case int:
		return number, true
	case string:
		parsed, err := strconv.Atoi(number)

		return parsed, err == nil && number != "" && number[0] != '+' && number[0] != '-'
	default:
		return 0, false
	}
}

// nullableString returns the string of a value that may be null; ok is false for other types.
func nullableString(value any) (string, bool) {
	if value == nil {
		return "", true
	}

	text, ok := value.(string)

	return text, ok
}

// Delivery reads delivery availability. It is read-only: it never books a slot.
type Delivery struct {
	client *Client
}

// Address completes the street and city of a postal code and house number and says whether AH
// delivers there: isComplete, isValid, isDeliveryAvailable and address.
func (d Delivery) Address(ctx context.Context, postalCode string, houseNumber int, suffix string) (*Object, error) {
	address := DeliveryAddress{PostalCode: postalCode, HouseNumber: houseNumber, HouseNumberExtra: suffix}
	if err := address.validateLocation(); err != nil {
		return nil, err
	}

	root, err := d.client.root(ctx, addressSearchDocument, obj("a", address.searchInput()), "addressSearch")
	if err != nil {
		return nil, err
	}

	return asObject(root, false)
}

// Slots returns the delivery slots per day for an address, read-only: a list of days with their
// slots and service charges. Timestamps are UTC.
func (d Delivery) Slots(ctx context.Context, address DeliveryAddress) ([]*Object, error) {
	if err := address.Validate(); err != nil {
		return nil, err
	}

	root, err := d.client.root(ctx, deliverySlotsDocument, obj("a", address.slotsInput()), "orderDeliverySlots")
	if err != nil {
		return nil, err
	}

	return asObjects(root)
}
