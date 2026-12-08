package albertheijn_test

import (
	"strings"
	"testing"
	"time"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
)

func TestDefaultConfigHasTheSharedDefaults(t *testing.T) {
	t.Parallel()

	config := albertheijn.DefaultConfig()

	equal(t, config.ClientID, "appie-ios")
	equal(t, config.UserAgent, "Appie/9.28")
	equal(t, config.Timeout, 20*time.Second)
	equal(t, config.ConnectTimeout, 5*time.Second)
	equal(t, config.ReadAttempts, 2)
	equal(t, config.BaseURL, "https://api.ah.nl")
	equal(t, config.CurlBinary, "curl-impersonate")
	equal(t, config.BrowserProfile, "chrome142")
	equal(t, config.Proxy, "")
	mustNoError(t, config.Validate())
}

func TestInvalidConfigurationFailsAtConstruction(t *testing.T) {
	t.Parallel()

	for message, option := range map[string]albertheijn.Option{
		"The client ID must contain 1–100 letters, digits, dots, underscores or hyphens.":      albertheijn.WithClientID("a b"),
		"The user agent must be a non-empty single line.":                                      albertheijn.WithUserAgent("a\nb"),
		"Timeouts must be at least one second.":                                                albertheijn.WithTimeout(999 * time.Millisecond),
		"The curl binary must be a non-empty path or command name.":                            albertheijn.WithCurlBinary(""),
		"The browser profile must contain 1–64 letters, digits, dots, underscores or hyphens.": albertheijn.WithBrowserProfile("chrome 142"),
		"The proxy must be a URL such as http://host:8000.":                                    albertheijn.WithProxy("host:8000"),
		"The base URL must be an http(s) URL without credentials, query or fragment.":          albertheijn.WithBaseURL("https://user:pw@api.ah.nl"),
	} {
		_, err := albertheijn.New(option)

		apiErr := expectReason(t, err, albertheijn.ReasonConfiguration)
		equal(t, apiErr.Message, message)
	}
}

func TestConfigurationBoundaries(t *testing.T) {
	t.Parallel()

	valid := map[string]albertheijn.Option{
		"client id 100":   albertheijn.WithClientID(strings.Repeat("a", 100)),
		"connect timeout": albertheijn.WithConnectTimeout(time.Second),
		"profile 64":      albertheijn.WithBrowserProfile(strings.Repeat("a", 64)),
		"socks proxy":     albertheijn.WithProxy("socks5h://127.0.0.1:1080"),
		"trailing slash":  albertheijn.WithBaseURL("http://localhost:8080/"),
		"attempts clamp":  albertheijn.WithReadAttempts(99),
	}

	for name, option := range valid {
		if _, err := albertheijn.New(option); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}

	invalid := map[string]albertheijn.Option{
		"client id 101":    albertheijn.WithClientID(strings.Repeat("a", 101)),
		"empty client id":  albertheijn.WithClientID(""),
		"empty agent":      albertheijn.WithUserAgent(""),
		"connect timeout":  albertheijn.WithConnectTimeout(0),
		"negative timeout": albertheijn.WithTimeout(-time.Second),
		"curl newline":     albertheijn.WithCurlBinary("curl\n"),
		"profile 65":       albertheijn.WithBrowserProfile(strings.Repeat("a", 65)),
		"empty profile":    albertheijn.WithBrowserProfile(""),
		"proxy control":    albertheijn.WithProxy("http://h\x7f:1"),
		"ftp base":         albertheijn.WithBaseURL("ftp://api.ah.nl"),
		"no host":          albertheijn.WithBaseURL("https://"),
		"query":            albertheijn.WithBaseURL("https://api.ah.nl?x=1"),
		"empty query":      albertheijn.WithBaseURL("https://api.ah.nl?"),
		"fragment":         albertheijn.WithBaseURL("https://api.ah.nl#x"),
		"space":            albertheijn.WithBaseURL("https://api.ah.nl/a b"),
		"unparsable":       albertheijn.WithBaseURL("https://%zz"),
	}

	for name, option := range invalid {
		if _, err := albertheijn.New(option); err == nil {
			t.Errorf("%s: expected an error", name)
		} else {
			expectReason(t, err, albertheijn.ReasonConfiguration)
		}
	}
}

func TestReadAttemptsAreClampedAndTheBaseURLIsUsedWithoutTrailingSlash(t *testing.T) {
	t.Parallel()

	h := newHarness(t, albertheijn.WithReadAttempts(99), albertheijn.WithBaseURL("https://example.test/"))
	h.Transport.PushJSON(200, anonymousTokenBody)
	h.Transport.PushJSON(503, `{}`).PushJSON(503, `{}`).PushJSON(503, `{}`).PushJSON(200, `{}`)

	_, err := h.Client.Bonus().Periods(background())

	expectReason(t, err, albertheijn.ReasonUpstream)
	equal(t, len(h.Transport.Requests()), 4)
	equal(t, h.Transport.Requests()[0].URL, "https://example.test/mobile-auth/v1/auth/token/anonymous")
}

func TestConfigNeverPrintsTheProxy(t *testing.T) {
	t.Parallel()

	config := albertheijn.DefaultConfig()
	config.Proxy = "http://user:private-proxy-password@proxy.example:8000"

	for _, text := range []string{config.String(), config.GoString()} {
		equal(t, strings.Contains(text, "private-proxy-password"), false)
		contains(t, text, "Proxy: [set]")
	}

	contains(t, albertheijn.DefaultConfig().String(), "Proxy: none")

	client, err := albertheijn.New(albertheijn.WithConfig(config))
	mustNoError(t, err)
	equal(t, client.Config().Proxy, config.Proxy)
}
