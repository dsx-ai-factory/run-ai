## runai workflow describe

Describe a Run:ai workflow

```
runai workflow describe WORKFLOW_NAME [flags]
```

### Examples

```
runai workflow describe train-v1 -p my-project
runai workflow describe train-v1 -p my-project -o json
```

### Options

```
      --columns strings     Select table columns (comma-separated): name, dependsOn, status, duration, message, startedAt, finishedAt.
  -h, --help[=true|false]   help for describe
  -o, --output string       Output format: table, json, or yaml. Default is table. (default "table")
  -p, --project string      Specify the project for the command to use. Defaults to the project set in the context, if any. Use 'runai project set <project>' to set the default.
```

### Options inherited from parent commands

```
      --config-file string     config file name; can be set by environment variable RUNAI_CLI_CONFIG_FILE (default "config.json")
      --config-path string     config path; can be set by environment variable RUNAI_CLI_CONFIG_PATH
  -d, --debug[=true|false]     enable debug mode
  -q, --quiet[=true|false]     enable quiet mode, suppress all output except error messages
      --verbose[=true|false]   enable verbose mode
```

### SEE ALSO

* [runai workflow](runai_workflow.md)	 - workflow management

