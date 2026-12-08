package albertheijntest

import (
	"context"
	"testing"
	"time"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
)

// memberTokenLifetime is how long a seeded member token stays valid.
const memberTokenLifetime = 2 * time.Hour

// Harness is a real albertheijn.Client wired to fakes.
type Harness struct {
	// Client is the anonymous client.
	Client *albertheijn.Client
	// Transport replays the API responses.
	Transport *FakeTransport
	// Clock records the sleeps.
	Clock *FakeClock
	// Fetcher replays the website responses.
	Fetcher *FakeFetcher
	// Store is the in-memory token store.
	Store *albertheijn.MemoryStore
}

// NewHarness builds a client with a FakeTransport, FakeClock, FakeFetcher and in-memory store.
// Extra options are applied last and can replace any of them.
func NewHarness(tb testing.TB, opts ...albertheijn.Option) *Harness {
	tb.Helper()

	harness := &Harness{
		Transport: NewFakeTransport(),
		Clock:     NewFakeClock(),
		Fetcher:   NewFakeFetcher(),
		Store:     albertheijn.NewMemoryStore(),
	}

	base := []albertheijn.Option{
		albertheijn.WithTransport(harness.Transport),
		albertheijn.WithClock(harness.Clock),
		albertheijn.WithWebsiteFetcher(harness.Fetcher),
		albertheijn.WithTokenStore(harness.Store),
	}

	client, err := albertheijn.New(append(base, opts...)...)
	if err != nil {
		tb.Fatalf("building client: %v", err)
	}

	harness.Client = client

	return harness
}

// Member seeds an authenticated token that is valid for two hours and returns the client of the
// profile.
func (h *Harness) Member(tb testing.TB, profile, accessToken, refreshToken string) *albertheijn.Client {
	tb.Helper()

	token := albertheijn.TokenSet{
		AccessToken:   accessToken,
		RefreshToken:  refreshToken,
		ExpiresAt:     h.Clock.Now().Add(memberTokenLifetime).Unix(),
		Authenticated: true,
	}

	if err := h.Store.Put(context.Background(), profile, token); err != nil {
		tb.Fatalf("seeding token: %v", err)
	}

	client, err := h.Client.ForProfile(profile)
	if err != nil {
		tb.Fatalf("selecting profile: %v", err)
	}

	return client
}
