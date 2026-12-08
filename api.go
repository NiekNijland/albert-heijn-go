package albertheijn

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/NiekNijland/albert-heijn-go/internal/retryafter"
)

const (
	graphQLPath         = "/graphql"
	connectionBackoff   = 250 * time.Millisecond
	defaultRetryAfter   = time.Second
	maxRetryAfterToWait = 2
)

var apiPathPattern = regexp.MustCompile(`^/(?:(?:mobile-auth|mobile-services)/[a-zA-Z0-9/_.-]*|graphql)$`)

// apiCall is one request to the AH API. Safe calls are reads that may be retried; everything else
// is made exactly once.
type apiCall struct {
	method string
	path   string
	params *Object
	token  string
	safe   bool
	// list accepts a bare JSON array as the response, which parseResponse returns under listKey.
	list bool
}

// listKey is the key under which a bare JSON array response is returned.
const listKey = "items"

// send performs one API call with the resilience policy: reads retry connection errors, 429 and
// 5xx within the read attempts, writes never repeat.
func (c *core) send(ctx context.Context, call apiCall) (*Object, error) {
	if !apiPathPattern.MatchString(call.path) {
		return nil, invalidArgument("Only AH API endpoint paths are accepted.")
	}

	request, err := c.buildRequest(call)
	if err != nil {
		return nil, err
	}

	attempts := 1
	if call.safe {
		attempts = c.cfg.attempts()
	}

	for attempt := 1; attempt <= attempts; attempt++ {
		result, err := c.attempt(ctx, request, call, attempt, attempts)
		if err != nil {
			return nil, err
		}

		if !result.retry {
			return result.object, nil
		}

		if sleepErr := c.clock.Sleep(ctx, result.wait); sleepErr != nil {
			return nil, interrupted(sleepErr, !call.safe)
		}
	}

	return nil, malformed(!call.safe)
}

// attemptResult is the outcome of one attempt: a parsed response, or the wait before the next one.
type attemptResult struct {
	object *Object
	wait   time.Duration
	retry  bool
}

func (c *core) attempt(ctx context.Context, request *Request, call apiCall, attempt, attempts int) (attemptResult, error) {
	response, err := c.transport.Do(ctx, request)
	if err != nil {
		if wait, retry := c.connectionRetry(ctx, err, attempt, attempts, call); retry {
			return attemptResult{wait: wait, retry: true}, nil
		}

		return attemptResult{}, c.connectionFailure(ctx, err, call)
	}

	retryAfter, hasRetryAfter := c.retryAfter(response.Header("Retry-After"))

	if shouldRetryStatus(response.Status) && attempt < attempts && (!hasRetryAfter || retryAfter <= maxRetryAfterToWait) {
		wait := defaultRetryAfter
		if hasRetryAfter {
			wait = time.Duration(retryAfter) * time.Second
		}

		return attemptResult{wait: wait, retry: true}, nil
	}

	object, err := c.parseResponse(response, retryAfter, hasRetryAfter, call)

	return attemptResult{object: object}, err
}

func (c *core) connectionRetry(ctx context.Context, _ error, attempt, attempts int, _ apiCall) (time.Duration, bool) {
	if ctx.Err() != nil || attempt >= attempts {
		return 0, false
	}

	return connectionBackoff * time.Duration(attempt), true
}

func (c *core) connectionFailure(ctx context.Context, cause error, call apiCall) *Error {
	if ctx.Err() != nil {
		return cancelled(ctx, cause, !call.safe)
	}

	return &Error{
		Reason:         ReasonConnection,
		Message:        "Cannot reach AH. Check connectivity before trying again.",
		OutcomeUnknown: !call.safe,
		Cause:          cause,
	}
}

func (c *core) retryAfter(header string) (int, bool) {
	return retryafter.Parse(header, c.clock.Now())
}

func shouldRetryStatus(status int) bool {
	return status == http.StatusTooManyRequests || status >= 500
}

