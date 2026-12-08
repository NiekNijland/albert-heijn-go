package albertheijn

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Defaults of the configuration.
const (
	DefaultClientID       = "appie-ios"
	DefaultUserAgent      = "Appie/9.28"
	DefaultBaseURL        = "https://api.ah.nl"
	DefaultCurlBinary     = "curl-impersonate"
	DefaultBrowserProfile = "chrome142"
	DefaultTimeout        = 20 * time.Second
	DefaultConnectTimeout = 5 * time.Second
	DefaultReadAttempts   = 2

	schemeHTTPS     = "https"
	minReadAttempts = 1
	maxReadAttempts = 3
)

// Config holds the options of a Client. Override the defaults with the With options of New.
type Config struct {
	// ClientID is the OAuth client id sent to the token endpoints and used in the login URL and the
	// token file names.
	ClientID string
	// UserAgent is the User-Agent of the API requests.
	UserAgent string
	// Timeout is the total timeout of one request, including the website fetcher process.
	Timeout time.Duration
	// ConnectTimeout is the connect timeout of one request.
	ConnectTimeout time.Duration
	// ReadAttempts is the number of attempts of a read, clamped to 1 to 3. Writes always make one.
	ReadAttempts int
	// BaseURL is the API base URL, overridable for tests.
	BaseURL string
	// CurlBinary is the curl-impersonate executable used for website pages.
	CurlBinary string
	// BrowserProfile is the curl-impersonate browser profile.
	BrowserProfile string
	// Proxy is an optional proxy URL for website requests only. It can carry credentials.
	Proxy string
}

// DefaultConfig returns the default options.
func DefaultConfig() Config {
	return Config{
		ClientID:       DefaultClientID,
		UserAgent:      DefaultUserAgent,
		Timeout:        DefaultTimeout,
		ConnectTimeout: DefaultConnectTimeout,
		ReadAttempts:   DefaultReadAttempts,
		BaseURL:        DefaultBaseURL,
		CurlBinary:     DefaultCurlBinary,
		BrowserProfile: DefaultBrowserProfile,
	}
}

// String hides the proxy URL, which can hold credentials.
func (c Config) String() string {
	proxy := "none"
	if c.Proxy != "" {
		proxy = "[set]"
	}

	return "albertheijn.Config{ClientID: " + c.ClientID +
		", UserAgent: " + c.UserAgent +
		", Timeout: " + c.Timeout.String() +
		", ConnectTimeout: " + c.ConnectTimeout.String() +
		", ReadAttempts: " + strconv.Itoa(c.ReadAttempts) +
		", BaseURL: " + c.BaseURL +
		", CurlBinary: " + c.CurlBinary +
		", BrowserProfile: " + c.BrowserProfile +
		", Proxy: " + proxy + "}"
}

// GoString is the same as String.
func (c Config) GoString() string {
	return c.String()
}

// attempts returns the clamped number of read attempts.
func (c Config) attempts() int {
	return max(minReadAttempts, min(maxReadAttempts, c.ReadAttempts))
}

// Validate checks the options and returns an Error with ReasonConfiguration when one is invalid.
func (c Config) Validate() error {
	checks := []struct {
		invalid bool
		message string
	}{
		{!clientIDPattern.MatchString(c.ClientID), "The client ID must contain 1–100 letters, digits, dots, underscores or hyphens."},
		{c.UserAgent == "" || controlCharacters(c.UserAgent), "The user agent must be a non-empty single line."},
		{c.Timeout < time.Second || c.ConnectTimeout < time.Second, "Timeouts must be at least one second."},
		{c.CurlBinary == "" || controlCharacters(c.CurlBinary), "The curl binary must be a non-empty path or command name."},
		{!browserProfilePattern.MatchString(c.BrowserProfile), "The browser profile must contain 1–64 letters, digits, dots, underscores or hyphens."},
		{c.Proxy != "" && (controlCharacters(c.Proxy) || !strings.Contains(c.Proxy, "://")), "The proxy must be a URL such as http://host:8000."},
		{!validBaseURL(c.BaseURL), "The base URL must be an http(s) URL without credentials, query or fragment."},
	}

	for _, check := range checks {
		if check.invalid {
			return configurationError(check.message)
		}
	}

	return nil
}

var (
	clientIDPattern       = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	browserProfilePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
)

func controlCharacters(value string) bool {
	for _, char := range value {
		if char < ' ' || char == 0x7f {
			return true
		}
	}

	return false
}

func validBaseURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || controlCharacters(raw) || strings.Contains(raw, " ") {
		return false
	}

	return (parsed.Scheme == schemeHTTPS || parsed.Scheme == "http") && parsed.Hostname() != "" &&
		parsed.User == nil && parsed.RawQuery == "" && !parsed.ForceQuery && parsed.Fragment == "" && !strings.Contains(raw, "#")
}
