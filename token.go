package albertheijn

import (
	"strconv"
	"time"
)

const (
	redacted          = "[redacted]"
	tokenExpiryMargin = 60 * time.Second
)

// TokenSet holds the tokens of one profile. It never prints or serialises its secrets: every
// formatting verb, JSON encoding and slog output shows [redacted] instead of the tokens.
type TokenSet struct {
	// AccessToken is the bearer token.
	AccessToken string
	// RefreshToken is the rotating refresh token, empty when there is none.
	RefreshToken string
	// ExpiresAt is the expiry of the access token in unix seconds.
	ExpiresAt int64
	// Authenticated is true for tokens of a connected account and false for anonymous tokens.
	Authenticated bool
}

// Usable reports whether the access token is valid for more than 60 seconds at now.
func (t TokenSet) Usable(now time.Time) bool {
	return t.ExpiresAt > now.Add(tokenExpiryMargin).Unix()
}

// String shows the expiry and the authenticated flag only.
func (t TokenSet) String() string {
	return "albertheijn.TokenSet{AccessToken: " + redacted + ", RefreshToken: " + redacted +
		", ExpiresAt: " + strconv.FormatInt(t.ExpiresAt, 10) +
		", Authenticated: " + strconv.FormatBool(t.Authenticated) + "}"
}

// GoString is the same as String.
func (t TokenSet) GoString() string {
	return t.String()
}

// MarshalJSON encodes the token set with its secrets redacted.
func (t TokenSet) MarshalJSON() ([]byte, error) {
	return marshalPlain(struct {
		AccessToken   string `json:"accessToken"`
		RefreshToken  string `json:"refreshToken"`
		ExpiresAt     int64  `json:"expiresAt"`
		Authenticated bool   `json:"authenticated"`
	}{redacted, redacted, t.ExpiresAt, t.Authenticated})
}

// tokenFromResponse reads an AH token response. The previous refresh token is kept when the
// response has none.
func tokenFromResponse(data *Object, authenticated bool, previous string, now time.Time) (TokenSet, error) {
	access, err := requiredString(valueOf(data, "access_token"))
	if err != nil {
		return TokenSet{}, err
	}

	refresh := previous

	if value := valueOf(data, "refresh_token"); value != nil {
		if refresh, err = requiredString(value); err != nil {
			return TokenSet{}, err
		}
	}

	expiresIn, err := requiredInt(valueOf(data, "expires_in"), 1)
	if err != nil {
		return TokenSet{}, err
	}

	return TokenSet{
		AccessToken:   access,
		RefreshToken:  refresh,
		ExpiresAt:     now.Unix() + int64(expiresIn),
		Authenticated: authenticated,
	}, nil
}
