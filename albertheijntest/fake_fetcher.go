package albertheijntest

import (
	"context"
	"net/http"
	"sync"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
)

type queuedFetch struct {
	response albertheijn.FetchResponse
	err      error
}

// FakeFetcher is an albertheijn.WebsiteFetcher that replays queued replies and records every
// request. It is safe for concurrent use.
type FakeFetcher struct {
	mu       sync.Mutex
	queue    []queuedFetch
	requests []albertheijn.FetchRequest
}

// NewFakeFetcher creates an empty fetcher.
func NewFakeFetcher() *FakeFetcher {
	return &FakeFetcher{}
}

// PushResponse queues a response.
func (f *FakeFetcher) PushResponse(response albertheijn.FetchResponse) *FakeFetcher {
	return f.push(queuedFetch{response: response})
}

// PushHTML queues a 200 text/html response with the body.
func (f *FakeFetcher) PushHTML(body string) *FakeFetcher {
	return f.PushResponse(albertheijn.FetchResponse{Status: http.StatusOK, ContentType: "text/html; charset=utf-8", Body: body})
}

// PushRedirect queues a 302 response to the target.
func (f *FakeFetcher) PushRedirect(target string) *FakeFetcher {
	return f.PushResponse(albertheijn.FetchResponse{Status: http.StatusFound, RedirectURL: target, ContentType: "text/html"})
}

// PushError queues a fetcher error.
func (f *FakeFetcher) PushError(err error) *FakeFetcher {
	return f.push(queuedFetch{err: err})
}

func (f *FakeFetcher) push(reply queuedFetch) *FakeFetcher {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.queue = append(f.queue, reply)

	return f
}

// Requests returns the requests received so far.
func (f *FakeFetcher) Requests() []albertheijn.FetchRequest {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]albertheijn.FetchRequest(nil), f.requests...)
}

// Fetch replays the next queued reply and records the request.
func (f *FakeFetcher) Fetch(_ context.Context, req albertheijn.FetchRequest) (albertheijn.FetchResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.requests = append(f.requests, req)

	if len(f.queue) == 0 {
		return albertheijn.FetchResponse{}, ErrNoQueuedResponse
	}

	next := f.queue[0]
	f.queue = f.queue[1:]

	return next.response, next.err
}
