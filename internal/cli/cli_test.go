package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/trinity-ai-labs/pulse/internal/check"
)

type failReader struct{ t *testing.T }

func (f failReader) Read([]byte) (int, error) { f.t.Fatal("stdin read"); return 0, nil }

func run(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := Run(args, strings.NewReader(stdin), &out, &errb)
	return code, out.String(), errb.String()
}

func writeList(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "urls.txt")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestExitCodesAndStdin(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer ok.Close()
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }))
	defer bad.Close()

	if c, _, _ := run(t, "", writeList(t, ok.URL+"\n")); c != 0 {
		t.Fatalf("200 exit %d", c)
	}
	if c, _, _ := run(t, "", writeList(t, bad.URL+"\n")); c != 1 {
		t.Fatalf("500 exit %d", c)
	}
	c, out, _ := run(t, "# c\n\n"+ok.URL+"\nnot a url\n", "-")
	if c != 1 {
		t.Fatalf("malformed exit %d", c)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 || !strings.HasSuffix(lines[1], "OK") || !strings.HasSuffix(lines[2], "FAIL") {
		t.Fatalf("table:\n%s", out)
	}
}

var colSplit = regexp.MustCompile(`\s{2,}`)

func cols(line string) []string { return colSplit.Split(strings.TrimSpace(line), -1) }

func tableLines(out string) []string { return strings.Split(strings.TrimRight(out, "\n"), "\n") }

func TestTableHeader(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	_, out, _ := run(t, "", writeList(t, srv.URL+"\n"))
	got := cols(tableLines(out)[0])
	want := []string{"URL", "STATUS", "LATENCY", "RESULT"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("header %q", got)
	}
}

func TestFlagOrderAndTable(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer ok.Close()
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }))
	defer bad.Close()
	urls := []string{ok.URL, bad.URL, "not a url"}
	f := writeList(t, strings.Join(urls, "\n")+"\n")

	c1, o1, _ := run(t, "", f, "--json")
	c2, o2, _ := run(t, "", "--json", f)
	if c1 != c2 || c1 != 1 {
		t.Fatalf("codes %d %d", c1, c2)
	}
	var a, b []map[string]any
	if err := json.Unmarshal([]byte(o1), &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(o2), &b); err != nil {
		t.Fatal(err)
	}
	if len(a) != len(urls) || len(b) != len(urls) {
		t.Fatalf("%s %s", o1, o2)
	}
	for i := range a {
		if a[i]["url"] != urls[i] || b[i]["url"] != urls[i] {
			t.Fatalf("order %d: %v %v", i, a[i], b[i])
		}
		for _, m := range []map[string]any{a[i], b[i]} {
			if _, ok := m["latency_ms"].(float64); !ok {
				t.Fatalf("latency_ms missing or not a number: %v", m)
			}
			delete(m, "latency_ms")
		}
		if !reflect.DeepEqual(a[i], b[i]) {
			t.Fatalf("row %d: %v vs %v", i, a[i], b[i])
		}
	}

	_, t1, _ := run(t, "", f, "--timeout", "5s")
	_, t2, _ := run(t, "", "--timeout", "5s", f)
	l1, l2 := tableLines(t1), tableLines(t2)
	if len(l1) != len(urls)+1 || len(l2) != len(l1) {
		t.Fatalf("rows:\n%s\n%s", t1, t2)
	}
	for i := range l1 {
		c1, c2 := cols(l1[i]), cols(l2[i])
		if len(c1) != 4 || len(c2) != 4 {
			t.Fatalf("row %d: %q %q", i, c1, c2)
		}
		for _, k := range []int{0, 1, 3} {
			if c1[k] != c2[k] {
				t.Fatalf("row %d col %d: %q vs %q", i, k, c1[k], c2[k])
			}
		}
	}
}

// Guards the README's sample output against drifting from the real table.
func TestReadmeOutputBlock(t *testing.T) {
	rows := []check.Result{
		{URL: "https://example.com", Status: 200, Latency: 84 * time.Millisecond, OK: true},
		{URL: "https://example.com/broken", Status: 503, Latency: 121 * time.Millisecond},
		{URL: "https://slow.example.com", Err: "timeout"},
		{URL: "not a url", Err: "invalid url"},
	}
	var buf bytes.Buffer
	if err := writeTable(&buf, rows); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile("(?s)## Output\n\n```\n(.*?)```").FindSubmatch(b)
	if m == nil {
		t.Fatal("no fenced block under ## Output")
	}
	if string(m[1]) != buf.String() {
		t.Fatalf("README block differs; rendered output:\n%s", buf.String())
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

// Guards that an unwritable stdout exits 2 with one stderr line, not 0 or 1.
func TestWriteFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	f := writeList(t, srv.URL+"\n")
	for name, args := range map[string][]string{"table": {f}, "json": {"--json", f}} {
		var errb bytes.Buffer
		code := Run(args, strings.NewReader(""), failWriter{}, &errb)
		if code != 2 || errb.Len() == 0 || strings.Count(errb.String(), "\n") != 1 {
			t.Errorf("%s: code %d stderr %q", name, code, errb.String())
		}
	}
}

func TestJSONShapeRedirect(t *testing.T) {
	var target *httptest.Server
	target = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer target.Close()
	redir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer redir.Close()
	_, out, _ := run(t, "", "--json", writeList(t, redir.URL+"\nbogus\n"))
	var got []map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil || len(got) != 2 {
		t.Fatalf("%v %s", err, out)
	}
	for _, o := range got {
		if len(o) != 6 {
			t.Fatalf("keys: %v", o)
		}
		for _, k := range []string{"url", "final_url", "status", "latency_ms", "ok", "error"} {
			if _, ok := o[k]; !ok {
				t.Fatalf("missing %s", k)
			}
		}
	}
	if got[0]["url"] != redir.URL || got[0]["final_url"] != target.URL {
		t.Fatalf("redirect: %v", got[0])
	}
}

func TestTimeoutRow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer srv.Close()
	c, out, _ := run(t, "", "--timeout", "50ms", writeList(t, srv.URL+"\n"))
	row := cols(tableLines(out)[1])
	if c != 1 || len(row) != 4 || row[1] != "timeout" || row[2] != "-" || row[3] != "FAIL" {
		t.Fatalf("%d %q", c, row)
	}
}

