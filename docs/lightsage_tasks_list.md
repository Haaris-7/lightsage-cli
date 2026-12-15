## lightsage tasks list

List Tasks

### Synopsis

List the persisted daily tasks for the organization.

Returns existing tasks filtered by workflow `status`, along with per-status
counts. Each task includes an `execution_prompt` with the context an AI
agent needs to execute it. If `action_date` is omitted, the response spans
persisted tasks across generation dates. This reads existing tasks; it does
not generate a new batch.

```
lightsage tasks list [flags]
```

### Examples

```
  lightsage tasks list
```

### Options

```
  -a, --action-date string   Action-queue date to read (YYYY-MM-DD). Omit to read persisted tasks across all generation dates.
  -h, --help                 help for list
  -s, --status string        Which slice of the queue to return. The default active view returns todo/new and in-progress tasks. Use todo/new, in_progress, done, dismissed, completed, or all for a narrower or broader slice. (options: active, todo, new, in_progress, completed, done, dismissed, all) (default "active")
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

* [lightsage tasks](lightsage_tasks.md)	 - Operations for tasks
