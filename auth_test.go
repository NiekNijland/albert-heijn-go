package albertheijn_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
	"github.com/NiekNijland/albert-heijn-go/albertheijntest"
)

func seed(t *testing.T, h *albertheijntest.Harness, token albertheijn.TokenSet) {
	t.Helper()

	mustNoError(t, h.Store.Put(background(), "personal", token))
}

func stored(t *testing.T, h *albertheijntest.Harness, profile string) (albertheijn.TokenSet, bool) {
	t.Helper()

	token, found, err := h.Store.Get(background(), profile)
	mustNoError(t, err)

	return token, found
}

func TestProfilesAreIsolated(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Member(t, "alice", "alice-secret", "alice-refresh")
	h.Member(t, "bob", "bob-secret", "bob-refresh")

	alice, _ := stored(t, h, "alice")
	bob, _ := stored(t, h, "bob")
	_, anonymousFound := stored(t, h, "anonymous")

	equal(t, alice.AccessToken, "alice-secret")
	equal(t, bob.AccessToken, "bob-secret")
	equal(t, anonymousFound, false)
}

func TestExpiredMemberTokensRotateAndPreserveAuthentication(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	seed(t, h, albertheijn.TokenSet{AccessToken: "expired", RefreshToken: "old-refresh", ExpiresAt: h.Clock.Now().Unix() - 1, Authenticated: true})
	h.Transport.PushJSON(200, `{"access_token":"new-access","refresh_token":"rotated-refresh","expires_in":7200}`)

	token, err := h.Client.Auth().Token(background(), "personal", true)
	mustNoError(t, err)

	equal(t, token.ExpiresAt, h.Clock.Now().Unix()+7200)
	equal(t, token.Authenticated, true)

	saved, _ := stored(t, h, "personal")
	equal(t, saved.RefreshToken, "rotated-refresh")

	body, _ := h.Transport.Requests()[0].JSONBody()
	refresh, _ := body.GetString("refreshToken")
	equal(t, refresh, "old-refresh")
	clientID, _ := body.GetString("clientId")
	equal(t, clientID, "appie-ios")
	equal(t, h.Transport.Requests()[0].Path(), "/mobile-auth/v1/auth/token/refresh")

	again, err := h.Client.Auth().Token(background(), "personal", true)
	mustNoError(t, err)
	equal(t, again.AccessToken, "new-access")
	equal(t, len(h.Transport.Requests()), 1)
}

func TestRefreshKeepsThePreviousRefreshTokenWhenTheResponseHasNone(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	seed(t, h, albertheijn.TokenSet{AccessToken: "expired", RefreshToken: "keep-me", Authenticated: true})
	h.Transport.PushJSON(200, refreshedBody)

	_, err := h.Client.Auth().Token(background(), "personal", true)
	mustNoError(t, err)

	saved, _ := stored(t, h, "personal")
	equal(t, saved.RefreshToken, "keep-me")
}

func TestFailedRefreshDoesNotDowngradeToAnonymousOrDeleteCredentials(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	seed(t, h, albertheijn.TokenSet{AccessToken: "expired", RefreshToken: "old-refresh", ExpiresAt: 1, Authenticated: true})
	h.Transport.PushJSON(401, `{"secret":"should-not-be-in-errors"}`)

	_, err := h.Client.Auth().Token(background(), "personal", true)

	apiErr := expectReason(t, err, albertheijn.ReasonAuthentication)
	equal(t, strings.Contains(apiErr.Message, "should-not-be-in-errors"), false)
	equal(t, apiErr.Status, 401)

	saved, _ := stored(t, h, "personal")
	equal(t, saved.RefreshToken, "old-refresh")
	equal(t, len(h.Transport.Requests()), 1)
}

func TestAnonymousAndUnconnectedProfilesCannotMutateBaskets(t *testing.T) {
	t.Parallel()

	for _, profile := range []string{"anonymous", "missing-account"} {
		t.Run(profile, func(t *testing.T) {
			t.Parallel()

			h := newHarness(t)

			client, err := h.Client.ForProfile(profile)
			mustNoError(t, err)

			_, err = client.Basket().Add(background(), 129400, 1)

			expectReason(t, err, albertheijn.ReasonAuthentication)
			equal(t, len(h.Transport.Requests()), 0)
		})
	}
}

