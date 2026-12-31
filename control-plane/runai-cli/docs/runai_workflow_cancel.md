## runai workflow cancel

Cancel a Run:ai workflow

```
runai workflow cancel WORKFLOW_NAME [flags]
```

### Examples

```
runai workflow cancel train-v1
runai workflow cancel train-v1 -p my-project
```

### Options

```
  -h, --help[=true|false]   help for cancel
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

