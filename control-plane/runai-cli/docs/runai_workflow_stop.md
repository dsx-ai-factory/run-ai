## runai workflow stop

Stop a workflow and preserve its history

### Synopsis

Terminate a workflow submitted through the workflows API. A stopped workflow cannot be resumed.

```
runai workflow stop WORKFLOW_ID [flags]
```

### Options

```
  -h, --help[=true|false]   help for stop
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

* [runai workflow](runai_workflow.md)	 - Manage workflows submitted through the workflows API

