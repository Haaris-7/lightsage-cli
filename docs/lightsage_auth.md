## lightsage auth

Manage authentication credentials

### Synopsis

Manage authentication credentials for lightsage.

Subcommands:
  login   - Interactively configure credentials
  whoami  - Display current authentication status
  logout  - Clear all stored credentials

### Options

```
  -h, --help   help for auth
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
* [lightsage auth login](lightsage_auth_login.md)	 - Interactively configure authentication credentials
* [lightsage auth logout](lightsage_auth_logout.md)	 - Clear all stored authentication credentials
* [lightsage auth whoami](lightsage_auth_whoami.md)	 - Display current authentication configuration
