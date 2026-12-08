package albertheijn_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
	"github.com/NiekNijland/albert-heijn-go/albertheijntest"
)

const (
	anonymousTokenBody = `{"access_token":"anon","expires_in":7200}`
	refreshedBody      = `{"access_token":"new","expires_in":7200}`
)

func newHarness(t *testing.T, opts ...albertheijn.Option) *albertheijntest.Harness {
	t.Helper()

	return albertheijntest.NewHarness(t, opts...)
}

func asError(t *testing.T, err error) *albertheijn.Error {
	t.Helper()

	var apiErr *albertheijn.Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *albertheijn.Error, got %T: %v", err, err)
	}

	return apiErr
}

// expectReason asserts the reason and returns a copy of the error for further assertions.
func expectReason(t *testing.T, err error, reason albertheijn.Reason) albertheijn.Error {
	t.Helper()

	if err == nil {
		t.Fatalf("expected reason %s, got no error", reason)
	}

	apiErr := asError(t, err)
	if apiErr.Reason != reason {
		t.Fatalf("expected reason %s, got %s (%s)", reason, apiErr.Reason, apiErr.Message)
	}

	return *apiErr
}

func mustNoError(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func requestQuery(t *testing.T, req *albertheijn.Request) string {
	t.Helper()

	body, ok := req.JSONBody()
	if !ok {
		t.Fatalf("request %s has no JSON object body", req.Path())
	}

	query, _ := body.GetString("query")

	return query
}

func requestVariables(t *testing.T, req *albertheijn.Request) *albertheijn.Object {
	t.Helper()

	body, _ := req.JSONBody()
	variables, ok := body.GetObject("variables")

	if !ok {
		t.Fatalf("request %s has no variables", req.Path())
	}

	return variables
}

func compact(t *testing.T, object *albertheijn.Object) string {
	t.Helper()

	encoded, err := object.MarshalJSON()
	mustNoError(t, err)

	return string(encoded)
}

func mustParse(t *testing.T, document string) *albertheijn.Object {
	t.Helper()

	object := albertheijn.NewObject()
	mustNoError(t, object.UnmarshalJSON([]byte(document)))

	return object
}

func contains(t *testing.T, haystack, needle string) {
	t.Helper()

	if !strings.Contains(haystack, needle) {
		t.Fatalf("expected %q to contain %q", haystack, needle)
	}
}

func equal[T comparable](t *testing.T, got, want T) {
	t.Helper()

	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func background() context.Context {
	return context.Background()
}

func itoa(value int) string {
	return strconv.Itoa(value)
}

func contextWithCancel() (context.Context, context.CancelFunc) {
	return context.WithCancel(context.Background())
}

func contextWithTimeout(d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), d)
}

// graphqlHarness returns a harness whose next GraphQL reply is the given fixture. The reply is the
// second request: the first fetches the anonymous token.
func graphqlHarness(t *testing.T, fixture string) *albertheijntest.Harness {
	t.Helper()

	h := newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody).PushJSON(200, string(readFixture(t, "ah-2026-12/"+fixture)))

	return h
}

// graphqlRequest returns the GraphQL request that graphqlHarness expects.
func graphqlRequest(h *albertheijntest.Harness) *albertheijn.Request {
	return h.Transport.Requests()[1]
}
