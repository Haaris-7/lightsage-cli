## lightsage tasks update

Update Task

### Synopsis

Update the status and delegation of a single daily task.

Move a task through its lifecycle (for example to `in_progress`,
`done`, or `dismissed`), reprioritize it (`priority`), delegate it to a
teammate (`assignee_user_id`), or change its `action_type`. Only the fields
sent are changed; sending `null` clears an assignee or action type. Send at
least one field.

```
lightsage tasks update [flags]
```

### Examples

```
  lightsage tasks update --task-id <id>
```

### Options

```
      --action-type string        options: agent_discovery, agent_usability
      --assignee-user-id string   string value
      --body string               Request body as JSON (alternative to individual flags). Can also be provided via stdin.
  -h, --help                      help for update
  -p, --priority string           options: urgent, high, medium, low
  -s, --status string             options: new, in_progress, added_to_sheet, done, dismissed, snoozed
  -t, --task-id string            [required]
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
