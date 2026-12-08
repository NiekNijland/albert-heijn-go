package albertheijntest

import (
	"context"
	"errors"
	"sync"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
)

// ErrNoQueuedResponse is returned by fakes whose queue is empty.
var ErrNoQueuedResponse = errors.New("no queued fake response")

// Responder builds the reply of a FakeTransport from the request.
type Responder func(req *albertheijn.Request) (*albertheijn.Response, error)

type queuedReply struct {
	response  *albertheijn.Response
	err       error
	responder Responder
}

// FakeTransport is an albertheijn.Transport that replays queued replies in order and records every
// request, so the real client can be tested without the network. It is safe for concurrent use.
type FakeTransport struct {
	mu       sync.Mutex
	queue    []queuedReply
	requests []*albertheijn.Request
}

// NewFakeTransport creates an empty transport.
func NewFakeTransport() *FakeTransport {
	return &FakeTransport{}
}

// PushResponse queues a response.
func (t *FakeTransport) PushResponse(response *albertheijn.Response) *FakeTransport {
	return t.push(queuedReply{response: response})
}

// PushJSON queues a response with a status and a JSON body.
func (t *FakeTransport) PushJSON(status int, body string) *FakeTransport {
	return t.PushResponse(albertheijn.NewResponse(status, body).WithHeader("Content-Type", "application/json"))
}

// PushError queues a transport error.
func (t *FakeTransport) PushError(err error) *FakeTransport {
	return t.push(queuedReply{err: err})
}

// PushResponder queues a function that builds the reply from the request.
func (t *FakeTransport) PushResponder(responder Responder) *FakeTransport {
	return t.push(queuedReply{responder: responder})
}

func (t *FakeTransport) push(reply queuedReply) *FakeTransport {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.queue = append(t.queue, reply)

	return t
}

// Remaining returns the number of queued replies that were not used yet.
func (t *FakeTransport) Remaining() int {
	t.mu.Lock()
	defer t.mu.Unlock()

	return len(t.queue)
}

// Requests returns the requests received so far.
func (t *FakeTransport) Requests() []*albertheijn.Request {
	t.mu.Lock()
	defer t.mu.Unlock()

	return append([]*albertheijn.Request(nil), t.requests...)
}

// Do replays the next queued reply and records the request.
func (t *FakeTransport) Do(_ context.Context, req *albertheijn.Request) (*albertheijn.Response, error) {
	t.mu.Lock()

	var next queuedReply

	hasNext := len(t.queue) > 0
	if hasNext {
		next = t.queue[0]
		t.queue = t.queue[1:]
	}

	t.requests = append(t.requests, req)
	t.mu.Unlock()

	switch {
	case !hasNext:
		return nil, ErrNoQueuedResponse
	case next.responder != nil:
		return next.responder(req)
	case next.err != nil:
		return nil, next.err
	default:
		return next.response, nil
	}
}
