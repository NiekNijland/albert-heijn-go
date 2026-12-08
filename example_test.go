package albertheijn_test

import (
	"context"
	"errors"
	"fmt"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
	"github.com/NiekNijland/albert-heijn-go/albertheijntest"
)

func ExampleNew() {
	client, err := albertheijn.New(albertheijn.WithReadAttempts(3))
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(client.Config().ReadAttempts, client.Profile())
	// Output: 3 anonymous
}

func ExampleProducts_Search() {
	client, transport := exampleClient()
	transport.PushJSON(200, albertheijntest.TokenJSON("anonymous-token", "", 7200))
	transport.PushJSON(200, albertheijntest.SearchJSON(0, 30, 1, 1, albertheijntest.ProductCardJSON(129400, "AH Avocado eetrijp", 3.19, false)))

	page, err := client.Products().Search(context.Background(), albertheijn.SearchOptions{Query: "avocado"})
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(page.Products[0].Title, *page.Products[0].PriceCents)
	// Output: AH Avocado eetrijp 319
}

func ExampleProducts_Get_notFound() {
	client, transport := exampleClient()
	transport.PushJSON(200, albertheijntest.TokenJSON("anonymous-token", "", 7200))
	transport.PushJSON(200, albertheijntest.LookupMissingJSON("product"))

	_, err := client.Products().Get(context.Background(), 1)

	reason, _ := albertheijn.ReasonOf(err)

	fmt.Println(reason)
	// Output: not_found
}

func ExampleProducts_Iterate() {
	client, transport := exampleClient()
	transport.PushJSON(200, albertheijntest.TokenJSON("anonymous-token", "", 7200))
	transport.PushJSON(200, albertheijntest.SearchJSON(0, 30, 2, 1,
		albertheijntest.ProductCardJSON(1, "Melk", 1.29, false),
		albertheijntest.ProductCardJSON(2, "Kaas", 3.5, true)))

	for product, err := range client.Products().Iterate(context.Background(), albertheijn.SearchOptions{Query: "x"}, albertheijn.IterateOptions{BonusOnly: true}) {
		if err != nil {
			fmt.Println(err)

			return
		}

		fmt.Println(product.Title)
	}
	// Output: Kaas
}

func ExampleAssertNoOrderContext() {
	basket, _ := albertheijn.ParseJSON([]byte(albertheijntest.BasketJSON(`"ORDER-1"`, `"OPEN"`, `[]`, `null`)))
	object, _ := basket.(*albertheijn.Object)

	err := albertheijn.AssertNoOrderContext(object)

	reason, _ := albertheijn.ReasonOf(err)

	fmt.Println(reason)
	// Output: order_protected
}

func ExampleError() {
	client, transport := exampleClient()
	transport.PushJSON(200, albertheijntest.TokenJSON("anonymous-token", "", 7200))
	transport.PushJSON(429, `{}`)
	transport.PushJSON(429, `{}`)

	_, err := client.Bonus().Periods(context.Background())

	var apiErr *albertheijn.Error
	if errors.As(err, &apiErr) {
		fmt.Println(apiErr.Reason, apiErr.Status, apiErr.OutcomeUnknown, errors.Is(err, albertheijn.ErrRateLimited))
	}
	// Output: rate_limited 429 false true
}

// exampleClient builds a client on the fakes of albertheijntest without a testing.T.
func exampleClient() (*albertheijn.Client, *albertheijntest.FakeTransport) {
	transport := albertheijntest.NewFakeTransport()

	client, err := albertheijn.New(
		albertheijn.WithTransport(transport),
		albertheijn.WithClock(albertheijntest.NewFakeClock()),
	)
	if err != nil {
		panic(err)
	}

	return client, transport
}
