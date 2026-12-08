---
title: Installation and setup
weight: 2
---

```bash
go get github.com/NiekNijland/albert-heijn-go
```

Go 1.24 or newer. No dependencies outside the standard library.

## Building a client

```go
client, err := albertheijn.New(
	albertheijn.WithReadAttempts(3),
	albertheijn.WithTokenStore(store),
)
```

`New` validates the options and fails with reason `configuration` before any I/O.

| Option | Default | Notes |
|---|---|---|
| `WithClientID` | `appie-ios` | 1 to 100 letters, digits, dots, underscores or hyphens |
| `WithUserAgent` | `Appie/9.28` | non-empty single line |
| `WithTimeout` | 20s | at least one second, includes the website fetcher process |
| `WithConnectTimeout` | 5s | at least one second |
| `WithReadAttempts` | 2 | clamped to 1 to 3. Writes always make one attempt |
| `WithBaseURL` | `https://api.ah.nl` | http(s) without credentials, query or fragment; a trailing slash is removed |
| `WithCurlBinary` | `curl-impersonate` | website reader only |
| `WithBrowserProfile` | `chrome142` | website reader only, 1 to 64 letters, digits, dots, underscores or hyphens |
| `WithProxy` | none | website reader only, a URL such as `http://host:8000`; it can carry credentials and is never printed |
| `WithConfig` | | replaces all of the above, start from `DefaultConfig()` |
| `WithTransport`, `WithWebsiteFetcher`, `WithTokenStore`, `WithClock` | | injectables, see [Testing](testing.md) |

## Token stores

Member profiles need their tokens to survive restarts.

- `NewMemoryStore()` is the default and loses everything on exit.
- `NewFileStore(dir, clientID)` keeps one file per profile, named by a hash of the client id and profile, in a directory with mode `0700`, written atomically with mode `0600`. Pass the client id of your configuration.
- Implement `TokenStore` (`Get`, `Put`, `Forget`) for anything else. The refresh token is a credential: encrypt it at rest when the medium needs it. The easiest way is a decorator that seals the values with an AEAD before delegating:

```go
type sealedStore struct {
	inner albertheijn.TokenStore
	aead  cipher.AEAD
}

func (s sealedStore) Put(ctx context.Context, profile string, token albertheijn.TokenSet) error {
	token.RefreshToken = seal(s.aead, token.RefreshToken)
	token.AccessToken = seal(s.aead, token.AccessToken)

	return s.inner.Put(ctx, profile, token)
}

func (s sealedStore) Get(ctx context.Context, profile string) (albertheijn.TokenSet, bool, error) {
	token, found, err := s.inner.Get(ctx, profile)
	if err != nil || !found {
		return token, found, err
	}

	token.RefreshToken, token.AccessToken = open(s.aead, token.RefreshToken), open(s.aead, token.AccessToken)

	return token, true, nil
}
```

`seal` and `open` are your own helpers (for example AES-GCM with a key from your secret manager). Errors that a store returns are reported as reason `token_storage` without the cause text of the store in the message.

Refresh tokens rotate, so exactly one process must own a profile. Inside a process the library serialises token acquisition per profile. A store may also implement the optional `Locker` interface; the library then holds its cross-process lock while it acquires, refreshes or removes tokens.

## The website reader

Only `Website().Page` needs the `curl-impersonate` binary (on `PATH` or through `WithCurlBinary`). The URL, proxy and cookie jar path are passed on its standard input as a curl config file, never in the arguments, so proxy credentials do not show up in the process list. The proxy environment variables are cleared for the process. AH blocks most pages, see the [introduction](introduction.md#the-website-reader).
