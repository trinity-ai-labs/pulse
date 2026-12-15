# URL list parsing

`urllist.Parse(r io.Reader) ([]Entry, error)` in [urllist.go](../../../../internal/urllist/urllist.go) reads one URL per line. Lines are trimmed; blank lines and lines starting with `#` are skipped. Lines up to 1 MiB are accepted.

Every other line yields an `Entry{Raw, Invalid, Reason}` in input order. A line is invalid, and kept in place, with reason:

- `invalid url` when it fails to parse, has no scheme, or has no hostname;
- `unsupported scheme` when the scheme is not `http` or `https` (case-insensitive).

Results feed [concurrent checking](check.md).
