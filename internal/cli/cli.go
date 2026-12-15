// Package cli implements the pulse command line.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"

	"github.com/trinity-ai-labs/pulse/internal/check"
	"github.com/trinity-ai-labs/pulse/internal/urllist"
)

func version() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok || bi.Main.Version == "" || bi.Main.Version == "(devel)" {
		return "dev"
	}
	return bi.Main.Version
}

// Run executes pulse and returns the process exit code: 0 all URLs healthy,
// 1 at least one failed, 2 bad usage, unreadable input or output that could
// not be written.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("pulse", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print results as a JSON array")
	timeout := fs.Duration("timeout", 5*time.Second, "per-request timeout")
	concurrency := fs.Int("concurrency", 10, "maximum simultaneous requests")
	showVersion := fs.Bool("version", false, "print the version and exit")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: pulse [flags] <urls-file | ->")
		fs.PrintDefaults()
	}

	var positionals []string
	rest := args
	for {
		if err := fs.Parse(rest); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			return 2
		}
		if fs.NArg() == 0 {
			break
		}
		if i := len(rest) - fs.NArg(); i > 0 && rest[i-1] == "--" {
			// After a "--" terminator everything is positional.
			positionals = append(positionals, fs.Args()...)
			break
		}
		positionals = append(positionals, fs.Arg(0))
		rest = fs.Args()[1:]
	}

	if *showVersion {
		fmt.Fprintf(stdout, "pulse %s\n", version())
		return 0
	}
	fail := func(format string, a ...any) int {
		fmt.Fprintf(stderr, "pulse: "+format+"\n", a...)
		return 2
	}
	if *timeout <= 0 {
		return fail("--timeout must be positive")
	}
	if *concurrency < 1 {
		return fail("--concurrency must be at least 1")
	}
	if len(positionals) != 1 {
		return fail("expected exactly one URL file (or - for stdin)")
	}

	var in io.Reader = stdin
	if positionals[0] != "-" {
		f, err := os.Open(positionals[0])
		if err != nil {
			return fail("%v", err)
		}
		defer f.Close()
		in = f
	}
	entries, err := urllist.Parse(in)
	if err != nil {
		return fail("reading URLs: %v", err)
	}
	if len(entries) == 0 {
		return fail("no URLs to check")
	}

	results := check.Run(context.Background(), entries, check.Options{
		Timeout:     *timeout,
		Concurrency: *concurrency,
		UserAgent:   "pulse/" + version(),
	})

	var werr error
	if *asJSON {
		werr = writeJSON(stdout, results)
	} else {
		werr = writeTable(stdout, results)
	}
	if werr != nil {
		return fail("writing output: %v", werr)
	}
	for _, r := range results {
		if !r.OK {
			return 1
		}
	}
	return 0
}

// escapeCell makes control characters visible so a URL cannot move the
// cursor or break the columns of the table.
func escapeCell(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case !unicode.IsControl(r):
			b.WriteRune(r)
		case r < 0x80:
			fmt.Fprintf(&b, `\x%02x`, r)
		default:
			fmt.Fprintf(&b, `\u%04x`, r)
		}
	}
	return b.String()
}

func writeTable(w io.Writer, results []check.Result) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	var first error
	keep := func(_ int, err error) {
		if first == nil {
			first = err
		}
	}
	keep(fmt.Fprintln(tw, "URL\tSTATUS\tLATENCY\tRESULT"))
	for _, r := range results {
		status, latency := r.Err, "-"
		if r.Status != 0 {
			status = strconv.Itoa(r.Status)
			latency = fmt.Sprintf("%dms", r.Latency.Milliseconds())
		}
		verdict := "FAIL"
		if r.OK {
			verdict = "OK"
		}
		keep(fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", escapeCell(r.URL), status, latency, verdict))
	}
	if err := tw.Flush(); first == nil {
		first = err
	}
	return first
}

type jsonResult struct {
	URL       string `json:"url"`
	FinalURL  string `json:"final_url"`
	Status    int    `json:"status"`
	LatencyMS int64  `json:"latency_ms"`
	OK        bool   `json:"ok"`
	Error     string `json:"error"`
}

func writeJSON(w io.Writer, results []check.Result) error {
	out := make([]jsonResult, 0, len(results))
	for _, r := range results {
		jr := jsonResult{URL: r.URL, FinalURL: r.FinalURL, Status: r.Status, OK: r.OK, Error: r.Err}
		if r.Status != 0 {
			jr.LatencyMS = r.Latency.Milliseconds()
		}
		out = append(out, jr)
	}
	return json.NewEncoder(w).Encode(out)
}
