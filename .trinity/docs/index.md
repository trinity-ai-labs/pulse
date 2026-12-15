# pulse

pulse is a Go CLI (module `github.com/trinity-ai-labs/pulse`) that checks whether a list of URLs is reachable. The core packages exist; `main.go` only prints a usage line.

## Rules

- [Tests](rules/tests.md)

## Guide

- [URL list parsing](tech-guide/core/urllist.md)
- [Concurrent checking](tech-guide/core/check.md)

## Commands

- `go build ./...`
- `go vet ./...`
- `go test ./...`
- `gofmt -l .` lists unformatted files.
