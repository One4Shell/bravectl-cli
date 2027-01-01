# bravectl

Machine-readable CLI for AI agents (and humans) to drive **Brave** through the
Chrome DevTools Protocol on `localhost:9222`. Every command prints exactly one
JSON object on stdout; errors are structured JSON on stderr.

## Prerequisites

Brave must run with remote debugging enabled:

```sh
brave-browser --remote-debugging-port=9222
```

The endpoint needs no credentials (localhost only, no secrets involved).

## Install

```sh
make build          # -> bin/bravectl
make install        # go install
make cross          # linux/darwin/windows × amd64/arm64 into dist/
```

## Configuration

| Env var | Flag | Default |
|---------|------|---------|
| BRAVECTL_API_URL | `--api-url` | `http://127.0.0.1:9222` |
| (none) | `--timeout` | `30s` |
| BRAVECTL_MAX_CHARS | `--max-chars` | `0` (unlimited) |
| BRAVECTL_MACROS | `--macros` | project file / user config |

Resolution order: flag > environment variable > default.

## Commands

```
bravectl status                       # connection check → {"ok":true,"browser":"Chrome/…"}
bravectl tabs                         # list page tabs (MRU order)
bravectl open URL                     # new tab, waits for load
bravectl go [target] URL              # navigate, waits for load
bravectl eval [target] EXPR [--await] # run JS → {"type","value"}
bravectl text [target] [--max-chars N] # visible text → {"text"}
bravectl html [target] [--max-chars N] # rendered HTML → {"html"}
bravectl shot [target] [--full --jpeg --out shot.png]
bravectl console [target] [-s N] [--level error,warning] [--max-items N]
bravectl focus [target]               # bring tab to front
bravectl close [target]               # close tab
bravectl version                      # {"version":"v0.3.0",…}
bravectl macro list|show NAME|validate|run NAME [--param k=v ...]
```

`[target]` resolution (same logic everywhere): exact tab ID, then first
URL/title substring match, then — when omitted — the most recently used page
tab.

## Output contract

- stdout is exactly one JSON document per command.
- Optional token budgeting: `--max-chars N` truncates large string fields
  (`text`, `html`, string values of `eval`, console message text) and
  `--max-items N` limits `tabs` / `console` lists. Truncation is opt-in and
  adds `truncated:true` plus `total_chars` or `total_items`; existing fields
  and default output are unchanged.
- Errors are structured on stderr: `{"ok":false,"error":{"code":"...","message":"..."}}`
  with stable codes: `not_found`, `network`, `api_error`, `eval_error`,
  `unsupported`, `internal`, `config`, `usage`, `step_failed`, `macro_failed`.
- Exit codes: `0` success (including empty results), `1` runtime/API failure,
  `2` usage error.

## Macros

Macros are named sequences of built-in commands defined in JSON. Definitions
are looked up in this order: `--macros FILE` (or `BRAVECTL_MACROS`), the nearest
`.bravectl-macros.json` walking up from the current directory to the git root,
then `$XDG_CONFIG_HOME/bravectl/macros.json` (default
`~/.config/bravectl/macros.json`). A project file replaces the user file; an
explicit path that is missing does not fall back.

```json
{
  "version": 1,
  "macros": {
    "search": {
      "description": "Open a query and read the page text",
      "steps": [
        { "args": ["open", "https://example.com/search?q={{query}}"] },
        { "args": ["text"], "continue_on_error": false }
      ]
    }
  }
}
```

`args` is the argv of one built-in command (`status`, `tabs`, `open`, `go`,
`eval`, `text`, `html`, `shot`, `console`, `focus`, `close`, `version`);
`macro` itself cannot be nested. Placeholders use `{{name}}` and are supplied
with repeatable `--param name=value` (or `-p`). Substitution happens on argv
tokens without a shell; every placeholder must be supplied and every supplied
parameter must be used. Macro execution stops at the first failed step unless
that step sets `continue_on_error: true`.

`bravectl macro run` always prints one aggregate JSON object on stdout:

```json
{"macro":"search","ok":true,"steps":[{"index":1,"command":"open","ok":true,"output":{}}],"result":{}}
```

`result` is the output of the last successful step. A failed step carries
`error`; if any step fails the command exits 1 and also prints a
`macro_failed` error on stderr with the failed steps. `macro list` returns an
empty list when no file exists; `show`, `validate`, and `run` fail with
`not_found`. Invalid definitions use `config` (exit 1); missing, extra, or
duplicate parameters use `usage` (exit 2).

## Examples for agents

```sh
bravectl status
bravectl open https://example.com
bravectl eval example.com "document.title"
# → {"type":"string","value":"Example Domain"}
bravectl text example.com
bravectl text example.com --max-chars 8000
bravectl shot example.com --out shot.png
bravectl console example.com -s 3 --level error --max-items 50
bravectl macro run search --param query=brave
bravectl macro list --macros ./macros.json
```

A thrown JS expression is a failure (exit 1, `code: eval_error`, message =
exception text). `console` captures messages from the moment of attachment;
Chrome also replays messages logged at page load.

## Development

```sh
make test     # go test ./...
make vet      # go vet ./...
```

## License

MIT
