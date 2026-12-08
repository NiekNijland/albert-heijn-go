package albertheijn_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
)

// fakeCurl writes an executable that records its arguments, stdin and environment next to itself
// and prints the given output before exiting with the given code.
func fakeCurl(t *testing.T, output string, exitCode int, preamble string) (string, string) { //nolint:gocritic // naming the results conflicts with nonamedreturns
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip("shell scripts are not executable here")
	}

	dir := t.TempDir()
	binary := filepath.Join(dir, "curl-impersonate")

	script := "#!/bin/sh\n" + preamble +
		"printf '%s\\n' \"$@\" > '" + dir + "/args'\n" +
		"cat > '" + dir + "/stdin'\n" +
		"env > '" + dir + "/env'\n" +
		"printf '%s' '" + output + "'\n" +
		"exit " + itoa(exitCode) + "\n"

	if err := os.WriteFile(binary, []byte(script), 0o700); err != nil { //nolint:gosec // an executable test double
		t.Fatalf("writing fake curl: %v", err)
	}

	return binary, dir
}

func readRecorded(t *testing.T, dir, name string) string {
	t.Helper()

	content, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // path inside the test directory
	mustNoError(t, err)

	return string(content)
}

func TestCurlFetcherKeepsConfigurationOnStdinAndOutOfTheArguments(t *testing.T) {
	t.Parallel()

	binary, dir := fakeCurl(t, "<html><title>AH</title><a href=\"/producten/product/wi129400/avocado\">Avocado</a></html>\n200\t\ttext/html\t", 0, "")

	client, err := albertheijn.New(
		albertheijn.WithCurlBinary(binary),
		albertheijn.WithProxy("http://user:private-proxy-password@proxy.example:8000"),
		albertheijn.WithTimeout(20*time.Second),
		albertheijn.WithConnectTimeout(5*time.Second),
	)
	mustNoError(t, err)

	page, err := client.Website().Page(background(), "/producten")

	mustNoError(t, err)
	equal(t, len(page.ProductIDs), 1)
	equal(t, page.Title, "AH")

	args := readRecorded(t, dir, "args")
	equal(t, args, "-q\n--impersonate\nchrome142\n--config\n-\n")
	equal(t, strings.Contains(args, "private-proxy-password"), false)
	equal(t, strings.Contains(args, "ah.nl"), false)

	stdin := readRecorded(t, dir, "stdin")
	lines := strings.Split(strings.TrimSuffix(stdin, "\n"), "\n")

	equal(t, strings.Join(lines[:3], ","), "silent,show-error,compressed")
	equal(t, lines[3], `url = "https://www.ah.nl/producten"`)
	equal(t, lines[4], "connect-timeout = 5")
	equal(t, lines[5], "max-time = 20")
	equal(t, lines[6], "max-filesize = 8000000")
	equal(t, strings.HasPrefix(lines[7], `cookie = "`) && strings.HasPrefix(lines[8], `cookie-jar = "`), true)
	equal(t, strings.TrimPrefix(lines[7], "cookie = "), strings.TrimPrefix(lines[8], "cookie-jar = "))
	equal(t, lines[9], `write-out = "\n%{http_code}\t%{redirect_url}\t%{content_type}\t%header{retry-after}"`)
	equal(t, lines[10], `proxy = "http://user:private-proxy-password@proxy.example:8000"`)
	equal(t, len(lines), 11)
}

func TestCurlFetcherWithoutProxyOmitsTheProxyLine(t *testing.T) {
	t.Parallel()

	binary, dir := fakeCurl(t, "<title>AH</title>\n200\t\ttext/html", 0, "")

	client, err := albertheijn.New(albertheijn.WithCurlBinary(binary), albertheijn.WithBrowserProfile("chrome99"))
	mustNoError(t, err)

	_, err = client.Website().Page(background(), "/producten")
	mustNoError(t, err)

	equal(t, strings.Contains(readRecorded(t, dir, "stdin"), "proxy ="), false)
	contains(t, readRecorded(t, dir, "args"), "chrome99")
}

func TestCurlFetcherClearsProxyEnvironmentVariables(t *testing.T) {
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		t.Setenv(name, "http://leak.example:1")
	}

	t.Setenv("AH_TEST_KEEP", "kept")

	binary, dir := fakeCurl(t, "<title>AH</title>\n200\t\ttext/html", 0, "")

	fetcher := albertheijn.NewCurlFetcher(withCurl(binary))

	_, err := fetcher.Fetch(background(), albertheijn.FetchRequest{URL: "https://www.ah.nl/producten", CookieJar: filepath.Join(dir, "jar")})
	mustNoError(t, err)

	environment := readRecorded(t, dir, "env")
	equal(t, strings.Contains(strings.ToLower(environment), "leak.example"), false)
	contains(t, environment, "AH_TEST_KEEP=kept")
}

func withCurl(binary string) albertheijn.Config {
	config := albertheijn.DefaultConfig()
	config.CurlBinary = binary

	return config
}

