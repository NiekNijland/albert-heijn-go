package albertheijn

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"
)

// Reason classifies an Error.
type Reason string

// The reasons of an Error.
const (
	// ReasonAuthentication means a profile is not connected or AH rejected its credentials (HTTP 401).
	ReasonAuthentication Reason = "authentication"
	// ReasonAccessDenied is HTTP 403, or an access challenge from the website.
	ReasonAccessDenied Reason = "access_denied"
	// ReasonNotFound is HTTP 404, or a requested favourite list that AH did not return.
	ReasonNotFound Reason = "not_found"
	// ReasonRateLimited is HTTP 429.
	ReasonRateLimited Reason = "rate_limited"
	// ReasonUpstream is any other non-success HTTP status.
	ReasonUpstream Reason = "upstream"
	// ReasonConnection means no HTTP response arrived (DNS, connect, TLS, timeout, cancellation).
	ReasonConnection Reason = "connection"
	// ReasonTransport means the website fetcher failed.
	ReasonTransport Reason = "transport"
	// ReasonInvalidResponse means AH answered with an unexpected shape.
	ReasonInvalidResponse Reason = "invalid_response"
	// ReasonGraphQL means AH answered a GraphQL operation with errors.
	ReasonGraphQL Reason = "graphql"
	// ReasonMutationRejected means AH did not confirm a change.
	ReasonMutationRejected Reason = "mutation_rejected"
	// ReasonTokenStorage means the token store failed.
	ReasonTokenStorage Reason = "token_storage"
	// ReasonTokenBusy means another caller held the profile lock for too long.
	ReasonTokenBusy Reason = "token_busy"
	// ReasonRedirect means the website answered with too many redirects.
	ReasonRedirect Reason = "redirect"
	// ReasonOrderProtected means a basket change was blocked to protect an existing order.
	ReasonOrderProtected Reason = "order_protected"
	// ReasonInvalidArgument means the caller supplied an invalid value; nothing was sent.
	ReasonInvalidArgument Reason = "invalid_argument"
	// ReasonConfiguration means the client was configured with an invalid value.
	ReasonConfiguration Reason = "configuration"
)

// Error is the error type of this package. Messages never contain response bodies, headers, tokens or
// URLs with secrets.
//
// Use errors.Is with the Err sentinels to test the reason, and errors.As to read the fields. A
// context error that interrupts a call is available through errors.Is(err, context.Canceled) and
// friends.
type Error struct {
	// Reason classifies the error.
	Reason Reason
	// Message is the human readable message.
	Message string
	// Status is the HTTP status of the failing response, 0 when there was none.
	Status int
	// RetryAfter is the Retry-After value of the answer; see HasRetryAfter.
	RetryAfter time.Duration
	// HasRetryAfter reports whether the answer carried a usable Retry-After value.
	HasRetryAfter bool
	// OutcomeUnknown is true when a write may or may not have been applied by AH. Read the state
	// again before retrying.
	OutcomeUnknown bool
	// Cause is the underlying error, when there is one. It is not part of Message.
	Cause error
}