func (c *core) parseResponse(response *Response, retryAfter int, hasRetryAfter bool, call apiCall) (*Object, error) {
	status := response.Status
	safe := call.safe

	if status < 200 || status > 299 {
		return nil, httpError(status, time.Duration(retryAfter)*time.Second, hasRetryAfter, !safe && status >= 500)
	}

	if status == http.StatusNoContent {
		return NewObject(), nil
	}

	value, err := decodeJSON(string(response.Body), maxJSONDepth)
	if err != nil {
		return nil, nonJSON(status, safe)
	}

	switch typed := value.(type) {
	case *Object:
		return typed, nil
	case []any:
		switch {
		case call.list:
			return obj(listKey, typed), nil
		case len(typed) == 0:
			return NewObject(), nil
		default:
			return nil, &Error{Reason: ReasonInvalidResponse, Message: malformed(false).Message, Status: status, OutcomeUnknown: !safe}
		}
	default:
		return nil, nonJSON(status, safe)
	}
}

func nonJSON(status int, safe bool) *Error {
	return &Error{
		Reason:         ReasonInvalidResponse,
		Message:        "AH returned a non-JSON response.",
		Status:         status,
		OutcomeUnknown: !safe,
	}
}

func (c *core) buildRequest(call apiCall) (*Request, error) {
	target := strings.TrimRight(c.cfg.BaseURL, "/") + call.path
	headers := []Header{
		{Name: "Accept", Value: "application/json"},
		{Name: "Content-Type", Value: "application/json"},
		{Name: "User-Agent", Value: c.cfg.UserAgent},
		{Name: "x-application", Value: "AHWEBSHOP"},
	}

	if call.token != "" {
		headers = append(headers, Header{Name: "Authorization", Value: "Bearer " + call.token})
	}

	request := &Request{Method: call.method, URL: target, Headers: headers}

	if call.method == http.MethodGet {
		if call.params.Len() > 0 {
			request.URL += "?" + queryString(call.params)
		}

		return request, nil
	}

	body, err := appendJSON(nil, call.params)
	if err != nil {
		return nil, invalidArgument("The request parameters cannot be encoded.")
	}

	request.Body = body

	return request, nil
}

// queryString encodes the parameters in order with RFC 3986 percent-encoding.
func queryString(params *Object) string {
	parts := make([]string, 0, params.Len())

	for _, key := range params.Keys() {
		value := valueOf(params, key)

		if list, repeated := value.([]any); repeated {
			for _, item := range list {
				parts = append(parts, escapeRFC3986(key)+"="+escapeRFC3986(scalarText(item)))
			}

			continue
		}

		parts = append(parts, escapeRFC3986(key)+"="+escapeRFC3986(scalarText(value)))
	}

	return strings.Join(parts, "&")
}

func scalarText(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case int:
		return strconv.Itoa(typed)
	case int64:
		return strconv.FormatInt(typed, 10)
	default:
		return ""
	}
}

func escapeRFC3986(text string) string {
	return strings.ReplaceAll(url.QueryEscape(text), "+", "%20")
}

// obj builds an Object from alternating keys and values.
func obj(pairs ...any) *Object {
	object := NewObject()

	for index := 0; index+1 < len(pairs); index += 2 {
		key, _ := pairs[index].(string)
		object.Set(key, pairs[index+1])
	}

	return object
}

// get performs a read through the profile of the client.
func (c *Client) get(ctx context.Context, path string, params *Object, member bool) (*Object, error) {
	return c.request(ctx, http.MethodGet, path, params, member, true)
}

func (c *Client) query(ctx context.Context, query string, variables *Object, member bool) (*Object, error) {
	return c.graphql(ctx, query, variables, member, true)
}

func (c *Client) mutation(ctx context.Context, query string, variables *Object) (*Object, error) {
	return c.graphql(ctx, query, variables, true, false)
}

