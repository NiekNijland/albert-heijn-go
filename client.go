package albertheijn

// core holds what all clients derived from one New call share.
type core struct {
	cfg       Config
	transport Transport
	fetcher   WebsiteFetcher
	clock     Clock
	auth      *Auth
	cartLocks keyedLocks
}

// Client is the entry point to the AH API. It is bound to one profile and safe for concurrent
// use. ForProfile returns clients for other profiles that share the configuration, the token
// store and the locks.
type Client struct {
	core    *core
	profile string
}

// New validates the options and creates a Client for the anonymous profile.
func New(opts ...Option) (*Client, error) {
	chosen := settings{config: DefaultConfig()}

	for _, opt := range opts {
		opt(&chosen)
	}

	if err := chosen.config.Validate(); err != nil {
		return nil, err
	}

	if chosen.transport == nil {
		chosen.transport = NewHTTPTransport(chosen.config.Timeout, chosen.config.ConnectTimeout)
	}

	if chosen.fetcher == nil {
		chosen.fetcher = NewCurlFetcher(chosen.config)
	}

	if chosen.store == nil {
		chosen.store = NewMemoryStore()
	}

	if chosen.clock == nil {
		chosen.clock = SystemClock{}
	}

	shared := &core{
		cfg:       chosen.config,
		transport: chosen.transport,
		fetcher:   chosen.fetcher,
		clock:     chosen.clock,
	}
	shared.auth = &Auth{core: shared, store: chosen.store, lockWait: defaultLockWait}

	return &Client{core: shared, profile: AnonymousProfile}, nil
}

// ForProfile returns a separate client bound to a profile. It never changes another client.
func (c *Client) ForProfile(profile string) (*Client, error) {
	if err := ValidateProfile(profile); err != nil {
		return nil, err
	}

	return &Client{core: c.core, profile: profile}, nil
}

// Profile returns the profile this client is bound to.
func (c *Client) Profile() string {
	return c.profile
}

// Config returns the configuration of the client.
func (c *Client) Config() Config {
	return c.core.cfg
}

// Auth returns the token management shared by all profiles.
func (c *Client) Auth() *Auth {
	return c.core.auth
}

// Products returns the product catalogue.
func (c *Client) Products() Products {
	return Products{client: c}
}

// Basket returns the basket of the profile.
func (c *Client) Basket() Basket {
	return Basket{client: c}
}

// Favorites returns the favourite lists of the profile.
func (c *Client) Favorites() Favorites {
	return Favorites{client: c}
}

// Bonus returns the Bonus offers.
func (c *Client) Bonus() Bonus {
	return Bonus{client: c}
}

// Account returns the account data of the profile.
func (c *Client) Account() Account {
	return Account{client: c}
}

// Recipes returns the Allerhande recipes.
func (c *Client) Recipes() Recipes {
	return Recipes{client: c}
}

// Categories returns the product category tree.
func (c *Client) Categories() Categories {
	return Categories{client: c}
}

// Stores returns the store finder.
func (c *Client) Stores() Stores {
	return Stores{client: c}
}

// Delivery returns the read-only delivery availability.
func (c *Client) Delivery() Delivery {
	return Delivery{client: c}
}

// Search returns the search suggestions and the faceted product search.
func (c *Client) Search() Search {
	return Search{client: c}
}

// Website returns the best-effort reader of public www.ah.nl pages.
func (c *Client) Website() Website {
	return Website{client: c}
}