// Sentinels for errors.Is, one per Reason.
var (
	// ErrAuthentication matches ReasonAuthentication.
	ErrAuthentication = &Error{Reason: ReasonAuthentication}
	// ErrAccessDenied matches ReasonAccessDenied.
	ErrAccessDenied = &Error{Reason: ReasonAccessDenied}
	// ErrNotFound matches ReasonNotFound.
	ErrNotFound = &Error{Reason: ReasonNotFound}
	// ErrRateLimited matches ReasonRateLimited.
	ErrRateLimited = &Error{Reason: ReasonRateLimited}
	// ErrUpstream matches ReasonUpstream.
	ErrUpstream = &Error{Reason: ReasonUpstream}
	// ErrConnection matches ReasonConnection.
	ErrConnection = &Error{Reason: ReasonConnection}
	// ErrTransport matches ReasonTransport.
	ErrTransport = &Error{Reason: ReasonTransport}
	// ErrInvalidResponse matches ReasonInvalidResponse.
	ErrInvalidResponse = &Error{Reason: ReasonInvalidResponse}
	// ErrGraphQL matches ReasonGraphQL.
	ErrGraphQL = &Error{Reason: ReasonGraphQL}
	// ErrMutationRejected matches ReasonMutationRejected.
	ErrMutationRejected = &Error{Reason: ReasonMutationRejected}
	// ErrTokenStorage matches ReasonTokenStorage.
	ErrTokenStorage = &Error{Reason: ReasonTokenStorage}
	// ErrTokenBusy matches ReasonTokenBusy.
	ErrTokenBusy = &Error{Reason: ReasonTokenBusy}
	// ErrRedirect matches ReasonRedirect.
	ErrRedirect = &Error{Reason: ReasonRedirect}
	// ErrOrderProtected matches ReasonOrderProtected.
	ErrOrderProtected = &Error{Reason: ReasonOrderProtected}
	// ErrInvalidArgument matches ReasonInvalidArgument.
	ErrInvalidArgument = &Error{Reason: ReasonInvalidArgument}
	// ErrConfiguration matches ReasonConfiguration.
	ErrConfiguration = &Error{Reason: ReasonConfiguration}
	// ErrTransient marks a failure of a WebsiteFetcher that is worth retrying under the read policy.
	// A fetcher wraps it in the Cause of its Error.
	ErrTransient = errors.New("transient failure")
)

// Error returns the message, or the reason for a sentinel.
func (e *Error) Error() string {
	if e.Message == "" {
		return string(e.Reason)
	}

	return e.Message
}

// Unwrap returns the cause.
func (e *Error) Unwrap() error {
	return e.Cause
}

// Is reports whether target is an Error sentinel (an Error without a message) of the same reason.
func (e *Error) Is(target error) bool {
	other, ok := target.(*Error)
	if !ok || other.Message != "" {
		return false
	}

	return other.Reason == e.Reason
}

// ReasonOf returns the reason of the first Error in the chain of err.
func ReasonOf(err error) (Reason, bool) {
	var target *Error
	if errors.As(err, &target) {
		return target.Reason, true
	}

	return "", false
}

// IsOutcomeUnknown reports whether err is an Error whose write outcome is unknown.
func IsOutcomeUnknown(err error) bool {
	var target *Error

	return errors.As(err, &target) && target.OutcomeUnknown
}

func invalidArgument(message string) *Error {
	return &Error{Reason: ReasonInvalidArgument, Message: message}
}

func malformed(outcomeUnknown bool) *Error {
	return &Error{
		Reason:         ReasonInvalidResponse,
		Message:        "AH returned an unexpected response shape. The upstream contract may have changed.",
		OutcomeUnknown: outcomeUnknown,
	}
}

func configurationError(message string) *Error {
	return &Error{Reason: ReasonConfiguration, Message: message}
}

func httpError(status int, retryAfter time.Duration, hasRetryAfter, outcomeUnknown bool) *Error {
	reason := ReasonUpstream

	switch status {
	case http.StatusUnauthorized:
		reason = ReasonAuthentication
	case http.StatusForbidden:
		reason = ReasonAccessDenied
	case http.StatusNotFound:
		reason = ReasonNotFound
	case http.StatusTooManyRequests:
		reason = ReasonRateLimited
	}

	return &Error{
		Reason:         reason,
		Message:        "AH request failed (HTTP " + strconv.Itoa(status) + ").",
		Status:         status,
		RetryAfter:     retryAfter,
		HasRetryAfter:  hasRetryAfter,
		OutcomeUnknown: outcomeUnknown,
	}
}

// interrupted converts a context or clock error that stopped a call into an Error that still
// unwraps to the original error.
func interrupted(cause error, outcomeUnknown bool) *Error {
	return &Error{
		Reason:         ReasonConnection,
		Message:        "The AH request was interrupted before it completed.",
		OutcomeUnknown: outcomeUnknown,
		Cause:          cause,
	}
}

// cancelled reports a call stopped by its context, unwrapping to both the context error and the
// error that surfaced it.
func cancelled(ctx context.Context, cause error, outcomeUnknown bool) *Error {
	return interrupted(errors.Join(ctx.Err(), cause), outcomeUnknown)
}
