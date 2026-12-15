## lightsage API-performance api-performance-config-update

Update Eval Config

### Synopsis

Update Eval Config

```
lightsage API-performance api-performance-config-update [flags]
```

### Examples

```
  lightsage API-performance api-performance-config-update
```

### Options

```
  -a, --api-base-url string             string value
      --body string                     Request body as JSON (alternative to individual flags). Can also be provided via stdin.
  -c, --custom-eval-ids string          list of values
      --default-env-profile-id string   string value
      --env-profiles string             list of values
      --env-vars string                 value
  -h, --help                            help for api-performance-config-update
  -m, --models string                   Legacy flat model selection. Prefer targets for v0.3.0.
      --operation-ids string            list of values
  -s, --source-id string                string value
  -t, --targets string                  Scheduled text/agent targets. Use frequency='manual' to keep a target available but unscheduled.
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

* [lightsage API-performance](lightsage_API-performance.md)	 - Operations for API-performance
