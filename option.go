package albertheijn

import "time"

type settings struct {
	config    Config
	transport Transport
	fetcher   WebsiteFetcher
	store     TokenStore
	clock     Clock
}

// Option configures New.
type Option func(*settings)

// WithConfig replaces the whole Config. Start from DefaultConfig.
func WithConfig(config Config) Option {
	return func(s *settings) { s.config = config }
}

// WithClientID sets the OAuth client id.
func WithClientID(clientID string) Option {
	return func(s *settings) { s.config.ClientID = clientID }
}

// WithUserAgent sets the User-Agent of the API requests.
func WithUserAgent(userAgent string) Option {
	return func(s *settings) { s.config.UserAgent = userAgent }
}

// WithTimeout sets the total request timeout.
func WithTimeout(timeout time.Duration) Option {
	return func(s *settings) { s.config.Timeout = timeout }
}

// WithConnectTimeout sets the connect timeout.
func WithConnectTimeout(timeout time.Duration) Option {
	return func(s *settings) { s.config.ConnectTimeout = timeout }
}

// WithReadAttempts sets the number of attempts of reads, clamped to 1 to 3.
func WithReadAttempts(attempts int) Option {
	return func(s *settings) { s.config.ReadAttempts = attempts }
}

// WithBaseURL sets the API base URL.
func WithBaseURL(baseURL string) Option {
	return func(s *settings) { s.config.BaseURL = baseURL }
}

// WithCurlBinary sets the curl-impersonate executable.
func WithCurlBinary(binary string) Option {
	return func(s *settings) { s.config.CurlBinary = binary }
}

// WithBrowserProfile sets the curl-impersonate browser profile.
func WithBrowserProfile(profile string) Option {
	return func(s *settings) { s.config.BrowserProfile = profile }
}

// WithProxy sets a proxy URL used for website requests only.
func WithProxy(proxyURL string) Option {
	return func(s *settings) { s.config.Proxy = proxyURL }
}

// WithTransport replaces the HTTP transport of the API requests.
func WithTransport(transport Transport) Option {
	return func(s *settings) { s.transport = transport }
}

// WithWebsiteFetcher replaces the fetcher of website pages.
func WithWebsiteFetcher(fetcher WebsiteFetcher) Option {
	return func(s *settings) { s.fetcher = fetcher }
}

// WithTokenStore replaces the token store, which is in memory by default.
func WithTokenStore(store TokenStore) Option {
	return func(s *settings) { s.store = store }
}

// WithClock replaces the clock.
func WithClock(clock Clock) Option {
	return func(s *settings) { s.clock = clock }
}
