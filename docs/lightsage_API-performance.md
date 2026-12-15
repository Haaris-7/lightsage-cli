## lightsage API-performance

Operations for API-performance

### Synopsis

Operations for API-performance

```
lightsage API-performance [flags]
```

### Options

```
  -h, --help   help for API-performance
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

* [lightsage](lightsage.md)	 - Lightsage Public API: Public API for Lightsage CLI and external integrations
* [lightsage API-performance api-performance-actions-list](lightsage_API-performance_api-performance-actions-list.md)	 - List Actions
* [lightsage API-performance api-performance-actions-refresh](lightsage_API-performance_api-performance-actions-refresh.md)	 - Refresh Actions
* [lightsage API-performance api-performance-actions-retrieve](lightsage_API-performance_api-performance-actions-retrieve.md)	 - Retrieve Action
* [lightsage API-performance api-performance-actions-update](lightsage_API-performance_api-performance-actions-update.md)	 - Update Action
* [lightsage API-performance api-performance-actions-verify](lightsage_API-performance_api-performance-actions-verify.md)	 - Verify Action
* [lightsage API-performance api-performance-config-retrieve](lightsage_API-performance_api-performance-config-retrieve.md)	 - Retrieve Eval Config
* [lightsage API-performance api-performance-config-update](lightsage_API-performance_api-performance-config-update.md)	 - Update Eval Config
* [lightsage API-performance api-performance-custom-evals-create](lightsage_API-performance_api-performance-custom-evals-create.md)	 - Create Custom Eval
* [lightsage API-performance api-performance-custom-evals-delete](lightsage_API-performance_api-performance-custom-evals-delete.md)	 - Delete Custom Eval
* [lightsage API-performance api-performance-custom-evals-history-list](lightsage_API-performance_api-performance-custom-evals-history-list.md)	 - List Custom Eval History
* [lightsage API-performance api-performance-custom-evals-list](lightsage_API-performance_api-performance-custom-evals-list.md)	 - List Custom Evals
* [lightsage API-performance api-performance-custom-evals-retrieve](lightsage_API-performance_api-performance-custom-evals-retrieve.md)	 - Retrieve Custom Eval
* [lightsage API-performance api-performance-custom-evals-update](lightsage_API-performance_api-performance-custom-evals-update.md)	 - Update Custom Eval
* [lightsage API-performance api-performance-diagnose](lightsage_API-performance_api-performance-diagnose.md)	 - Diagnose Eval Runs
* [lightsage API-performance api-performance-evals-list](lightsage_API-performance_api-performance-evals-list.md)	 - List Eval Definitions
* [lightsage API-performance api-performance-evals-retrieve](lightsage_API-performance_api-performance-evals-retrieve.md)	 - Retrieve Eval Definition
* [lightsage API-performance api-performance-evals-update](lightsage_API-performance_api-performance-evals-update.md)	 - Update Eval Definition
* [lightsage API-performance api-performance-runs-list](lightsage_API-performance_api-performance-runs-list.md)	 - List Eval Runs
* [lightsage API-performance api-performance-runs-retrieve](lightsage_API-performance_api-performance-runs-retrieve.md)	 - Retrieve Eval Run
* [lightsage API-performance api-performance-skills-list](lightsage_API-performance_api-performance-skills-list.md)	 - List Skills
* [lightsage API-performance api-performance-sources-list](lightsage_API-performance_api-performance-sources-list.md)	 - List Sources
* [lightsage API-performance api-performance-starter-projects-create](lightsage_API-performance_api-performance-starter-projects-create.md)	 - Create Starter Project
* [lightsage API-performance api-performance-starter-projects-delete](lightsage_API-performance_api-performance-starter-projects-delete.md)	 - Delete Starter Project
* [lightsage API-performance api-performance-starter-projects-list](lightsage_API-performance_api-performance-starter-projects-list.md)	 - List Starter Projects
* [lightsage API-performance api-performance-starter-projects-retrieve](lightsage_API-performance_api-performance-starter-projects-retrieve.md)	 - Retrieve Starter Project
* [lightsage API-performance api-performance-starter-projects-update](lightsage_API-performance_api-performance-starter-projects-update.md)	 - Update Starter Project
* [lightsage API-performance api-performance-targets-list](lightsage_API-performance_api-performance-targets-list.md)	 - List Targets