func TestLoginStoresMemberTokensAndLogoutOnlyRemovesTheSelectedProfile(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Member(t, "other", "other-access", "other-refresh")
	h.Transport.PushJSON(200, `{"access_token":"member","refresh_token":"refresh","expires_in":7200}`)

	mustNoError(t, h.Client.Auth().Login(background(), "personal", "one-time-code"))

	token, found := stored(t, h, "personal")
	equal(t, found, true)
	equal(t, token.Authenticated, true)
	equal(t, token.RefreshToken, "refresh")

	body, _ := h.Transport.Requests()[0].JSONBody()
	code, _ := body.GetString("code")
	equal(t, code, "one-time-code")
	equal(t, h.Transport.Requests()[0].Path(), "/mobile-auth/v1/auth/token")

	mustNoError(t, h.Client.Auth().Logout(background(), "personal"))

	_, found = stored(t, h, "personal")
	equal(t, found, false)

	_, found = stored(t, h, "other")
	equal(t, found, true)
}

func TestImportRefreshTokenExchangesAndStores(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.PushJSON(200, `{"access_token":"member","refresh_token":"rotated","expires_in":7200}`)

	mustNoError(t, h.Client.Auth().ImportRefreshToken(background(), "personal", "imported"))

	token, _ := stored(t, h, "personal")
	equal(t, token.RefreshToken, "rotated")
	equal(t, token.Authenticated, true)
}

func TestLoginValidationHappensBeforeAnyRequest(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	auth := h.Client.Auth()

	cases := map[string]error{
		"anonymous profile": auth.Login(background(), "anonymous", "code"),
		"bad profile":       auth.Login(background(), "bad profile!", "code"),
		"empty profile":     auth.Login(background(), "", "code"),
		"blank code":        auth.Login(background(), "personal", " \t "),
		"url instead":       auth.Login(background(), "personal", "appie://login-exit?code=abc"),
		"import anonymous":  auth.ImportRefreshToken(background(), "anonymous", "token"),
		"import blank":      auth.ImportRefreshToken(background(), "personal", ""),
		"token bad profile": errFrom(auth.Token(background(), "x y", false)),
		"logout bad":        auth.Logout(background(), "x y"),
		"invalidate bad":    auth.Invalidate(background(), "x y", "t"),
	}

	for name, err := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			expectReason(t, err, albertheijn.ReasonInvalidArgument)
		})
	}

	equal(t, len(h.Transport.Requests()), 0)

	_, err := h.Client.ForProfile(strings.Repeat("a", 65))
	expectReason(t, err, albertheijn.ReasonInvalidArgument)
}

func errFrom(_ albertheijn.TokenSet, err error) error {
	return err
}

func TestTokenWithoutRefreshTokenAsksToReconnect(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	seed(t, h, albertheijn.TokenSet{AccessToken: "expired", Authenticated: true})

	_, err := h.Client.Auth().Token(background(), "personal", true)

	apiErr := expectReason(t, err, albertheijn.ReasonAuthentication)
	contains(t, apiErr.Message, "Reconnect")
}

func TestMemberRequirementOnTheAnonymousProfile(t *testing.T) {
	t.Parallel()

	_, err := newHarness(t).Client.Auth().Token(background(), "anonymous", true)

	expectReason(t, err, albertheijn.ReasonAuthentication)
}

func TestAnonymousTokenIsAcquiredOnceAndReused(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Transport.PushJSON(200, anonymousTokenBody)

	first, err := h.Client.Auth().Token(background(), "anonymous", false)
	mustNoError(t, err)
	second, err := h.Client.Auth().Token(background(), "anonymous", false)
	mustNoError(t, err)

	equal(t, first.AccessToken, "anon")
	equal(t, second.AccessToken, "anon")
	equal(t, first.Authenticated, false)
	equal(t, len(h.Transport.Requests()), 1)
	equal(t, h.Transport.Requests()[0].Path(), "/mobile-auth/v1/auth/token/anonymous")
}

