package albertheijn

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode"
)

const (
	defaultLockWait   = 5 * time.Second
	endpointAnonymous = "/mobile-auth/v1/auth/token/anonymous"
	endpointExchange  = "/mobile-auth/v1/auth/token"
	endpointRefresh   = "/mobile-auth/v1/auth/token/refresh"
)

// Auth manages the tokens of profiles: login, refresh, token reuse and logout. Operations on one
// profile are serialised inside the process. Cross-process locking is the job of a store that
// implements Locker; rotating refresh tokens must otherwise have exactly one owner process.
type Auth struct {
	core     *core
	store    TokenStore
	locks    keyedLocks
	lockWait time.Duration
}

// LoginURL returns the AH authorization page. Open it in a browser, sign in, and read the one-time
// code from the appie://login-exit redirect, see the login-flow docs.
func (a *Auth) LoginURL() string {
	return "https://login.ah.nl/login?client_id=" + escapeRFC3986(a.core.cfg.ClientID) +
		"&response_type=code&redirect_uri=" + escapeRFC3986("appie://login-exit")
}

// Login exchanges the one-time code of a login for tokens and stores them under the profile. Pass
// the value after code= only, not the whole redirect URL.
func (a *Auth) Login(ctx context.Context, profile, code string) error {
	if err := assertPersonalProfile(profile); err != nil {
		return err
	}

	if blank(code) || strings.Contains(code, "://") {
		return invalidArgument("Supply the one-time code value from the AH redirect, not the full URL.")
	}

	return a.locked(ctx, profile, func() error {
		response, err := a.core.send(ctx, apiCall{
			method: http.MethodPost, path: endpointExchange,
			params: obj("clientId", a.core.cfg.ClientID, "code", code),
		})
		if err != nil {
			return err
		}

		token, err := tokenFromResponse(response, true, "", a.core.clock.Now())
		if err != nil {
			return err
		}

		return a.put(ctx, profile, token)
	})
}

// ImportRefreshToken exchanges an existing refresh token (issued for the configured client id) for
// tokens and stores them under the profile.
func (a *Auth) ImportRefreshToken(ctx context.Context, profile, refreshToken string) error {
	if err := assertPersonalProfile(profile); err != nil {
		return err
	}

	if blank(refreshToken) {
		return invalidArgument("A refresh token is required.")
	}

	return a.locked(ctx, profile, func() error {
		token, err := a.refresh(ctx, TokenSet{RefreshToken: refreshToken, Authenticated: true})
		if err != nil {
			return err
		}

		return a.put(ctx, profile, token)
	})
}

// Token returns a usable token of the profile, refreshing or re-acquiring it when needed. With
// requireMember the anonymous profile fails with ReasonAuthentication.
func (a *Auth) Token(ctx context.Context, profile string, requireMember bool) (TokenSet, error) {
	return a.token(ctx, profile, requireMember, "")
}

func (a *Auth) token(ctx context.Context, profile string, requireMember bool, rejected string) (TokenSet, error) {
	if err := ValidateProfile(profile); err != nil {
		return TokenSet{}, err
	}

	if requireMember && profile == AnonymousProfile {
		return TokenSet{}, &Error{Reason: ReasonAuthentication, Message: "Connect an AH account and select its profile for this operation."}
	}

	var result TokenSet

	err := a.locked(ctx, profile, func() error {
		var err error

		result, err = a.resolve(ctx, profile, rejected)

		return err
	})

	return result, err
}

// resolve returns a usable token of the profile, refreshing or requesting one when needed. The
// caller holds the lock of the profile.
func (a *Auth) resolve(ctx context.Context, profile, rejected string) (TokenSet, error) {
	stored, found, err := a.get(ctx, profile)
	if err != nil {
		return TokenSet{}, err
	}

	if profile != AnonymousProfile && (!found || !stored.Authenticated) {
		return TokenSet{}, &Error{Reason: ReasonAuthentication, Message: "This AH profile is not connected. Log in or import a refresh token first."}
	}

	if found && stored.Usable(a.core.clock.Now()) && (rejected == "" || stored.AccessToken != rejected) {
		return stored, nil
	}

	var token TokenSet

	if found && stored.Authenticated {
		token, err = a.refresh(ctx, stored)
	} else {
		token, err = a.anonymous(ctx)
	}

	if err != nil {
		return TokenSet{}, err
	}

	return token, a.put(ctx, profile, token)
}

