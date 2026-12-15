## openarch completion fish

Generate the autocompletion script for fish

### Synopsis

Generate the autocompletion script for the fish shell.

To load completions in your current shell session:

	openarch completion fish | source

To load completions for every new session, execute once:

	openarch completion fish > ~/.config/fish/completions/openarch.fish

You will need to start a new shell for this setup to take effect.


```
openarch completion fish [flags]
```

### Examples

```
  openarch completion fish > ~/.config/fish/completions/openarch.fish
```

### Options

```
  -h, --help[=true|false]              help for fish
      --no-descriptions[=true|false]   disable completion descriptions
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

* [openarch completion](openarch_completion.md)	 - Generate the autocompletion script for the specified shell

