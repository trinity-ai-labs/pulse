# pulse

A small Go CLI that reads a list of URLs, checks each one concurrently, and reports whether it is reachable. It prints a table or JSON and sets its exit code so it drops straight into scripts and CI.

## Install

Needs Go 1.27 or newer.

```sh
go install github.com/trinity-ai-labs/pulse@latest
```

## Usage

```sh
pulse urls.txt
pulse - < urls.txt
```

Exactly one input is required: a file, or `-` for stdin. Flags may come before or after it.

The input has one URL per line. Blank lines and lines starting with `#` are ignored. A malformed line is reported as a failure with the error `invalid url`, and a URL whose scheme is not http or https is reported as a failure with the error `unsupported scheme` (no request is made).

## Flags

| Flag | Default | Meaning |
| --- | --- | --- |
| `--json` | off | Print a JSON array instead of a table |
| `--timeout` | `5s` | Time limit for each URL, covering its whole redirect chain |
| `--concurrency` | `10` | Number of URLs checked at once (must be 1 or more) |
| `--version` | | Print the version and exit |
| `-h`, `--help` | | Print usage and exit 0 |

## Behaviour

Each URL is fetched with a `GET`. Up to 10 redirects are followed. A URL is OK when the final response is a 2xx. Latency is the time until the final response arrives. A URL that fails before getting a response has the error `redirects`, `timeout`, `dns`, `tls`, `refused`, `reset`, `eof`, `bad redirect`, `unsupported scheme` (on a redirect), `read`, or a generic `error`. A body that fails to read (or times out mid-body) fails the URL with `read` (or `timeout`). Control characters in a URL are shown escaped in the table (for example `\t`) and kept as-is in JSON.

## Output

```
URL                         STATUS       LATENCY  RESULT
https://example.com         200          84ms     OK
https://example.com/broken  503          121ms    FAIL
https://slow.example.com    timeout      -        FAIL
not a url                   invalid url  -        FAIL
```

When a URL has no status, the STATUS column shows the error and LATENCY shows `-`.

With `--json`, the output is one array of objects:

```json
[
  {
    "url": "https://example.com",
    "final_url": "https://example.com/",
    "status": 200,
    "latency_ms": 84,
    "ok": true,
    "error": ""
  },
  {
    "url": "https://slow.example.com",
    "final_url": "",
    "status": 0,
    "latency_ms": 0,
    "ok": false,
    "error": "timeout"
  }
]
```

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Every URL is OK |
| 1 | At least one URL failed |
| 2 | Bad usage, unreadable file, no URLs, or output could not be written |

## CI example

```sh
pulse urls.txt || exit 1
```

```sh
if ! pulse --timeout 10s urls.txt; then
  echo "some URLs are down"
fi
```

To inspect failures with `jq`:

```sh
pulse --json urls.txt | jq '.[] | select(.ok | not)'
```

## License

MIT, see [LICENSE](LICENSE).