func (c *Client) graphql(ctx context.Context, query string, variables *Object, member, safe bool) (*Object, error) {
	response, err := c.graphqlResponse(ctx, query, variables, member, safe)
	if err != nil {
		return nil, err
	}

	if hasErrors(response) {
		return nil, graphqlFailure(response, safe)
	}

	return asObject(valueOf(response, "data"), !safe)
}

// graphqlResponse sends a GraphQL operation and returns the whole response. A 400 on a read is an
// operation AH rejected, so it has reason graphql.
func (c *Client) graphqlResponse(ctx context.Context, query string, variables *Object, member, safe bool) (*Object, error) {
	if variables == nil {
		variables = NewObject()
	}

	response, err := c.request(ctx, http.MethodPost, graphQLPath, obj("query", query, "variables", variables), member, safe)
	if err != nil {
		if safe && hasStatus(err, http.StatusBadRequest) {
			return nil, &Error{
				Reason:  ReasonGraphQL,
				Message: "AH rejected the GraphQL operation; no partial data is returned.",
				Status:  http.StatusBadRequest,
				Cause:   err,
			}
		}

		return nil, err
	}

	return response, nil
}

// graphqlFailure classifies a response that carries errors.
func graphqlFailure(response *Object, safe bool) error {
	codes, err := errorCodes(response, !safe)
	if err != nil {
		return err
	}

	if containsAny(codes, "UNAUTHENTICATED", "UNAUTHORIZED", "FORBIDDEN") {
		return &Error{Reason: ReasonAuthentication, Message: "AH requires a valid account session.", OutcomeUnknown: !safe}
	}

	return &Error{
		Reason:         ReasonGraphQL,
		Message:        "AH rejected the GraphQL operation; no partial data is returned.",
		OutcomeUnknown: !safe,
	}
}

// root runs a read and returns the value of its root field. A missing root field is malformed.
func (c *Client) root(ctx context.Context, query string, variables *Object, field string) (any, error) {
	data, err := c.query(ctx, query, variables, false)
	if err != nil {
		return nil, err
	}

	value, present := data.Get(field)
	if !present {
		return nil, malformed(false)
	}

	return value, nil
}

// lookup runs a lookup by id and returns its root object. AH answers an unknown id with a null
// root field, with data null, or with a redacted resolver error on that field: all three give
// ReasonNotFound with the message "AH did not return the requested <what>.".
func (c *Client) lookup(ctx context.Context, query string, variables *Object, field, what string) (*Object, error) {
	missing := &Error{Reason: ReasonNotFound, Message: "AH did not return the requested " + what + "."}

	response, err := c.graphqlResponse(ctx, query, variables, false, true)
	if err != nil {
		return nil, err
	}

	data := valueOf(response, "data")

	if hasErrors(response) {
		if data == nil && errorsAt(response, field) {
			return nil, missing
		}

		return nil, graphqlFailure(response, true)
	}

	if data == nil {
		return nil, missing
	}

	root, err := asObject(data, false)
	if err != nil {
		return nil, err
	}

	value, present := root.Get(field)
	if !present {
		return nil, malformed(false)
	}

	if value == nil {
		return nil, missing
	}

	return asObject(value, false)
}

// errorsAt reports whether every error of the response is on the given root field.
func errorsAt(response *Object, field string) bool {
	list, ok := valueOf(response, "errors").([]any)
	if !ok || len(list) == 0 {
		return false
	}

	for _, item := range list {
		entry, ok := item.(*Object)
		if !ok {
			return false
		}

		path, ok := valueOf(entry, "path").([]any)
		if !ok || len(path) == 0 || path[0] != field {
			return false
		}
	}

	return true
}

func hasErrors(response *Object) bool {
	switch typed := valueOf(response, "errors").(type) {
	case nil:
		return false
	case []any:
		return len(typed) > 0
	case *Object:
		return typed.Len() > 0
	default:
		return true
	}
}

func containsAny(codes []string, wanted ...string) bool {
	for _, code := range codes {
		for _, candidate := range wanted {
			if code == candidate {
				return true
			}
		}
	}

	return false
}

