// Package urllist parses a list of URLs, one per line.
package urllist

import (
	"bufio"
	"io"
	"net/url"
	"strings"
)

// Entry is one URL line. Invalid entries keep their position in the list.
type Entry struct {
	Raw     string
	Invalid bool
	Reason  string
}

// Parse reads URLs from r, skipping blank and # comment lines.
func Parse(r io.Reader) ([]Entry, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	var out []Entry
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		e := Entry{Raw: line}
		if reason := validate(line); reason != "" {
			e.Invalid, e.Reason = true, reason
		}
		out = append(out, e)
	}
	return out, sc.Err()
}

func validate(line string) string {
	u, err := url.Parse(line)
	if err != nil || u.Scheme == "" {
		return "invalid url"
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
	default:
		return "unsupported scheme"
	}
	if u.Hostname() == "" {
		return "invalid url"
	}
	return ""
}
