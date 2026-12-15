# pulse

pulse is a Go CLI (module `github.com/trinity-ai-labs/pulse`) that checks whether a list of URLs is reachable. The core packages exist; `main.go` calls the CLI.

## Rules

- [Tests](rules/tests.md)

## Guide

- [URL list parsing](tech-guide/core/urllist.md)
- [Concurrent checking](tech-guide/core/check.md)
- [Command line](tech-guide/core/cli.md)

## CI

Two GitHub Actions workflows in `.github/workflows/` each run `go vet ./...` then `go test ./...`, with Go taken from `go.mod`:

- `checks.yml` ("Checks") runs on every pull request.
- `trinity-gate.yml` ("Trinity gate") runs only on manual dispatch. The optional `runs_on` input picks the runner label and defaults to `ubuntu-latest`.

## Commands

- `go build ./...`
- `go vet ./...`
- `go test ./...`
- `gofmt -l .` lists unformatted files.