func TestCurlFetcherParsesTheWriteOutLine(t *testing.T) {
	t.Parallel()

	binary, dir := fakeCurl(t, "body line 1\nbody line 2\n302\thttps://www.ah.nl/bonus\ttext/html; charset=utf-8\tWed, 21 Oct 2026 07:28:00 GMT\n\n", 0, "")

	response, err := albertheijn.NewCurlFetcher(withCurl(binary)).Fetch(background(), albertheijn.FetchRequest{URL: "https://www.ah.nl/", CookieJar: dir + "/jar"})

	mustNoError(t, err)
	equal(t, response.Status, 302)
	equal(t, response.RedirectURL, "https://www.ah.nl/bonus")
	equal(t, response.ContentType, "text/html; charset=utf-8")
	equal(t, response.RetryAfter, "Wed, 21 Oct 2026 07:28:00 GMT")
	equal(t, response.Body, "body line 1\nbody line 2")
}

func TestCurlFetcherRejectsOutputWithoutAWriteOutLine(t *testing.T) {
	t.Parallel()

	binary, dir := fakeCurl(t, "no newline at all", 0, "")

	_, err := albertheijn.NewCurlFetcher(withCurl(binary)).Fetch(background(), albertheijn.FetchRequest{URL: "https://www.ah.nl/", CookieJar: dir + "/jar"})

	expectReason(t, err, albertheijn.ReasonInvalidResponse)
}

func TestCurlFetcherExitCodes(t *testing.T) {
	t.Parallel()

	for code, transient := range map[int]bool{6: true, 7: true, 18: true, 28: true, 35: true, 52: true, 55: true, 56: true, 92: true, 1: false, 22: false, 60: false} {
		t.Run(itoa(code), func(t *testing.T) {
			t.Parallel()

			binary, dir := fakeCurl(t, "", code, "")

			_, err := albertheijn.NewCurlFetcher(withCurl(binary)).Fetch(background(), albertheijn.FetchRequest{URL: "https://www.ah.nl/", CookieJar: dir + "/jar"})

			apiErr := expectReason(t, err, albertheijn.ReasonTransport)
			equal(t, apiErr.Message, "curl-impersonate failed (exit "+itoa(code)+"). Verify the configured binary and browser profile.")
			equal(t, errors.Is(err, albertheijn.ErrTransient), transient)
		})
	}
}

func TestCurlFetcherMissingBinaryAndBadInput(t *testing.T) {
	t.Parallel()

	fetcher := albertheijn.NewCurlFetcher(withCurl(filepath.Join(t.TempDir(), "missing")))

	_, err := fetcher.Fetch(background(), albertheijn.FetchRequest{URL: "https://www.ah.nl/", CookieJar: "jar"})
	expectReason(t, err, albertheijn.ReasonTransport)
	equal(t, errors.Is(err, albertheijn.ErrTransient), false)

	for _, request := range []albertheijn.FetchRequest{
		{URL: "https://www.ah.nl/\nheader=x", CookieJar: "jar"},
		{URL: "https://www.ah.nl/", CookieJar: "ja\x00r"},
		{URL: "https://www.ah.nl/", CookieJar: "jar\r"},
	} {
		_, err = fetcher.Fetch(background(), request)
		expectReason(t, err, albertheijn.ReasonInvalidArgument)
	}

	config := withCurl("x")
	config.Proxy = "http://proxy\n"
	_, err = albertheijn.NewCurlFetcher(config).Fetch(background(), albertheijn.FetchRequest{URL: "https://www.ah.nl/", CookieJar: "jar"})
	expectReason(t, err, albertheijn.ReasonInvalidArgument)
}

func TestCurlFetcherQuotesValues(t *testing.T) {
	t.Parallel()

	binary, dir := fakeCurl(t, "<title>x</title>\n200\t\ttext/html", 0, "")

	_, err := albertheijn.NewCurlFetcher(withCurl(binary)).Fetch(background(), albertheijn.FetchRequest{URL: `https://www.ah.nl/producten?q="a"\b`, CookieJar: dir + "/jar"})

	mustNoError(t, err)
	contains(t, readRecorded(t, dir, "stdin"), `url = "https://www.ah.nl/producten?q=\"a\"\\b"`)
}

func TestCurlFetcherStopsWhenTheContextEnds(t *testing.T) {
	t.Parallel()

	binary, dir := fakeCurl(t, "", 0, "exec sleep 5\n")
	ctx, cancel := contextWithTimeout(100 * time.Millisecond)

	defer cancel()

	started := time.Now()

	_, err := albertheijn.NewCurlFetcher(withCurl(binary)).Fetch(ctx, albertheijn.FetchRequest{URL: "https://www.ah.nl/", CookieJar: dir + "/jar"})

	expectReason(t, err, albertheijn.ReasonConnection)
	equal(t, time.Since(started) < 3*time.Second, true)
}

func TestTransientCurlExitsAreRetriedThroughTheClient(t *testing.T) {
	t.Parallel()

	binary, dir := fakeCurl(t, "", 28, "")

	h := newHarness(t, albertheijn.WithCurlBinary(binary), albertheijn.WithWebsiteFetcher(albertheijn.NewCurlFetcher(withCurl(binary))), albertheijn.WithReadAttempts(3))

	_, err := h.Client.Website().Page(background(), "/producten")

	expectReason(t, err, albertheijn.ReasonTransport)
	equal(t, len(h.Clock.Sleeps()), 2)
	equal(t, h.Clock.Sleeps()[0], 250*time.Millisecond)
	equal(t, h.Clock.Sleeps()[1], 500*time.Millisecond)

	_ = dir
}
