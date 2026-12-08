---
title: Resilience
weight: 5
---

## Reads

A read makes up to `ReadAttempts` attempts (default 2, clamped to 1 to 3):

- Connection errors are retried after `250ms x attempt`.
- 429 and 5xx are retried only when `Retry-After` is absent or at most 2 seconds. The wait is the `Retry-After` value, or one second when it is absent. A longer `Retry-After` is returned in the error (`RetryAfter`, `HasRetryAfter`) and never slept.
- `Retry-After` is read as seconds or as an RFC 7231 HTTP date (relative to the injected clock). Dates in the past mean zero, values saturate instead of overflowing.
- A 401 on a read invalidates that exact access token and refreshes once. A GraphQL `UNAUTHENTICATED` or `UNAUTHORIZED` error behaves the same.
- HTTP redirects from the API are not followed.

## Writes are never replayed

Basket and favourite-list changes make exactly one attempt and never retry on any failure. A 401 on a write invalidates the token and fails. `Error.OutcomeUnknown` is true when the library cannot tell whether AH applied the change: connection loss, a 5xx, a malformed response or an unconfirmed mutation. Read the basket or list again before trying again.

## Cancellation and time

Every sleep goes through the injectable `Clock` and ends at once when the context ends. A cancelled call returns an `*Error` with reason `connection` that wraps the context error, so `errors.Is(err, context.Canceled)` works.

## Website pages

`Website().Page` retries transient fetcher failures (curl exit codes for connection, timeout and TLS problems) and 429 or 5xx responses with the same rules as reads. A redirect is followed only to another `https://www.ah.nl` URL without credentials or a port, at most four fetches in total; a fourth redirect gives reason `redirect`. A 403 gives `access_denied`, and a challenge page gives `access_denied` rather than an empty catalogue.

## Tokens

Token acquisition, refresh and logout are serialised per profile inside the process. A caller that waits longer than five seconds for the lock gets reason `token_busy`. Refresh tokens rotate, so one process must own a profile, see [Login flow](login-flow.md#token-lifecycle).
