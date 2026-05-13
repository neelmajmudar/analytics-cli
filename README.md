# analytics-cli

`analytics-cli` is a read-only analytics CLI for the imagineai content-analytics backend at `https://analytics.imagineai.me`. It wraps 32 LinkedIn endpoints plus a derived `compare categories` orchestrator, printing aligned tables on a TTY and switching to JSON automatically when stdout is piped.

## Install — macOS

```bash
# Install Go if you don't have it
brew install go
# Install the CLI
go install github.com/neelmajmudar/analytics-cli/cmd/analytics-cli@latest
# Ensure ~/go/bin is on PATH (zsh)
echo 'export PATH="$HOME/go/bin:$PATH"' >> ~/.zshrc && source ~/.zshrc
# Configure (paste token from 1Password)
export ANALYTICS_API_URL="https://analytics.imagineai.me"
export ANALYTICS_API_TOKEN="<your-token>"
# Verify
analytics-cli companies list
```

## Install — Windows

```powershell
winget install --id GoLang.Go -e
go install github.com/neelmajmudar/analytics-cli/cmd/analytics-cli@latest
$env:Path = "$env:USERPROFILE\go\bin;$env:Path"
$env:ANALYTICS_API_URL = "https://analytics.imagineai.me"
$env:ANALYTICS_API_TOKEN = "<your-token>"
analytics-cli companies list
```

Note that `$env:` settings only persist for the current PowerShell session; use `setx` (one-time, opens new shells with the value) or add the assignments to your `$PROFILE` to make them permanent.

## Install — Claude Code

Paste this into a Claude Code session — Claude will run the install for you:

```
Install analytics-cli from github.com/neelmajmudar/analytics-cli:
- If `go` isn't on PATH, install it (brew on macOS, winget on Windows).
- Run `go install github.com/neelmajmudar/analytics-cli/cmd/analytics-cli@latest`.
- Add ~/go/bin (macOS) or %USERPROFILE%\go\bin (Windows) to PATH for this session.
- Set ANALYTICS_API_URL=https://analytics.imagineai.me and prompt me for ANALYTICS_API_TOKEN.
- Run `analytics-cli companies list` and show me the first 3 names.
```

For ongoing use, ask Claude things like *"using analytics-cli, compare Bilanc's top 3 categories to the global baseline (originals only)"* and it will run the right pipeline.

## Exit codes

| Code | Meaning                                                         |
|------|-----------------------------------------------------------------|
| 0    | Success                                                         |
| 2    | Bad input (missing flag, malformed arg, missing token)          |
| 3    | Backend returned an error (5xx, malformed response body)        |
| 4    | Authentication failed (401/403 from the backend)                |
| 5    | Resource not found (404)                                        |
| 7    | Network failure (DNS, connection refused, timeout)              |

## Commands

Each top-level group prints help when invoked without a subcommand. One example per group:

```powershell
analytics-cli compare categories --company-ids <id1>,<id2>
analytics-cli companies list
analytics-cli people list
analytics-cli posts list --company-ids <id>
analytics-cli analytics summary --company-ids <id>
analytics-cli analytics categories performance --company-ids <id>
```

### Headline workflow: comparing categories across companies

The flagship use case is comparing how two (or more) companies perform across post categories:

```powershell
analytics-cli compare categories --company-ids <id1>,<id2>
```

Sample output:

```
Category              Acme posts  Acme robustAvg    Globex posts  Globex robustAvg
--------------------  ----------  --------------    ------------  ----------------
product-announcement          42           38.1*             31              29.4
thought-leadership            19           12.0              58              47.6
hiring                         7            5.5*             14              11.2
```

`robustAvgEngagement` is a trimmed mean that drops the top and bottom decile of posts before averaging, so a single viral post doesn't dominate. A trailing `*` marks rows where the sample size is below the low-n threshold — treat those numbers as directional, not definitive.

## Output mode

By default the CLI prints aligned text tables when stdout is a terminal and switches to JSON automatically when stdout is piped or redirected. Two flags override that:

- `--json` forces JSON even on a TTY.
- `--compact` removes table padding, and minifies JSON when combined with `--json`.

Pipe straight into PowerShell's JSON parser:

```powershell
$env:ANALYTICS_API_URL = "https://analytics.imagineai.me"
$env:ANALYTICS_API_TOKEN = "<your-token>"
analytics-cli companies list | ConvertFrom-Json | Select-Object name, post_count
```

## Follow-ups

- **Live response schemas.** `openapi.yaml` ships with permissive `additionalProperties: true` shells for most response bodies; only `CategoryPerformanceResult` (the compare command's headline shape) is fully typed. To tighten the rest, start the `linkedin-analysis` dev server, curl each endpoint once, save the JSON under `testdata/<endpoint>.json`, refine `components.schemas`, and re-run `oapi-codegen --config oapi-codegen.yaml openapi.yaml`. The generated client is regenerated in place.
- **MCP server.** Out of scope for v1. The OpenAPI spec is structured so an MCP generator can consume it later from the same source.
