## openarch plugin list

List the openarch-<name> executables on PATH

```
openarch plugin list [flags]
```

### Examples

```
  openarch plugin list
  openarch plugin list --output json
```

### Options

```
  -h, --help[=true|false]   help for list
```

### Options inherited from parent commands

```
      --context string                 connection context to use
      --dir string                     workspace directory (default: current directory)
      --no-color[=true|false]          disable colors (env NO_COLOR)
      --non-interactive[=true|false]   never prompt; fail when a value is missing
  -o, --output string                  output format: text or json (env OPENARCH_OUTPUT) (default "text")
  -v, --verbose[=true|false]           print debug logs to stderr
```

### SEE ALSO

* [openarch plugin](openarch_plugin.md)	 - List the plugins that extend openarch

