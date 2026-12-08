package albertheijn

import (
	"context"
	"math"
)

const (
	defaultStoreLimit = 10
	maxStoreLimit     = 50
	maxLocationText   = 100
	maxLatitude       = 90
	maxLongitude      = 180
)

// Location is a point on the map in degrees.
type Location struct {
	Latitude  float64
	Longitude float64
}

func (l Location) valid() bool {
	return !math.IsNaN(l.Latitude) && !math.IsNaN(l.Longitude) &&
		math.Abs(l.Latitude) <= maxLatitude && math.Abs(l.Longitude) <= maxLongitude
}

// StoreQuery finds stores by postal code or by location. AH ranks all stores by distance, so the
// result is a ranking and not a radius.
type StoreQuery struct {
	// PostalCode is a Dutch postal code such as 1012JS, with or without a space.
	PostalCode string
	// Location is an alternative to PostalCode.
	Location *Location
	// Limit is the number of stores, 1 to 50. Zero means 10.
	Limit int
	// Start is the offset of the first store.
	Start int
}

// Validate checks the query and returns an Error with ReasonInvalidArgument when it is invalid.
func (q StoreQuery) Validate() error {
	if (q.PostalCode == "") == (q.Location == nil) {
		return invalidArgument("Search stores by a postal code or by a latitude and longitude, not both and not neither.")
	}

	if q.Location != nil && !q.Location.valid() {
		return invalidArgument("Supply a latitude between -90 and 90 and a longitude between -180 and 180.")
	}

	if q.PostalCode != "" {
		if _, err := checkPostalCode(q.PostalCode); err != nil {
			return err
		}
	}

	limit := q.Limit
	if limit == 0 {
		limit = defaultStoreLimit
	}

	if err := checkRange(limit, maxStoreLimit, "The store limit"); err != nil {
		return err
	}

	return checkOffset(q.Start, "The store start offset")
}

func (q StoreQuery) variables() *Object {
	filter := NewObject()

	if q.PostalCode != "" {
		code, _ := checkPostalCode(q.PostalCode)

		filter.Set("postalCode", code)
	} else {
		filter.Set("location", obj("latitude", q.Location.Latitude, "longitude", q.Location.Longitude))
	}

	limit := q.Limit
	if limit == 0 {
		limit = defaultStoreLimit
	}

	return obj("f", filter, "l", limit, "s", q.Start)
}

// Stores finds AH stores, readable without an account.
type Stores struct {
	client *Client
}

// Search returns AH's store search: pageInfo, result (stores with address, location, services and
// opening hours for two weeks, nearest first) and aggregation.
func (s Stores) Search(ctx context.Context, query StoreQuery) (*Object, error) {
	if err := query.Validate(); err != nil {
		return nil, err
	}

	root, err := s.client.root(ctx, storesSearchDocument, query.variables(), "storesSearch")
	if err != nil {
		return nil, err
	}

	return asObject(root, false)
}

// Get returns one store. An unknown store gives ReasonNotFound.
func (s Stores) Get(ctx context.Context, id int) (*Object, error) {
	if err := checkID(id, "Store IDs"); err != nil {
		return nil, err
	}

	return s.client.lookup(ctx, storeDocument, obj("id", id), "storesInformation", "store")
}

// SuggestLocations turns a place name into coordinates: a list of description, match and
// geoLocation, usable as the Location of a StoreQuery.
func (s Stores) SuggestLocations(ctx context.Context, text string) ([]*Object, error) {
	if err := checkText(text, "The place name", maxLocationText); err != nil {
		return nil, err
	}

	root, err := s.client.root(ctx, storeLocationsDocument, obj("search", text), "storesGeoLocationSuggestions")
	if err != nil {
		return nil, err
	}

	return objectsOrEmpty(root)
}
