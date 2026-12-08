package albertheijn

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	websiteOrigin = "https://www.ah.nl"
	maxHops       = 4
)

var allowedWebsitePath = regexp.MustCompile(`^/(producten|zoeken|allerhande|bonus|winkels)(/|$)`)

// Website reads public pages of www.ah.nl through the WebsiteFetcher. This is best effort: AH
// blocks many page types for automated clients (HTTP 403 gives ReasonAccessDenied) and the page
// markup can change without notice.
type Website struct {
	client *Client
}

// Page fetches a public catalogue, recipe, Bonus or store page, given as a path or a URL on
// www.ah.nl, and parses it with ParsePage. Every URL, including each redirect hop, must be https
// on www.ah.nl without credentials or a port. At most 4 requests are made.
func (w Website) Page(ctx context.Context, pathOrURL string) (PageResult, error) {
	target := pathOrURL
	if strings.HasPrefix(target, "/") {
		target = websiteOrigin + target
	}

	if err := validateWebsiteURL(target); err != nil {
		return PageResult{}, err
	}

	jar, err := os.CreateTemp("", "ah-public-")
	if err != nil {
		return PageResult{}, &Error{Reason: ReasonTransport, Message: "Cannot create a temporary AH session.", Cause: err}
	}

	_ = jar.Close()

	defer func() { _ = os.Remove(jar.Name()) }()

	for range maxHops {
		if err := validateWebsiteURL(target); err != nil {
			return PageResult{}, err
		}

		response, err := w.client.core.fetch(ctx, FetchRequest{URL: target, CookieJar: jar.Name()})
		if err != nil {
			return PageResult{}, err
		}

		if response.Status >= 300 && response.Status < 400 && response.RedirectURL != "" {
			target = response.RedirectURL

			continue
		}

		return w.finish(target, response)
	}

	return PageResult{}, &Error{Reason: ReasonRedirect, Message: "AH returned too many redirects."}
}

func (w Website) finish(target string, response FetchResponse) (PageResult, error) {
	if response.Status != http.StatusOK {
		reason := ReasonAccessDenied
		if response.Status == http.StatusTooManyRequests {
			reason = ReasonRateLimited
		}

		seconds, has := w.client.core.retryAfter(response.RetryAfter)

		return PageResult{}, &Error{
			Reason:        reason,
			Message:       "AH website request failed (HTTP " + strconv.Itoa(response.Status) + ").",
			Status:        response.Status,
			RetryAfter:    time.Duration(seconds) * time.Second,
			HasRetryAfter: has,
		}
	}

	if !strings.Contains(response.ContentType, "text/html") {
		return PageResult{}, malformed(false)
	}

	result, err := ParsePage(response.Body)
	if err != nil {
		return PageResult{}, err
	}

	result.URL = target

	return result, nil
}

// fetch runs the fetcher under the read-attempt policy.
func (c *core) fetch(ctx context.Context, req FetchRequest) (FetchResponse, error) {
	attempts := c.cfg.attempts()

	for attempt := 1; attempt <= attempts; attempt++ {
		result, err := c.fetchOnce(ctx, req, attempt, attempts)
		if err != nil {
			return FetchResponse{}, err
		}

		if !result.retry {
			return result.response, nil
		}

		if sleepErr := c.clock.Sleep(ctx, result.wait); sleepErr != nil {
			return FetchResponse{}, interrupted(sleepErr, false)
		}
	}

	return FetchResponse{}, malformed(false)
}

// fetchResult is the outcome of one fetch attempt: a response, or the wait before the next one.
type fetchResult struct {
	response FetchResponse
	wait     time.Duration
	retry    bool
}

func (c *core) fetchOnce(ctx context.Context, req FetchRequest, attempt, attempts int) (fetchResult, error) {
	response, err := c.fetcher.Fetch(ctx, req)
	if err != nil {
		if ctx.Err() != nil {
			return fetchResult{}, cancelled(ctx, err, false)
		}

		if isTransient(err) && attempt < attempts {
			return fetchResult{wait: connectionBackoff * time.Duration(attempt), retry: true}, nil
		}

		return fetchResult{}, asFetchError(err)
	}

	seconds, has := c.retryAfter(response.RetryAfter)

	if shouldRetryStatus(response.Status) && attempt < attempts && (!has || seconds <= maxRetryAfterToWait) {
		wait := defaultRetryAfter
		if has {
			wait = time.Duration(seconds) * time.Second
		}

		return fetchResult{wait: wait, retry: true}, nil
	}

	return fetchResult{response: response}, nil
}

func isTransient(err error) bool {
	return errors.Is(err, ErrTransient)
}

func asFetchError(err error) error {
	if reason, ok := ReasonOf(err); ok && reason != "" {
		return err
	}

	return &Error{Reason: ReasonTransport, Message: "The AH website request could not be completed.", Cause: err}
}

// validateWebsiteURL accepts only https URLs on www.ah.nl without credentials, port, control
// characters or backslashes, for the root or the catalogue, search, recipe, Bonus and store paths.
func validateWebsiteURL(raw string) error {
	const message = "Only public HTTPS pages on www.ah.nl are allowed."

	for index := range len(raw) {
		if raw[index] <= ' ' || raw[index] == '\\' {
			return invalidArgument(message)
		}
	}

	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != schemeHTTPS || parsed.Host != "www.ah.nl" || parsed.User != nil {
		return invalidArgument(message)
	}

	path := parsed.EscapedPath()
	if path != "" && path != "/" && !allowedWebsitePath.MatchString(path) {
		return invalidArgument("Use a public AH catalogue, recipe, Bonus, or store page.")
	}

	return nil
}
