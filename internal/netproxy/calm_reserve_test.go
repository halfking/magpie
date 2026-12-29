package netproxy

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"golang.org/x/net/http2"
)

// hookPendingConn is a vendor connection whose reads can be cut (they
// end in EOF at once) and whose Close waits until it is let go. The
// wrapped HTTP/2 connection marks itself closed before it closes the
// connection and only tells net/http's state hook afterwards (the read
// loop's cleanup: closed = true, closeConn, then the hook), so a Close
// that waits leaves the connection closed with its state hook pending:
// what a vendor's connection dying under load looks like.
type hookPendingConn struct {
	net.Conn
	cut     chan struct{}
	closing chan struct{}
	release chan struct{}
	once    sync.Once
}

func (c *hookPendingConn) Read(b []byte) (int, error) {
	select {
	case <-c.cut:
		return 0, io.EOF
	default:
	}
	return c.Conn.Read(b)
}

// cutReads ends what the connection reads: the read it is blocked in
// fails at once, and every read after it sees EOF.
func (c *hookPendingConn) cutReads() {
	close(c.cut)
	c.Conn.SetReadDeadline(time.Now())
}

func (c *hookPendingConn) Close() error {
	c.once.Do(func() { close(c.closing) })
	<-c.release
	return c.Conn.Close()
}

// A connection that dies while net/http's state hook for it is still
// pending must not wedge the call calmPool makes under its own lock.
// x/net v0.56.0's ClientConn.reserveNewRequest held the wrapped
// connection's mutex across http.ClientConn.Reserve, whose state hook
// locked that mutex again (golang/go#80680): one such call never
// returned, and it held calmPool's mutex, so every request to that host
// waited on it until the gateway was restarted.
func TestReserveOnAConnWhoseStateHookIsPendingDoesNotFreezeThePool(t *testing.T) {
	srv, _ := slowH2(t, 0)
	addr := srv.Listener.Addr().String()
	tr := &http.Transport{ForceAttemptHTTP2: true, TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	if err := CalmHTTP2(tr); err != nil {
		t.Fatal(err)
	}
	// Closing the transport's idle connections is waited for with a
	// bound: a frozen pool (what this test guards against) never
	// returns from it, and the test has failed by then.
	t.Cleanup(func() {
		done := make(chan struct{})
		go func() {
			defer close(done)
			tr.CloseIdleConnections()
		}()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
		}
	})

	var mu sync.Mutex
	var held []*hookPendingConn
	tr.DialContext = func(ctx context.Context, network, to string) (net.Conn, error) {
		c, err := (&net.Dialer{}).DialContext(ctx, network, to)
		if err != nil {
			return nil, err
		}
		h := &hookPendingConn{Conn: c, cut: make(chan struct{}), closing: make(chan struct{}), release: make(chan struct{})}
		mu.Lock()
		held = append(held, h)
		mu.Unlock()
		return h, nil
	}
	t.Cleanup(func() {
		mu.Lock()
		for _, h := range held {
			close(h.release)
		}
		mu.Unlock()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if got, err := calmAsk(tr, ctx, "https://"+addr+"/turn"); err != nil || got != "HTTP/2.0" {
		t.Fatalf("the first request: %q, %v; want HTTP/2.0", got, err)
	}

	mu.Lock()
	if len(held) != 1 {
		mu.Unlock()
		t.Fatalf("%d connections dialled for one request; want one", len(held))
	}
	h := held[0]
	mu.Unlock()

	v, ok := calmed.Load(tr)
	if !ok {
		t.Fatal("the transport is not calmed")
	}
	p := v.(*calmPool)
	var cc *http2.ClientConn
	p.mu.Lock()
	for _, cs := range p.conns {
		for _, c := range cs {
			cc = c.cc
		}
	}
	p.mu.Unlock()
	if cc == nil {
		t.Fatal("the pool kept no connection to the vendor")
	}

	// the vendor's connection dies, and the connection's Close (so its
	// state hook) is still pending
	h.cutReads()
	select {
	case <-h.closing:
	case <-time.After(10 * time.Second):
		t.Fatal("the connection was never closed after its reads ended")
	}

	// what GetClientConn does for a connection it is about to hand out
	reserved := make(chan bool, 1)
	go func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		reserved <- cc.ReserveNewRequest()
	}()
	select {
	case <-reserved:
	case <-time.After(10 * time.Second):
		t.Fatal("ReserveNewRequest on a connection whose state hook is pending never returned: the pool is frozen for every request to this host")
	}

	// and the pool answers the next request
	req, err := http.NewRequest(http.MethodGet, "https://"+addr+"/turn", nil)
	if err != nil {
		t.Fatal(err)
	}
	answered := make(chan error, 1)
	go func() {
		_, err := p.GetClientConn(req, addr)
		answered <- err
	}()
	select {
	case err := <-answered:
		if err != http2.ErrNoCachedConn {
			t.Fatalf("GetClientConn on a dead connection: %v; want %v", err, http2.ErrNoCachedConn)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("GetClientConn never returned after a connection died")
	}
}

// Requests that take a kept connection while others on it end never lock
// the vendor's pool. x/net before 0.58 built with Go 1.27 did: Reserve ran
// the connection's state hook under the lock the hook takes, inside
// GetClientConn, and every later request to that host waited for good
// (golang/go#80680; #7168, #8584). Go 1.26 doesn't build that path, so
// there this passes on the old x/net too.
func TestCalmPoolTakesConnectionsWhileOthersEnd(t *testing.T) {
	srv, _ := slowH2(t, time.Millisecond)
	// Not calmTransport: its cleanup closes idle connections, which waits
	// on the same lock when it is held.
	tr := &http.Transport{ForceAttemptHTTP2: true, TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	if err := CalmHTTP2(tr); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	done := make(chan struct{})
	errs := make(chan error, 32)
	go func() {
		defer close(done)
		var wg sync.WaitGroup
		for range 32 {
			wg.Go(func() {
				for range 60 {
					if _, err := calmAsk(tr, ctx, srv.URL); err != nil {
						errs <- err
						return
					}
				}
			})
		}
		wg.Wait()
	}()
	select {
	case <-done:
	case <-time.After(time.Minute):
		t.Fatal("the pool is locked: requests still wait after a minute")
	}
	tr.CloseIdleConnections()
	select {
	case err := <-errs:
		t.Fatal(err)
	default:
	}
}