func TestLateRejectionDoesNotExpireANewerToken(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	seed(t, h, albertheijn.TokenSet{AccessToken: "new", RefreshToken: "refresh", ExpiresAt: h.Clock.Now().Unix() + 7200, Authenticated: true})

	mustNoError(t, h.Client.Auth().Invalidate(background(), "personal", "old"))

	token, _ := stored(t, h, "personal")
	equal(t, token.Usable(h.Clock.Now()), true)

	mustNoError(t, h.Client.Auth().Invalidate(background(), "personal", "new"))

	token, _ = stored(t, h, "personal")
	equal(t, token.Usable(h.Clock.Now()), false)
	equal(t, token.AccessToken, "new")

	mustNoError(t, h.Client.Auth().Invalidate(background(), "missing", "x"))
}

func TestUsableNeedsMoreThanSixtySeconds(t *testing.T) {
	t.Parallel()

	now := time.Unix(1000, 0)

	equal(t, albertheijn.TokenSet{ExpiresAt: 1060}.Usable(now), false)
	equal(t, albertheijn.TokenSet{ExpiresAt: 1061}.Usable(now), true)
}

func TestLoginURL(t *testing.T) {
	t.Parallel()

	equal(t, newHarness(t).Client.Auth().LoginURL(),
		"https://login.ah.nl/login?client_id=appie-ios&response_type=code&redirect_uri=appie%3A%2F%2Flogin-exit")

	custom := newHarness(t, albertheijn.WithClientID("my.client_1")).Client.Auth().LoginURL()
	contains(t, custom, "client_id=my.client_1&")
}

func TestTokenSetNeverPrintsOrSerialisesSecrets(t *testing.T) {
	t.Parallel()

	token := albertheijn.TokenSet{AccessToken: "access-secret", RefreshToken: "refresh-secret", ExpiresAt: 5, Authenticated: true}
	holder := struct{ Token albertheijn.TokenSet }{token}

	encoded, err := json.Marshal(token)
	mustNoError(t, err)

	var logged strings.Builder

	slog.New(slog.NewTextHandler(&logged, nil)).Info("token", "token", token)

	outputs := make([]string, 0, 14)
	outputs = append(outputs, string(encoded), logged.String())

	for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
		outputs = append(outputs, fmt.Sprintf(verb, token), fmt.Sprintf(verb, &token), fmt.Sprintf(verb, holder))
	}

	for _, output := range outputs {
		if strings.Contains(output, "secret") {
			t.Errorf("secret leaked: %s", output)
		}
	}

	contains(t, string(encoded), `"accessToken":"[redacted]"`)
	contains(t, string(encoded), `"expiresAt":5`)
}

func TestConcurrentTokenCallsRefreshOnce(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	seed(t, h, albertheijn.TokenSet{AccessToken: "expired", RefreshToken: "refresh", Authenticated: true})

	var refreshes atomic.Int32

	h.Transport.PushResponder(func(*albertheijn.Request) (*albertheijn.Response, error) {
		refreshes.Add(1)
		time.Sleep(20 * time.Millisecond)

		return albertheijn.NewResponse(200, refreshedBody), nil
	})

	var group sync.WaitGroup

	for range 8 {
		group.Add(1)

		go func() {
			defer group.Done()

			if token, err := h.Client.Auth().Token(background(), "personal", true); err != nil || token.AccessToken != "new" {
				t.Errorf("token = %v, %v", token, err)
			}
		}()
	}

	group.Wait()
	equal(t, refreshes.Load(), int32(1))
}

type failingStore struct {
	err error
}

func (s failingStore) Get(context.Context, string) (albertheijn.TokenSet, bool, error) {
	return albertheijn.TokenSet{}, false, s.err
}

func (s failingStore) Put(context.Context, string, albertheijn.TokenSet) error { return s.err }
func (s failingStore) Forget(context.Context, string) error                    { return s.err }

