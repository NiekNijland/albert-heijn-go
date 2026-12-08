package albertheijn

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	maxFilesize       = 8_000_000
	processGrace      = 5 * time.Second
	maxProcessOutput  = 12 << 20
	curlStatusFields  = 3
	curlRetryAfterIdx = 3
)

// FetchRequest asks a WebsiteFetcher for one URL.
type FetchRequest struct {
	// URL is a validated https://www.ah.nl URL.
	URL string
	// CookieJar is the path of a private temporary file shared by the requests of one page call
	// (redirect hops and retries). Fetchers that keep no cookies ignore it.
	CookieJar string
}

// FetchResponse is the answer of a WebsiteFetcher.
type FetchResponse struct {
	// Status is the HTTP status.
	Status int
	// RedirectURL is the absolute redirect target of a 3xx answer, empty otherwise.
	RedirectURL string
	// ContentType is the Content-Type header.
	ContentType string
	// RetryAfter is the raw Retry-After header, empty when absent.
	RetryAfter string
	// Body is the response body.
	Body string
}

// WebsiteFetcher fetches exactly one URL of www.ah.nl without following redirects. The client
// validates every URL, follows redirects, applies the read-attempt policy and parses the HTML. A
// fetcher failure that is worth retrying wraps ErrTransient in the Cause of its Error.
type WebsiteFetcher interface {
	// Fetch retrieves one URL.
	Fetch(ctx context.Context, req FetchRequest) (FetchResponse, error)
}

// CurlFetcher is the default WebsiteFetcher. It runs curl-impersonate, with its configuration on
// stdin (never in the arguments, so proxy credentials stay out of the process list) and the proxy
// environment variables cleared.
type CurlFetcher struct {
	cfg Config
}

// NewCurlFetcher creates the fetcher from the binary, browser profile, proxy and timeouts of cfg.
func NewCurlFetcher(cfg Config) *CurlFetcher {
	return &CurlFetcher{cfg: cfg}
}

var transientCurlExits = map[int]struct{}{ //nolint:gochecknoglobals // immutable lookup table
	6: {}, 7: {}, 18: {}, 28: {}, 35: {}, 52: {}, 55: {}, 56: {}, 92: {},
}

// Fetch runs curl-impersonate once.
func (f *CurlFetcher) Fetch(ctx context.Context, req FetchRequest) (FetchResponse, error) {
	config, err := f.configuration(req)
	if err != nil {
		return FetchResponse{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, f.cfg.Timeout+processGrace)
	defer cancel()

	//nolint:gosec // the binary is operator configuration and every argument is a constant
	command := exec.CommandContext(ctx, f.cfg.CurlBinary, "-q", "--impersonate", f.cfg.BrowserProfile, "--config", "-")
	command.Env = withoutProxyVariables(os.Environ())
	command.Stdin = strings.NewReader(config)

	var stdout limitedBuffer

	command.Stdout = &stdout

	if err := command.Run(); err != nil {
		return FetchResponse{}, curlFailure(ctx, err)
	}

	if stdout.truncated {
		return FetchResponse{}, malformed(false)
	}

	return parseCurlOutput(stdout.String())
}

func (f *CurlFetcher) configuration(req FetchRequest) (string, error) {
	seconds := strconv.Itoa(int(math.Ceil(f.cfg.Timeout.Seconds())))
	connect := strconv.Itoa(int(math.Ceil(f.cfg.ConnectTimeout.Seconds())))

	values := []string{req.URL, req.CookieJar}
	if f.cfg.Proxy != "" {
		values = append(values, f.cfg.Proxy)
	}

	quoted := make([]string, 0, len(values))

	for _, value := range values {
		text, err := quoteCurl(value)
		if err != nil {
			return "", err
		}

		quoted = append(quoted, text)
	}

	lines := []string{
		"silent", "show-error", "compressed",
		"url = " + quoted[0],
		"connect-timeout = " + connect,
		"max-time = " + seconds,
		"max-filesize = " + strconv.Itoa(maxFilesize),
		"cookie = " + quoted[1],
		"cookie-jar = " + quoted[1],
		`write-out = "\n%{http_code}\t%{redirect_url}\t%{content_type}\t%header{retry-after}"`,
	}

	if f.cfg.Proxy != "" {
		lines = append(lines, "proxy = "+quoted[2])
	}

	return strings.Join(lines, "\n") + "\n", nil
}

// quoteCurl quotes a value for a curl config file and rejects line breaks and NUL.
func quoteCurl(value string) (string, error) {
	if strings.ContainsAny(value, "\r\n\x00") {
		return "", invalidArgument("Newlines and null bytes are not allowed in curl configuration.")
	}

	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(value) + `"`, nil
}

func withoutProxyVariables(environment []string) []string {
	cleared := map[string]struct{}{
		"HTTP_PROXY": {}, "HTTPS_PROXY": {}, "ALL_PROXY": {}, "http_proxy": {}, "https_proxy": {}, "all_proxy": {},
	}

	kept := make([]string, 0, len(environment))

	for _, entry := range environment {
		name, _, _ := strings.Cut(entry, "=")
		if _, drop := cleared[name]; !drop {
			kept = append(kept, entry)
		}
	}

	return kept
}

func curlFailure(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return cancelled(ctx, err, false)
	}

	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return &Error{
			Reason:  ReasonTransport,
			Message: "curl-impersonate could not complete the AH request. Verify the curl-impersonate binary and network.",
			Cause:   err,
		}
	}

	failure := &Error{
		Reason:  ReasonTransport,
		Message: fmt.Sprintf("curl-impersonate failed (exit %d). Verify the configured binary and browser profile.", exit.ExitCode()),
		Cause:   err,
	}

	if _, transient := transientCurlExits[exit.ExitCode()]; transient {
		failure.Cause = fmt.Errorf("%w: %w", ErrTransient, err)
	}

	return failure
}

// parseCurlOutput splits the body from the write-out line that follows it.
func parseCurlOutput(output string) (FetchResponse, error) {
	output = strings.TrimRight(output, "\n")

	split := strings.LastIndexByte(output, '\n')
	if split < 0 {
		return FetchResponse{}, malformed(false)
	}

	fields := strings.Split(output[split+1:], "\t")
	status, _ := strconv.Atoi(fields[0])

	response := FetchResponse{Status: status, Body: output[:split]}

	if len(fields) > 1 {
		response.RedirectURL = fields[1]
	}

	if len(fields) > 2 { //nolint:mnd // the third field is the content type
		response.ContentType = fields[2]
	}

	if len(fields) > curlRetryAfterIdx {
		response.RetryAfter = fields[curlRetryAfterIdx]
	}

	return response, nil
}

// limitedBuffer collects process output up to a limit and drops the rest.
type limitedBuffer struct {
	buffer    bytes.Buffer
	truncated bool
}

func (l *limitedBuffer) Write(data []byte) (int, error) {
	room := maxProcessOutput - l.buffer.Len()
	if room < len(data) {
		l.truncated = true
		data = data[:max(room, 0)]
	}

	l.buffer.Write(data)

	return len(data), nil
}

func (l *limitedBuffer) String() string {
	return l.buffer.String()
}
