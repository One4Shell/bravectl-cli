# bravectl

Machine-readable CLI for AI agents (and humans) to drive **Brave** through the
Chrome DevTools Protocol on `localhost:9222`. Output is a stable machine API:
`--json` on every data command, structured errors on stderr, semantic exit codes.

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

Resolution order: flag > environment variable > default.

## Commands

```
bravectl
├── browser                      # GET /json/version
├── tabs
│   ├── list [--type page]       # list targets (MRU order)
│   ├── new --url U              # open tab (PUT, GET fallback)
│   ├── close <target>|--last    # close tab
│   └── activate <target>        # focus tab
└── page
    ├── navigate [t] --url U [--wait]   # Page.navigate + load wait
    ├── eval [t] --expr JS [--await]    # Runtime.evaluate (returnByValue)
    ├── text [t]                        # document.body.innerText
    ├── html [t]                        # document.documentElement.outerHTML
    ├── screenshot [t] [--out F] [--format png|jpeg] [--full-page]
    └── console [t] [--seconds N] [--level error,warning]
```

`<target>` resolution (same logic everywhere): exact target ID, then first
URL/title substring match, then — when omitted — the most recently used page
tab.

## Output contract

- Every data command supports `--json`: stdout is exactly one JSON document.
- Errors are structured on stderr: `{"ok":false,"error":{"code":"...","message":"..."}}`
  with stable codes: `invalid_argument`, `not_found`, `network`, `api_error`,
  `eval_error`, `unsupported`, `internal`.
- Exit codes: `0` success (including empty results), `1` runtime/API failure,
  `2` usage error, `130` SIGINT.
- Piped/non-TTY output and `NO_COLOR` are always ANSI-free.
- Each command's `--help` documents its exact JSON shape with a sample.

## Examples for agents

```sh
bravectl browser --json
bravectl tabs list --type page --json
bravectl page navigate example.com --url https://example.com/ --json
bravectl page eval example.com --expr "document.title" --json
# → {"target_id":"...","expression":"document.title","type":"string","value":"Example Domain"}
bravectl page text example.com --json
bravectl page screenshot example.com --out shot.png --json
bravectl page console example.com --seconds 3 --level error --json
```

A thrown JS expression is a failure (exit 1, `code: eval_error`, message =
exception text). `page console` captures messages from the moment of
attachment; Chrome also replays messages logged at page load.

## Development

```sh
make test     # go test ./...
make vet      # go vet ./...
```

## License

MIT
