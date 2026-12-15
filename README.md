# pulse

A Go CLI that checks whether a list of URLs is reachable.

    pulse [flags] <urls-file | ->

Flags: `--json` (JSON array output), `--timeout` (per-request, default 5s), `--concurrency` (default 10), `--version`. Flags may come before or after the file; `-` reads stdin.

Exit codes: 0 all URLs healthy, 1 at least one failed, 2 bad usage or unreadable input.

Example (run): `pulse urls.txt` with an unreachable URL prints

    URL                 STATUS   LATENCY  RESULT
    http://127.0.0.1:1  refused  -        FAIL

and exits 1. With `--json` each result has `url`, `final_url`, `status`, `latency_ms`, `ok`, `error`.
