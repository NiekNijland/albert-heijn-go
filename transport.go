package albertheijn

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

var errResponseTooLarge = errors.New("response too large")

const (
	maxResponseBytes    = 32 << 20
	maxIdleConns        = 10
	idleConnTimeout     = 90 * time.Second
	tlsHandshakeTimeout = 10 * time.Second
)

// Header is one HTTP header.
type Header struct {
	Name  string
	Value string
}

// Request is a single request handed to a Transport.
type Request struct {
	// Method is the HTTP method, GET or POST.
	Method string
	// URL is the absolute request URL including the query string.
	URL string
	// Headers are the request headers in order.
	Headers []Header
	// Body is the request body, a JSON document for POST.
	Body []byte
}

// String shows the method, the path, the header names and the body length only, because headers
// and body carry tokens, codes and GraphQL variables.
func (r *Request) String() string {
	names := make([]string, 0, len(r.Headers))
	for _, header := range r.Headers {
		names = append(names, header.Name)
	}

	return fmt.Sprintf("albertheijn.Request{%s %s headers: [%s] body: %d bytes}",
		r.Method, r.Path(), strings.Join(names, " "), len(r.Body))
}

// GoString is the same as String.
func (r *Request) GoString() string {
	return r.String()
}

// Path returns the URL path without the host and the query string.
func (r *Request) Path() string {
	parsed, err := url.Parse(r.URL)
	if err != nil {
		return ""
	}

	return parsed.Path
}

// Query returns the decoded query parameters.
func (r *Request) Query() url.Values {
	parsed, err := url.Parse(r.URL)
	if err != nil {
		return nil
	}

	return parsed.Query()
}

// Header returns the first header value with the given name (case insensitive), or "".
func (r *Request) Header(name string) string {
	return findHeader(r.Headers, name)
}

// JSONBody decodes the body as a JSON object with its key order, or returns false when there is
// none or it is not an object.
func (r *Request) JSONBody() (*Object, bool) {
	value, err := decodeJSON(string(r.Body), maxJSONDepth)
	if err != nil {
		return nil, false
	}

	object, ok := value.(*Object)

	return object, ok
}

// Response is a response returned by a Transport.
type Response struct {
	// Status is the HTTP status code.
	Status int
	// Headers are the response headers; repeated headers appear multiple times.
	Headers []Header
	// Body is the response body.
	Body []byte
}

// NewResponse creates a response with the given status and body and no headers.
func NewResponse(status int, body string) *Response {
	return &Response{Status: status, Body: []byte(body)}
}

// WithHeader adds a header and returns the response.
func (r *Response) WithHeader(name, value string) *Response {
	r.Headers = append(r.Headers, Header{Name: name, Value: value})

	return r
}

// String shows the status, the header names and the body length only.
func (r *Response) String() string {
	names := make([]string, 0, len(r.Headers))
	for _, header := range r.Headers {
		names = append(names, header.Name)
	}

	return fmt.Sprintf("albertheijn.Response{%d headers: [%s] body: %d bytes}",
		r.Status, strings.Join(names, " "), len(r.Body))
}

// GoString is the same as String.
func (r *Response) GoString() string {
	return r.String()
}

// Header returns the first header value with the given name (case insensitive), or "".
func (r *Response) Header(name string) string {
	return findHeader(r.Headers, name)
}

func findHeader(headers []Header, name string) string {
	for _, header := range headers {
		if strings.EqualFold(header.Name, name) {
			return header.Value
		}
	}

	return ""
}

// Transport performs a single HTTP request to the AH API without following redirects.
//
// The client handles retries, tokens and redirect policy itself, so implementations must return 3xx
// responses as they are. A failure to obtain any response (connection, timeout, TLS) is returned
// as an error.
type Transport interface {
	// Do sends the request.
	Do(ctx context.Context, req *Request) (*Response, error)
}

// HTTPTransport is the default Transport backed by net/http. It does not follow redirects and
// keeps no cookies.
type HTTPTransport struct {
	client  *http.Client
	timeout time.Duration
}

// NewHTTPTransport creates a transport with a total request timeout and a connect timeout.
func NewHTTPTransport(timeout, connectTimeout time.Duration) *HTTPTransport {
	dialer := &net.Dialer{Timeout: connectTimeout, KeepAlive: idleConnTimeout}

	return &HTTPTransport{
		client: &http.Client{
			Transport: &http.Transport{
				Proxy:               http.ProxyFromEnvironment,
				DialContext:         dialer.DialContext,
				ForceAttemptHTTP2:   true,
				MaxIdleConns:        maxIdleConns,
				IdleConnTimeout:     idleConnTimeout,
				TLSHandshakeTimeout: tlsHandshakeTimeout,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		timeout: timeout,
	}
}

// String describes the transport.
func (t *HTTPTransport) String() string {
	return "albertheijn.HTTPTransport{timeout: " + t.timeout.String() + "}"
}

// Do sends the request.
func (t *HTTPTransport) Do(ctx context.Context, req *Request) (*Response, error) {
	ctx, cancel := context.WithTimeout(ctx, t.timeout)
	defer cancel()

	var body io.Reader
	if len(req.Body) > 0 {
		body = strings.NewReader(string(req.Body))
	}

	httpRequest, err := http.NewRequestWithContext(ctx, req.Method, req.URL, body)
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}

	for _, header := range req.Headers {
		httpRequest.Header.Add(header.Name, header.Value)
	}

	httpResponse, err := t.client.Do(httpRequest)
	if err != nil {
		return nil, fmt.Errorf("sending request: %w", err)
	}

	defer func() { _ = httpResponse.Body.Close() }()

	payload, err := io.ReadAll(io.LimitReader(httpResponse.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}

	if len(payload) > maxResponseBytes {
		return nil, errResponseTooLarge
	}

	names := make([]string, 0, len(httpResponse.Header))
	for name := range httpResponse.Header {
		names = append(names, name)
	}

	sort.Strings(names)

	response := &Response{Status: httpResponse.StatusCode, Body: payload}

	for _, name := range names {
		for _, value := range httpResponse.Header[name] {
			response.Headers = append(response.Headers, Header{Name: name, Value: value})
		}
	}

	return response, nil
}
