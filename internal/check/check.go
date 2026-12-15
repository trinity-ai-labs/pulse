// Package check probes URLs concurrently and reports their status.
package check

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/trinity-ai-labs/pulse/internal/urllist"
)

const maxRedirects = 10

// maxDrainBytes caps how much of a response body is read. The cap is
// deliberate: pulse checks reachability, not content, so a body larger than
// the cap is not read past it and still counts as OK.
const maxDrainBytes = 64 << 10

var errTooManyRedirects = errors.New("too many redirects")

// Options configures Run.
type Options struct {
	Timeout     time.Duration
	Concurrency int
	UserAgent   string
}

// Result is the outcome for one entry.
type Result struct {
	URL      string
	FinalURL string
	Status   int
	Latency  time.Duration
	OK       bool
	Err      string
}

// Run checks every entry and returns results in input order.
func Run(ctx context.Context, entries []urllist.Entry, opt Options) []Result {
	n := opt.Concurrency
	if n < 1 {
		n = 1
	}
	client := &http.Client{
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			if len(via) > maxRedirects {
				return errTooManyRedirects
			}
			return nil
		},
	}
	results := make([]Result, len(entries))
	idx := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < n; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range idx {
				results[i] = checkOne(ctx, client, entries[i], opt)
			}
		}()
	}
	for i := range entries {
		idx <- i
	}
	close(idx)
	wg.Wait()
	return results
}

func checkOne(parent context.Context, client *http.Client, e urllist.Entry, opt Options) Result {
	res := Result{URL: e.Raw}
	if e.Invalid {
		res.Err = e.Reason
		return res
	}
	ctx, cancel := context.WithTimeout(parent, opt.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, e.Raw, nil)
	if err != nil {
		res.Err = "invalid url"
		return res
	}
	req.Header.Set("User-Agent", opt.UserAgent)
	start := time.Now()
	resp, err := client.Do(req)
	res.Latency = time.Since(start)
	if err != nil {
		res.Err = classify(err)
		return res
	}
	defer resp.Body.Close()
	if _, err := io.Copy(io.Discard, io.LimitReader(resp.Body, maxDrainBytes)); err != nil {
		if classify(err) == "timeout" {
			res.Err = "timeout"
		} else {
			res.Err = "read"
		}
		return res
	}
	res.Status = resp.StatusCode
	res.FinalURL = resp.Request.URL.String()
	res.OK = res.Status >= 200 && res.Status < 300
	return res
}

func classify(err error) string {
	var (
		dnsErr   *net.DNSError
		netErr   net.Error
		certVer  *tls.CertificateVerificationError
		unknown  x509.UnknownAuthorityError
		hostname x509.HostnameError
		invalid  x509.CertificateInvalidError
		recHdr   tls.RecordHeaderError
	)
	switch {
	case errors.Is(err, errTooManyRedirects):
		return "redirects"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return "timeout"
	case errors.As(err, &dnsErr):
		return "dns"
	case errors.As(err, &certVer), errors.As(err, &unknown), errors.As(err, &hostname),
		errors.As(err, &invalid), errors.As(err, &recHdr):
		return "tls"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "refused"
	case errors.Is(err, syscall.ECONNRESET):
		return "reset"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "eof"
	// net/http builds the next two with fmt.Errorf, so there is no typed
	// error to match and the text is all that identifies them.
	case strings.Contains(err.Error(), "failed to parse Location header"):
		return "bad redirect"
	case strings.Contains(err.Error(), "unsupported protocol scheme"):
		return "unsupported scheme"
	}
	return "error"
}
