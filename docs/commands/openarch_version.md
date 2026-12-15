## openarch version

Print version information

### Synopsis

Print version information: the CLI build, and the Hyland OpenArch version
tested with this CLI (the default of init --version).

```
openarch version [flags]
```

### Examples

```
  openarch version
  openarch version --output json
```

### Options

```
  -h, --help[=true|false]   help for version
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

* [openarch](openarch.md)	 - CLI for OpenArch: install and operate Hyland OpenArch

