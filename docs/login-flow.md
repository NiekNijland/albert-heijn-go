---
title: Login flow
weight: 4
---

The library never handles your AH password. It connects an account with the one-time authorization code that AH's login page hands to its mobile app (the `appie://login-exit` redirect), and then keeps the rotating refresh token in a [token store](installation-and-setup.md#token-stores).

```go
store, _ := albertheijn.NewFileStore("var/ah-tokens", "")
client, _ := albertheijn.New(albertheijn.WithTokenStore(store))

fmt.Println(client.Auth().LoginURL())
// https://login.ah.nl/login?client_id=appie-ios&response_type=code&redirect_uri=appie%3A%2F%2Flogin-exit
```

1. Open the printed URL in your regular Chrome browser. This is AH's mobile authorization page; being signed in to `www.ah.nl` alone does not connect the client.
2. Sign in on `login.ah.nl`. If AH presents a verification challenge, complete it in the browser.
3. The login button may keep spinning even after a successful login. Desktop Chrome cannot open AH's `appie://` app link, so the page may never show a success screen.
4. In Chrome's menu, open View, Developer, JavaScript Console. Look for a message like `Failed to launch 'appie://login-exit?code=...' because the scheme does not have a registered handler.` The `code` in that message means AH issued the authorization code; the missing app handler is expected on desktop.
5. Copy only the value after `code=`, without quotation marks or any following `&...` parameters, and pass it to `Login`:

```go
if err := client.Auth().Login(ctx, "personal", code); err != nil {
	return err
}

member, err := client.ForProfile("personal")
if err != nil {
	return err
}

profile, err := member.Account().Profile(ctx) // checks that the profile works
```

Codes are short-lived and single-use. Do not paste them into chat, issue reports or command-line arguments (they end up in shell history and process listings). Read the code from a hidden prompt.

`Login` refuses a blank value and anything that contains `://` (a pasted URL instead of the code) with reason `invalid_argument`, before any request is sent.

## Refresh token import

If you already have a refresh token issued for the configured AH client:

```go
err := client.Auth().ImportRefreshToken(ctx, "personal", refreshToken)
```

The token is exchanged immediately and the rotated token pair is stored.

## Profiles and logout

`Login` and `ImportRefreshToken` take a profile name (`^[a-zA-Z0-9_-]{1,64}$`); `anonymous` is reserved for public browsing and refused. `Logout(ctx, profile)` removes only that profile's stored credentials.

## Token lifecycle

- A usable token (`ExpiresAt > now + 60 seconds`) is reused. Otherwise member profiles refresh with their refresh token (keeping the previous refresh token when AH does not send a new one) and the anonymous profile requests a new anonymous token.
- A failed refresh never downgrades a member profile to anonymous and never deletes its credentials.
- A member profile without an authenticated stored token fails with reason `authentication` ("This AH profile is not connected. Log in or import a refresh token first.").
- Refresh tokens rotate. Exactly one process must own a profile's refresh token, otherwise a rotation in one process invalidates the other's token. Acquisition, refresh and logout are serialised per profile inside the process; a caller that waits too long gets reason `token_busy`. Cross-process locking is up to a store that implements `Locker`.
- Passwords and browser cookies are never imported. Losing the token store requires reconnecting.
- `TokenSet` never prints or serialises its secrets: `fmt`, `%+v` and `encoding/json` show `[redacted]`.
