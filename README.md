# Albert Heijn Go

[![CI](https://github.com/NiekNijland/albert-heijn-go/actions/workflows/ci.yml/badge.svg)](https://github.com/NiekNijland/albert-heijn-go/actions/workflows/ci.yml)

Unofficial Go client for Albert Heijn's mobile API (`https://api.ah.nl`), with a best-effort reader for the public website `www.ah.nl`. It is the Go member of three packages that share one behaviour (PHP, Go and Rust): field names, error reasons, validation bounds and the `golden/` files are identical, idioms differ.

This project is unofficial and is not affiliated with, endorsed by or sponsored by Albert Heijn or Ahold Delhaize. It talks to undocumented endpoints that can change or disappear without notice. Use it for personal projects and respect AH's terms and rate limits.

## Installation

```bash
go get github.com/NiekNijland/albert-heijn-go
```

The module needs Go 1.24 or newer and has no dependencies outside the standard library. The website reader needs the external `curl-impersonate` binary, and only that part.

## Quick start

```go
package main

import (
	"context"
	"fmt"
	"log"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
)

func main() {
	client, err := albertheijn.New()
	if err != nil {
		log.Fatal(err)
	}

	ctx := context.Background()

	page, err := client.Products().Search(ctx, albertheijn.SearchOptions{Query: "melk", Size: 5})
	if err != nil {
		log.Fatal(err)
	}

	for _, product := range page.Products {
		if product.PriceCents != nil {
			fmt.Printf("%s: %.2f EUR\n", product.Title, float64(*product.PriceCents)/100)
		}
	}

	avocado, err := client.Products().Get(ctx, 129400) // includes trade item data
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(avocado.Title, avocado.TradeItem != nil)
}
```

Public reads work anonymously. Account operations need a connected profile, see [Login flow](docs/login-flow.md).

## What it can do

| Accessor | Methods | Account |
|---|---|---|
| `Products()` | `Search`, `Get` (with trade item data), `TradeItem`, `Many` (one request), `Iterate`, `CrossSells`, `Alternatives`, `OtherSorts`, `ConvertID` | no |
| `Recipes()` | `Search`, `Get` (id or URL), `Suggest`, `Related`, `ForProduct`, `IngredientProducts` | no |
| `Categories()` | `TopLevel`, `Tree`, `ByName`, `Path`, `Products` | no |
| `Bonus()` | `Periods`, `Section`, `Promotions` (week, spotlight or a group with products), `Categories` | no |
| `Stores()` | `Search` (postal code or location), `Get`, `SuggestLocations` | no |
| `Delivery()` | `Address`, `Slots` (read-only, never books a slot) | no |
| `Search()` | `Suggest`, `Products` (facets: brand, bonus, nutri-score, diet) | no |
| `Basket()` | `Get`, `Add`, `SetQuantity`, `Remove`, `AddMany`, `AddChecked`, `SetQuantityChecked` | yes |
| `Favorites()` | `All`, `Get`, `Create`, `AddProduct`, `RemoveItems` | yes |
| `Account()` | `Profile`, `Receipts`, `Receipt`, `ActiveOrder` | yes |
| `Website()` | `Page` (best effort, see below) | no |

Products are typed (`Product`, prices in integer cents). Everything else is AH's own JSON in an ordered `Object`, with AH's field names and key order, so nothing is renamed or lost.

It writes only to the basket and to favourite lists. There is no checkout, payment, order placement, delivery slot booking, arbitrary GraphQL operation or arbitrary URL fetch. `AddChecked` and `SetQuantityChecked` refuse to change a basket that is linked to an order.

## The website reader is best effort

`Website().Page` reads public pages on `www.ah.nl` through `curl-impersonate`. AH currently blocks most of these pages for automated clients (category and Allerhande pages answer HTTP 403, only `/bonus` was reachable when this was written), and the page markup can change without notice. The API accessors above replace what the website reader used to be needed for: prefer them.

## Documentation

- **[Introduction](docs/introduction.md)**: scope and the deviations from the shared specification
- **[Installation and setup](docs/installation-and-setup.md)**: options, token stores, the website reader
- **[Usage](docs/usage.md)**: every accessor, data types, errors
- **[Login flow](docs/login-flow.md)**: connecting an account without a password
- **[Resilience](docs/resilience.md)**: retries, `Retry-After`, writes that are never replayed
- **[Testing](docs/testing.md)**: the `albertheijntest` fakes, golden files, live tests

## Quality

`scripts/check.sh` runs the formatting, vet, lint, build, race tests, vulnerability and typo gates; `FULL=1` adds the 85% coverage floor. Fuzz targets cover the page parser, the JSON decoder and the `Retry-After` parser. Live tests are opt-in behind the `live` build tag.

## License

MIT, see [LICENSE.md](LICENSE.md).