func TestUsageErrors(t *testing.T) {
	f := writeList(t, "http://127.0.0.1:1\n")
	cases := map[string][]string{
		"missing file":  {filepath.Join(t.TempDir(), "nope")},
		"no positional": {},
		"two":           {f, f},
		"unknown flag":  {"--bogus", f},
		"concurrency 0": {"--concurrency", "0", f},
		"bad timeout":   {"--timeout", "nope", f},
		"zero timeout":  {"--timeout", "0", f},
		"neg timeout":   {"--timeout", "-1s", f},
		"comment only":  {writeList(t, "# only\n\n")},
	}
	for name, args := range cases {
		c, out, errs := run(t, "", args...)
		if c != 2 || out != "" || errs == "" {
			t.Errorf("%s: code %d out %q err %q", name, c, out, errs)
		}
	}
}

func TestConcurrencyLimit(t *testing.T) {
	var cur, max atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := cur.Add(1)
		for {
			m := max.Load()
			if n <= m || max.CompareAndSwap(m, n) {
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
		cur.Add(-1)
	}))
	defer srv.Close()
	list := strings.Repeat(srv.URL+"\n", 6)
	if c, _, _ := run(t, "", "--concurrency", "2", writeList(t, list)); c != 0 {
		t.Fatalf("exit %d", c)
	}
	if m := max.Load(); m > 2 {
		t.Fatalf("max in flight %d", m)
	}
}

func TestVersionAndUserAgent(t *testing.T) {
	var out bytes.Buffer
	if c := Run([]string{"--version"}, failReader{t}, &out, &bytes.Buffer{}); c != 0 {
		t.Fatalf("exit %d", c)
	}
	if !regexp.MustCompile(`^pulse \S+\n$`).MatchString(out.String()) {
		t.Fatalf("version %q", out.String())
	}
	var ua atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua.Store(r.UserAgent())
	}))
	defer srv.Close()
	run(t, "", writeList(t, srv.URL+"\n"))
	want := "pulse/" + strings.TrimSpace(strings.TrimPrefix(out.String(), "pulse "))
	if ua.Load() != want {
		t.Fatalf("ua %v want %s", ua.Load(), want)
	}
}

// Guards the terminal: a control character in a URL must never reach the
// table raw, while JSON keeps the original bytes.
func TestTableEscapesControlChars(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer ok.Close()
	cut := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, _, _ := w.(http.Hijacker).Hijack()
		c.Close()
	}))
	defer cut.Close()
	tab, esc := "foo\tbar baz", "a\x1bb"
	f := writeList(t, strings.Join([]string{tab, esc, ok.URL, cut.URL}, "\n")+"\n")

	_, out, _ := run(t, "", f)
	for _, b := range []byte(out) {
		if (b < 0x20 && b != '\n') || b == 0x7f {
			t.Fatalf("raw control byte %#x in table:\n%q", b, out)
		}
	}
	lines := tableLines(out)
	if !strings.HasPrefix(lines[1], `foo\tbar baz`) || !strings.HasPrefix(lines[2], `a\x1bb`) {
		t.Fatalf("cells not escaped:\n%s", out)
	}
	off := strings.Index(lines[0], "STATUS")
	for _, l := range lines[1:] {
		if len(l) <= off || l[off-1] != ' ' || l[off] == ' ' {
			t.Errorf("STATUS column misaligned in %q", l)
		}
	}
	if !strings.Contains(lines[4], "eof") {
		t.Errorf("eof reason missing: %q", lines[4])
	}

	_, js, _ := run(t, "", f, "--json")
	var rows []map[string]any
	if err := json.Unmarshal([]byte(js), &rows); err != nil {
		t.Fatal(err)
	}
	if rows[0]["url"] != tab || rows[1]["url"] != esc || rows[3]["error"] != "eof" {
		t.Errorf("json rows: %v", rows)
	}
}
