package check

import (
	"context"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/trinity-ai-labs/pulse/internal/urllist"
)

func entries(urls ...string) []urllist.Entry {
	var out []urllist.Entry
	for _, u := range urls {
		out = append(out, urllist.Entry{Raw: u})
	}
	return out
}

func opts() Options {
	return Options{Timeout: 2 * time.Second, Concurrency: 1, UserAgent: "ua-test"}
}

func one(t *testing.T, u string, o Options) Result {
	t.Helper()
	return Run(context.Background(), entries(u), o)[0]
}

// Guards status/redirect semantics the CLI reports to users.
func TestStatusAndRedirects(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/ok", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc("/boom", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) })
	mux.HandleFunc("/go", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/ok", 302) })
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/loop", 302) })
	mux.HandleFunc("/hop/", func(w http.ResponseWriter, r *http.Request) {
		var n int
		fmt.Sscanf(strings.TrimPrefix(r.URL.Path, "/hop/"), "%d", &n)
		if n == 0 {
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/hop/%d", n-1), 302)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	if r := one(t, srv.URL+"/ok", opts()); !r.OK || r.Status != 200 {
		t.Fatalf("200: %+v", r)
	}
	if r := one(t, srv.URL+"/boom", opts()); r.OK || r.Status != 500 || r.Err != "" {
		t.Fatalf("500: %+v", r)
	}
	if r := one(t, srv.URL+"/go", opts()); !r.OK || r.Status != 200 || r.FinalURL != srv.URL+"/ok" {
		t.Fatalf("302: %+v", r)
	}
	if r := one(t, srv.URL+"/loop", opts()); r.Err != "redirects" {
		t.Fatalf("loop: %+v", r)
	}
	if r := one(t, srv.URL+"/hop/11", opts()); r.Err != "redirects" {
		t.Fatalf("11 hops: %+v", r)
	}
	if r := one(t, srv.URL+"/hop/10", opts()); !r.OK {
		t.Fatalf("10 hops: %+v", r)
	}
}

// Guards that the timeout covers the whole redirect chain.
func TestTimeouts(t *testing.T) {
	mux := http.NewServeMux()
	wait := func(r *http.Request, d time.Duration) {
		select {
		case <-r.Context().Done():
		case <-time.After(d):
		}
	}
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) { wait(r, 2*time.Second) })
	mux.HandleFunc("/c/", func(w http.ResponseWriter, r *http.Request) {
		var n int
		fmt.Sscanf(strings.TrimPrefix(r.URL.Path, "/c/"), "%d", &n)
		wait(r, 60*time.Millisecond)
		if n > 0 {
			http.Redirect(w, r, fmt.Sprintf("/c/%d", n-1), 302)
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	o := opts()
	o.Timeout = 100 * time.Millisecond
	if r := one(t, srv.URL+"/slow", o); r.Err != "timeout" {
		t.Fatalf("slow: %+v", r)
	}
	if r := one(t, srv.URL+"/c/3", o); r.Err != "timeout" {
		t.Fatalf("chain: %+v", r)
	}
}

// Guards that a body that fails mid-read fails the URL instead of reading as
// healthy, and that a body past the drain cap still counts as OK.
func TestBodyReadFailures(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/truncated", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.Write(make([]byte, 10))
		w.(http.Flusher).Flush()
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			conn.Close()
		}
	})
	mux.HandleFunc("/stalled", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	})
	mux.HandleFunc("/large", func(w http.ResponseWriter, r *http.Request) {
		w.Write(make([]byte, maxDrainBytes*2))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	if r := one(t, srv.URL+"/truncated", opts()); r.OK || r.Status != 0 || r.Err != "read" || r.FinalURL != "" {
		t.Fatalf("truncated: %+v", r)
	}
	o := opts()
	o.Timeout = 100 * time.Millisecond
	if r := one(t, srv.URL+"/stalled", o); r.OK || r.Status != 0 || r.Err != "timeout" {
		t.Fatalf("stalled: %+v", r)
	}
	if r := one(t, srv.URL+"/large", opts()); !r.OK || r.Status != 200 || r.Err != "" {
		t.Fatalf("large: %+v", r)
	}
}

// Guards input-order output, the concurrency cap, and the User-Agent.
func TestOrderConcurrencyUserAgent(t *testing.T) {
	var cur, max atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := cur.Add(1)
		defer cur.Add(-1)
		for {
			m := max.Load()
			if c <= m || max.CompareAndSwap(m, c) {
				break
			}
		}
		if r.URL.Path == "/0" {
			time.Sleep(150 * time.Millisecond)
		} else {
			time.Sleep(30 * time.Millisecond)
		}
		w.Header().Set("X-UA", r.UserAgent())
		w.Header().Set("X-Path", r.URL.Path)
	}))
	defer srv.Close()
	var urls []string
	for i := 0; i < 8; i++ {
		urls = append(urls, fmt.Sprintf("%s/%d", srv.URL, i))
	}
	o := opts()
	o.Concurrency = 2
	res := Run(context.Background(), entries(urls...), o)
	for i, r := range res {
		if r.URL != urls[i] || !r.OK {
			t.Fatalf("order %d: %+v", i, r)
		}
	}
	if m := max.Load(); m != 2 {
		t.Fatalf("max in flight = %d, want 2", m)
	}
	ua := make(chan string, 1)
	s2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { ua <- r.UserAgent() }))
	defer s2.Close()
	one(t, s2.URL, o)
	if got := <-ua; got != "ua-test" {
		t.Fatalf("user agent %q", got)
	}
}

