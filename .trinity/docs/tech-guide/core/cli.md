# Command line

`internal/cli.Run(args, stdin, stdout, stderr)` is the whole CLI; `main.go` passes the process streams to it and exits with its code.

- Flags: `--json`, `--timeout` (default 5s), `--concurrency` (default 10, must be at least 1), `--version`.
- Flags and the single positional (a file, or `-` for stdin) may appear in any order; arguments after `--` are always positional.
- Output is a table by default, or a JSON array of `url`, `final_url`, `status`, `latency_ms`, `ok`, `error` with `--json`.
- In table output the URL cell escapes control characters so columns stay aligned and no raw control byte (ESC included) reaches the terminal: `\t`, `\n` and `\r`, then `\xNN` for other ASCII controls and `\uNNNN` for non-ASCII controls. `--json` keeps the URL raw.
- Exit codes: 0 all healthy, 1 any URL failed (including malformed lines), 2 usage error, unreadable file, no URLs, or output that could not be written (a stdout write or flush failure prints one `pulse: writing output: <err>` line on stderr, and this takes precedence over 0 and 1); usage errors print nothing to stdout.
- The user agent is `pulse/<version>`.

See [URL list parsing](urllist.md) and [Concurrent checking](check.md).
