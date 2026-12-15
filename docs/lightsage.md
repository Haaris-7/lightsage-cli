## lightsage

Lightsage Public API: Public API for Lightsage CLI and external integrations

### Synopsis

Lightsage Public API: Public API for Lightsage CLI and external integrations.

```
lightsage [flags]
```

### Options

```
      --agent-mode                      Enable structured errors and default TOON output for AI coding agents. Automatically enabled when a known agent environment is detected (CLAUDE_CODE, CURSOR_AGENT, etc.). Use --agent-mode=false to disable.
      --color string                    Control colored output: auto (color when output is a TTY), always, or never. Respects NO_COLOR and FORCE_COLOR env vars. (default "auto")
  -d, --debug                           Log request and response diagnostics to stderr
      --dry-run                         Preview the request that would be sent without executing it (output to stderr)
  -H, --header stringArray              Set a custom HTTP request header (format: "Key: Value"). Can be specified multiple times.
  -h, --help                            help for lightsage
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
* [lightsage auth](lightsage_auth.md)	 - Manage authentication credentials
* [lightsage configure](lightsage_configure.md)	 - Configure authentication credentials and preferences
* [lightsage content](lightsage_content.md)	 - Operations for content
* [lightsage eval-runs](lightsage_eval-runs.md)	 - Operations for eval-runs
* [lightsage explore](lightsage_explore.md)	 - Interactively browse and run commands
* [lightsage opportunities](lightsage_opportunities.md)	 - Operations for opportunities
* [lightsage prompts](lightsage_prompts.md)	 - Operations for prompts
* [lightsage site-audit](lightsage_site-audit.md)	 - Operations for site-audit
* [lightsage status](lightsage_status.md)	 - Operations for status
* [lightsage tasks](lightsage_tasks.md)	 - Operations for tasks
* [lightsage version](lightsage_version.md)	 - Print the CLI version
* [lightsage visibility](lightsage_visibility.md)	 - Operations for visibility
* [lightsage whoami](lightsage_whoami.md)	 - Display current authentication configuration