// Guards that invalid entries never trigger a request.
func TestInvalidEntryMakesNoRequest(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer srv.Close()
	es := []urllist.Entry{{Raw: srv.URL + " bad", Invalid: true, Reason: "invalid url"}}
	r := Run(context.Background(), es, opts())[0]
	if r.OK || r.Status != 0 || r.Err != "invalid url" || hits.Load() != 0 {
		t.Fatalf("%+v hits=%d", r, hits.Load())
	}
}

// Guards the failure-class labels users see.
func TestClassify(t *testing.T) {
	cases := map[string]struct {
		err  error
		want string
	}{
		"dns":     {&url.Error{Err: &net.DNSError{}}, "dns"},
		"tls":     {&url.Error{Err: x509.UnknownAuthorityError{}}, "tls"},
		"refused": {&url.Error{Err: &net.OpError{Err: syscall.ECONNREFUSED}}, "refused"},
		"other":   {fmt.Errorf("boom"), "error"},
		"reset":   {&url.Error{Err: &net.OpError{Err: syscall.ECONNRESET}}, "reset"},
		"eof":     {&url.Error{Err: io.EOF}, "eof"},
		"badloc":  {fmt.Errorf("failed to parse Location header %q", "x"), "bad redirect"},
		"scheme":  {fmt.Errorf(`unsupported protocol scheme "ftp"`), "unsupported scheme"},
	}
	for name, c := range cases {
		if got := classify(c.err); got != c.want {
			t.Errorf("%s: got %q want %q", name, got, c.want)
		}
	}
}

// Guards the reasons for transport failures that would otherwise read "error".
func TestTransportReasons(t *testing.T) {
	cut := func(linger bool) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			c, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				return
			}
			if tc, ok := c.(*net.TCPConn); ok && linger {
				tc.SetLinger(0)
			}
			c.Close()
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/eof", cut(false))
	mux.HandleFunc("/reset", cut(true))
	mux.HandleFunc("/badloc", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "http://[::1")
		w.WriteHeader(http.StatusFound)
	})
	mux.HandleFunc("/ftp", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "ftp://example.invalid/", http.StatusFound)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	for path, want := range map[string][]string{
		"/eof": {"eof"}, "/reset": {"reset", "eof"},
		"/badloc": {"bad redirect"}, "/ftp": {"unsupported scheme"},
	} {
		res := Run(context.Background(), entries(srv.URL+path), Options{Timeout: 5 * time.Second, Concurrency: 1})
		ok := false
		for _, w := range want {
			ok = ok || res[0].Err == w
		}
		if !ok {
			t.Errorf("%s: got %q want one of %v", path, res[0].Err, want)
		}
	}
}
