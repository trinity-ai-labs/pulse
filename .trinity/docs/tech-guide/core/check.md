# Concurrent checking

`check.Run(ctx, entries, Options) []Result` in [check.go](../../../../internal/check/check.go) probes entries with a worker pool and returns results in input order.

`Options`: `Timeout` (per entry), `Concurrency` (values below 1 become 1), `UserAgent`. A `Timeout` of zero or less expires every check immediately, so a caller must set it.

Per entry:

- An invalid entry is not requested; its `Err` is the entry's `Reason`.
- Otherwise a GET follows at most 10 redirects, reads up to 64 KiB of the body, and records `Status`, `FinalURL` and `Latency`. `OK` is true for status 200-299.
- A failed request leaves `Err` as one of `redirects`, `timeout`, `dns`, `tls`, `refused`, or `error` for anything else.
