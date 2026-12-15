# Changelog

## 0.1.0 - 2026-12-15

### New: `pulse`, a URL checker for scripts and CI

This is the first release of `pulse`, a small Go command that reads a list of URLs, checks each one, and tells you which are up. Install it with `go install github.com/trinity-ai-labs/pulse@latest` (requires Go 1.27 or newer). Run `pulse urls.txt` to read a file, or `pulse -` to read from stdin. The list takes one URL per line. Blank lines and lines starting with `#` are skipped.

#### Checking

`pulse` checks URLs in parallel, 10 at a time by default (`--concurrency`), and always reports them in input order. Each URL gets a `GET` request. Up to 10 redirects are followed. A URL passes when its final response is a 2xx. The `--timeout` limit (default `5s`) covers the whole redirect chain and the response body, so a slow server can't hang the run.

When a URL fails before it gets a response, `pulse` names the cause: `dns`, `tls`, `refused`, `reset`, `eof`, `timeout`, `redirects`, `bad redirect`, `unsupported scheme`, `read` or `error`. A response whose body breaks partway through counts as a failure, not as healthy. A malformed line is reported as `invalid url`, and a non-http(s) URL as `unsupported scheme`. Neither one sends a request.

#### Output and exit codes

By default `pulse` prints a table with URL, STATUS, LATENCY and RESULT columns. Control characters in a URL, such as tabs or escape sequences, appear escaped (for example `\t`), so they can't break the columns or affect your terminal. `--json` prints an array of objects with `url`, `final_url`, `status`, `latency_ms`, `ok` and `error`, and keeps URLs exactly as written.

Exit codes are designed for scripts:

- **0**: every URL passed
- **1**: at least one URL failed
- **2**: bad usage, an unreadable file, no URLs, or output that couldn't be written

If `pulse` can't write its results, it prints the reason to stderr and exits 2, so a broken pipe can't pass as a clean run. `--version` prints the version, and `-h` or `--help` prints usage.

#### Docs and project checks

The README covers installation, every flag, the output formats, exit codes and CI examples, including filtering failures with `jq`. A test checks that the sample table in the README matches real output. Every pull request now runs `go vet` and `go test`. `pulse` is released under the MIT license.