func errorCodes(response *Object, outcomeUnknown bool) ([]string, error) {
	var list []any

	switch typed := valueOf(response, "errors").(type) {
	case nil:
		return nil, nil
	case []any:
		list = typed
	case *Object:
		if typed.Len() != 0 {
			return nil, malformed(outcomeUnknown)
		}
	default:
		return nil, malformed(outcomeUnknown)
	}

	codes := make([]string, 0, len(list))

	for _, item := range list {
		code, err := errorCode(item)
		if err != nil {
			return nil, malformed(outcomeUnknown)
		}

		codes = append(codes, code)
	}

	return codes, nil
}

func errorCode(item any) (string, error) {
	entry, err := asObject(item, false)
	if err != nil {
		return "", err
	}

	extensionsValue := valueOf(entry, "extensions")
	if extensionsValue == nil {
		return "UNKNOWN", nil
	}

	extensions, err := asObject(extensionsValue, false)
	if err != nil {
		return "", err
	}

	return stringOr(valueOf(extensions, "code"), "UNKNOWN")
}

// request sends an authenticated call, refreshing the token once when AH rejects it. Writes are
// never replayed.
func (c *Client) request(ctx context.Context, method, path string, params *Object, member, safe bool) (*Object, error) {
	return c.requestCall(ctx, apiCall{method: method, path: path, params: params, safe: safe}, member)
}

// getList performs a read whose response is a bare JSON array and returns the array.
func (c *Client) getList(ctx context.Context, path string, params *Object) (any, error) {
	response, err := c.requestCall(ctx, apiCall{method: http.MethodGet, path: path, params: params, safe: true, list: true}, false)
	if err != nil {
		return nil, err
	}

	return valueOf(response, listKey), nil
}

func (c *Client) requestCall(ctx context.Context, call apiCall, member bool) (*Object, error) {
	auth := c.core.auth

	token, err := auth.tokenForCall(ctx, c.profile, member)
	if err != nil {
		return nil, err
	}

	for attempt := range 2 {
		call.token = token.AccessToken

		response, sendErr := c.core.send(ctx, call)

		repeat, err := c.afterSend(ctx, call, response, sendErr, attempt)
		if err != nil {
			return nil, err
		}

		if !repeat {
			return response, nil
		}

		if token, err = auth.tokenForCall(ctx, c.profile, member); err != nil {
			return nil, err
		}
	}

	return nil, malformed(false)
}

// afterSend invalidates a rejected token and says whether the call should be repeated once with a
// fresh one. Only reads are repeated.
func (c *Client) afterSend(ctx context.Context, call apiCall, response *Object, sendErr error, attempt int) (bool, error) {
	if sendErr != nil {
		if !hasStatus(sendErr, http.StatusUnauthorized) {
			return false, sendErr
		}

		if err := c.core.auth.Invalidate(ctx, c.profile, call.token); err != nil {
			return false, err
		}

		if !call.safe || attempt == 1 {
			return false, sendErr
		}

		return true, nil
	}

	if call.path == graphQLPath {
		return c.graphQLAuthRejected(ctx, c.core.auth, response, call.token, call.safe, attempt)
	}

	return false, nil
}

// graphQLAuthRejected invalidates the token when AH reports an authentication error and says
// whether the call should be repeated with a fresh token.
func (c *Client) graphQLAuthRejected(ctx context.Context, auth *Auth, response *Object, token string, safe bool, attempt int) (bool, error) {
	codes, err := errorCodes(response, !safe)
	if err != nil {
		return false, err
	}

	if !containsAny(codes, "UNAUTHENTICATED", "UNAUTHORIZED") {
		return false, nil
	}

	if err := auth.Invalidate(ctx, c.profile, token); err != nil {
		return false, err
	}

	return safe && attempt == 0, nil
}

func hasStatus(err error, status int) bool {
	apiErr, ok := err.(*Error) //nolint:errorlint // send only returns *Error values it created itself
	if ok {
		return apiErr.Status == status
	}

	return false
}
