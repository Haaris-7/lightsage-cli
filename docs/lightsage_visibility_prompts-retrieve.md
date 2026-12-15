## lightsage visibility prompts-retrieve

Retrieve Prompt Visibility Report

### Synopsis

Retrieve the prompt visibility report for the organization.

Mirrors the dashboard Prompts tab with an overall summary, topic rows, and
nested active prompt rows. Each row includes visibility score, visibility
rank, share of voice, average position, owned-domain citations, and prompt
runs for the selected date range. Active prompts without runs remain in the
response with `null` visibility metrics and zero counts.

```
lightsage visibility prompts-retrieve [flags]
```

### Examples

```
  lightsage visibility prompts-retrieve
```

### Options

```
  -e, --end-date string     Optional end date. Defaults to today.
  -h, --help                help for prompts-retrieve
  -s, --start-date string   Optional start date. Defaults to 30 days before the end date.
```

### Options inherited from parent commands

```
      --agent-mode                      Enable structured errors and default TOON output for AI coding agents. Automatically enabled when a known agent environment is detected (CLAUDE_CODE, CURSOR_AGENT, etc.). Use --agent-mode=false to disable.
      --color string                    Control colored output: auto (color when output is a TTY), always, or never. Respects NO_COLOR and FORCE_COLOR env vars. (default "auto")
  -d, --debug                           Log request and response diagnostics to stderr
      --dry-run                         Preview the request that would be sent without executing it (output to stderr)
  -H, --header stringArray              Set a custom HTTP request header (format: "Key: Value"). Can be specified multiple times.
      --include-headers                 Include HTTP response headers in the output
  -q, --jq string                       Filter and transform output using a jq expression (e.g., '.name', '.items[] | .id')
      --lightsage-api-key-auth string   API Key
      --no-interactive                  Disable all interactive features (auto-prompting, explorer auto-launch, TUI forms)
  -o, --output-format string            Specify the output format. Options: pretty, json, yaml, table, toon. (default "pretty")
      --server string                   Select a server by index (for indexed servers) or name (for named servers)
      --server-url string               Override the default server URL
      --timeout string                  HTTP request timeout (e.g., 30s, 5m, 100ms)
      --usage                           Print the CLI Usage schema in KDL format
```

### SEE ALSO

* [lightsage visibility](lightsage_visibility.md)	 - Operations for visibility
