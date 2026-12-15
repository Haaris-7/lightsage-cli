## lightsage API-performance api-performance-evals-update

Update Eval Definition

### Synopsis

Update Eval Definition

```
lightsage API-performance api-performance-evals-update [flags]
```

### Examples

```
  lightsage API-performance api-performance-evals-update --eval-id <id>
```

### Options

```
      --body string                  Request body as JSON (alternative to individual flags). Can also be provided via stdin.
      --compare-skills               boolean flag
      --custom-prompt string         string value
      --docs-mode string             Docs behavior for this eval: default, include, or exclude. (options: default, include, exclude)
      --enabled                      boolean flag
      --env-profile-ids string       Environment profile IDs to use for this eval. Empty list clears the selection.
      --eval-id string               [required]
      --expected-behavior string     string value
  -h, --help                         help for api-performance-evals-update
  -i, --include-env-vars             Include configured environment variable names in the eval prompt.
      --mcp-enabled                  boolean flag
      --model-ids string             Model IDs to use for this eval. Empty list uses the config-level models.
  -r, --run-context string           value
      --skill-ids string             Selected skill IDs. Used when skills_mode is selected.
      --skills-mode string           options: none, all, selected
      --starting-project-id string   Starting project to clone before running the eval. Empty string clears it.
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
