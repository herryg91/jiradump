# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Commands

```bash
make build       # go mod tidy + go build -o jiradump .
make clean       # remove binary and output/
go test ./...    # run tests
```

## Configuration

Reads from `.env` (auto-loaded) or environment variables:

| Variable | Description |
|---|---|
| `JIRA_BASE_URL` | e.g. `https://your-domain.atlassian.net` |
| `JIRA_EMAIL` | Atlassian account email |
| `JIRA_API_TOKEN` | API token from id.atlassian.com |

## Usage

```bash
./jiradump --project=LEN --board=290
./jiradump --project=LEN --board=290 --output=./output
```

Output: `./output/{PROJECT}/{ISSUE-KEY}.md` — one file per issue.

## Architecture

```
main.go                      # flag parsing, godotenv.Load(), wires everything
internal/config/config.go    # reads env vars, validates required fields
internal/dumper/dumper.go    # fetches board issues via agile REST API, writes files
internal/markdown/renderer.go # renders a jira.Issue into a markdown string
```

**Fetching flow:** `dumper.Dump` calls `fetchAllBoardIssues` which hits
`/rest/agile/1.0/board/{id}/issue` directly (go-jira v1 doesn't expose this via
a typed method), then for each issue calls `client.Issue.Get` with `expand=comments`
to get full detail before rendering.

Issues are filtered to the specified `--project` key, since a board may contain
issues from multiple projects.

The Description and Comment bodies are Jira wiki markup (as returned by API v2) —
not converted to Markdown syntax.