// tokenForCall acquires the token of a call. Failures happen before anything is sent, so they
// never carry an unknown outcome.
func (a *Auth) tokenForCall(ctx context.Context, profile string, member bool) (TokenSet, error) {
	token, err := a.Token(ctx, profile, member)
	if err != nil {
		var apiErr *Error
		if errors.As(err, &apiErr) && apiErr.OutcomeUnknown {
			clean := *apiErr
			clean.OutcomeUnknown = false

			return TokenSet{}, &clean
		}

		return TokenSet{}, err
	}

	return token, nil
}

// Invalidate expires the stored access token of the profile when it equals the rejected token. A
// late rejection of an older token leaves a newer one alone.
func (a *Auth) Invalidate(ctx context.Context, profile, rejectedToken string) error {
	if err := ValidateProfile(profile); err != nil {
		return err
	}

	return a.locked(ctx, profile, func() error {
		token, found, err := a.get(ctx, profile)
		if err != nil || !found || token.AccessToken != rejectedToken {
			return err
		}

		token.ExpiresAt = 0

		return a.put(ctx, profile, token)
	})
}

// Logout removes the tokens of the profile and nothing else.
func (a *Auth) Logout(ctx context.Context, profile string) error {
	if err := ValidateProfile(profile); err != nil {
		return err
	}

	return a.locked(ctx, profile, func() error {
		if err := a.store.Forget(ctx, profile); err != nil {
			return wrapStorage(err)
		}

		return nil
	})
}

func (a *Auth) anonymous(ctx context.Context) (TokenSet, error) {
	response, err := a.core.send(ctx, apiCall{
		method: http.MethodPost, path: endpointAnonymous,
		params: obj("clientId", a.core.cfg.ClientID),
	})
	if err != nil {
		return TokenSet{}, err
	}

	return tokenFromResponse(response, false, "", a.core.clock.Now())
}

func (a *Auth) refresh(ctx context.Context, previous TokenSet) (TokenSet, error) {
	if previous.RefreshToken == "" {
		return TokenSet{}, &Error{Reason: ReasonAuthentication, Message: "AH credentials expired. Reconnect this profile."}
	}

	response, err := a.core.send(ctx, apiCall{
		method: http.MethodPost, path: endpointRefresh,
		params: obj("clientId", a.core.cfg.ClientID, "refreshToken", previous.RefreshToken),
	})
	if err != nil {
		return TokenSet{}, err
	}

	return tokenFromResponse(response, true, previous.RefreshToken, a.core.clock.Now())
}

func (a *Auth) get(ctx context.Context, profile string) (TokenSet, bool, error) {
	token, found, err := a.store.Get(ctx, profile)
	if err != nil {
		return TokenSet{}, false, wrapStorage(err)
	}

	return token, found, nil
}

func (a *Auth) put(ctx context.Context, profile string, token TokenSet) error {
	if err := a.store.Put(ctx, profile, token); err != nil {
		return wrapStorage(err)
	}

	return nil
}

func wrapStorage(err error) error {
	var apiErr *Error
	if errors.As(err, &apiErr) && apiErr.Reason == ReasonTokenStorage {
		return err
	}

	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return interrupted(err, false)
	}

	return &Error{Reason: ReasonTokenStorage, Message: "The AH token store failed.", Cause: err}
}

// locked runs fn while holding the in-process lock of the profile and, when the store implements
// Locker, its cross-process lock.
func (a *Auth) locked(ctx context.Context, profile string, fn func() error) error {
	waitCtx, cancel := context.WithTimeout(ctx, a.lockWait)
	defer cancel()

	release, err := a.locks.lock(waitCtx, profile)
	if err != nil {
		return a.lockFailure(ctx, err)
	}

	defer release()

	if locker, ok := a.store.(Locker); ok {
		unlock, err := locker.Lock(ctx, profile)
		if err != nil {
			return wrapStorage(err)
		}

		defer unlock()
	}

	return fn()
}

func (a *Auth) lockFailure(ctx context.Context, cause error) error {
	if ctx.Err() != nil {
		return interrupted(cause, false)
	}

	return &Error{Reason: ReasonTokenBusy, Message: "Another request is refreshing this AH profile. Try again shortly.", Cause: cause}
}

func assertPersonalProfile(profile string) error {
	if err := ValidateProfile(profile); err != nil {
		return err
	}

	if profile == AnonymousProfile {
		return invalidArgument("The anonymous profile is reserved for public browsing.")
	}

	return nil
}

// blank reports whether text is empty after trimming Unicode whitespace and NUL.
func blank(text string) bool {
	return phpTrim(text) == ""
}

func phpTrim(text string) string {
	return strings.TrimFunc(text, func(char rune) bool {
		return unicode.IsSpace(char) || char == 0 || char == '\u180e'
	})
}
