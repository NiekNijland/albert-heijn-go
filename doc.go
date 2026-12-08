// Package albertheijn is an unofficial client for Albert Heijn's mobile API (https://api.ah.nl)
// and a best-effort reader of the public website. It is not affiliated with Albert Heijn.
//
// It reads the product catalogue (search, details with trade item data, batch lookup, lazy
// pagination), categories, recipes, Bonus promotions, stores, delivery availability and search
// suggestions without an account. For a connected account it reads the basket, favourite lists,
// receipts, the member profile and the active order, and it writes to the basket and to favourite
// lists only. There is no checkout, payment, order placement, slot booking, arbitrary GraphQL
// operation or arbitrary URL fetch.
//
// Accounts connect without a password: the one-time code of the AH app login flow is exchanged for
// rotating refresh tokens per named profile, see Auth. Reads retry in a bounded way, writes are
// never replayed, and an Error reports whether the outcome of a failed write is unknown.
//
// Everything that touches the outside world (Transport, WebsiteFetcher, TokenStore, Clock) is
// injectable, and the albertheijntest package ships fakes and factories so tests never need the
// network. Every method takes a context first.
//
// The website reader (Website, ParsePage) is best effort: AH blocks most www.ah.nl pages for
// automated clients, so prefer the API accessors.
package albertheijn