func TestStoreFailuresAreReportedAsTokenStorage(t *testing.T) {
	t.Parallel()

	h := newHarness(t, albertheijn.WithTokenStore(failingStore{err: errors.New("disk on fire")}))

	_, err := h.Client.Auth().Token(background(), "anonymous", false)
	apiErr := expectReason(t, err, albertheijn.ReasonTokenStorage)
	equal(t, strings.Contains(apiErr.Message, "disk"), false)
	equal(t, errors.Is(err, albertheijn.ErrTokenStorage), true)

	expectReason(t, h.Client.Auth().Logout(background(), "personal"), albertheijn.ReasonTokenStorage)

	alreadyTyped := &albertheijn.Error{Reason: albertheijn.ReasonTokenStorage, Message: "custom"}
	typed := newHarness(t, albertheijn.WithTokenStore(failingStore{err: alreadyTyped}))
	apiErr = expectReason(t, typed.Client.Auth().Logout(background(), "personal"), albertheijn.ReasonTokenStorage)
	equal(t, apiErr.Message, "custom")

	cancelled := newHarness(t, albertheijn.WithTokenStore(failingStore{err: context.Canceled}))
	err = cancelled.Client.Auth().Logout(background(), "personal")
	expectReason(t, err, albertheijn.ReasonConnection)
	equal(t, errors.Is(err, context.Canceled), true)
}

type lockingStore struct {
	*albertheijn.MemoryStore

	mu     sync.Mutex
	events []string
	fail   error
}

func (s *lockingStore) Lock(_ context.Context, profile string) (func(), error) {
	s.record("lock " + profile)

	if s.fail != nil {
		return nil, s.fail
	}

	return func() { s.record("unlock " + profile) }, nil
}

func (s *lockingStore) record(event string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.events = append(s.events, event)
}

func TestOptionalLockerIsUsedAroundTokenOperations(t *testing.T) {
	t.Parallel()

	store := &lockingStore{MemoryStore: albertheijn.NewMemoryStore()}
	h := newHarness(t, albertheijn.WithTokenStore(store))
	h.Transport.PushJSON(200, anonymousTokenBody)

	_, err := h.Client.Auth().Token(background(), "anonymous", false)
	mustNoError(t, err)
	mustNoError(t, h.Client.Auth().Logout(background(), "anonymous"))

	equal(t, strings.Join(store.events, ","), "lock anonymous,unlock anonymous,lock anonymous,unlock anonymous")

	failing := &lockingStore{MemoryStore: albertheijn.NewMemoryStore(), fail: errors.New("no lock service")}
	broken := newHarness(t, albertheijn.WithTokenStore(failing))

	expectReason(t, broken.Client.Auth().Logout(background(), "anonymous"), albertheijn.ReasonTokenStorage)
}

func TestBusyProfileGivesTokenBusy(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	h.Client.Auth().SetLockWait(10 * time.Millisecond)

	release := make(chan struct{})
	entered := make(chan struct{})

	h.Transport.PushResponder(func(*albertheijn.Request) (*albertheijn.Response, error) {
		close(entered)
		<-release

		return albertheijn.NewResponse(200, anonymousTokenBody), nil
	})

	done := make(chan error, 1)

	go func() {
		_, err := h.Client.Auth().Token(background(), "anonymous", false)
		done <- err
	}()

	<-entered

	_, err := h.Client.Auth().Token(background(), "anonymous", false)
	expectReason(t, err, albertheijn.ReasonTokenBusy)
	equal(t, errors.Is(err, albertheijn.ErrTokenBusy), true)

	close(release)
	mustNoError(t, <-done)
}

func TestCancelledContextAbortsWaitingForTheProfileLock(t *testing.T) {
	t.Parallel()

	h := newHarness(t)
	ctx, cancel := context.WithCancel(background())

	cancel()

	err := h.Client.Auth().Logout(ctx, "personal")

	expectReason(t, err, albertheijn.ReasonConnection)
	equal(t, errors.Is(err, context.Canceled), true)
}
