package cli

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/AlfrescoLabs/openarch-cli/internal/contexts"
	"github.com/AlfrescoLabs/openarch-cli/internal/doctor"
	"github.com/AlfrescoLabs/openarch-cli/internal/output"
	"github.com/AlfrescoLabs/openarch-cli/internal/stack"
	"github.com/AlfrescoLabs/openarch-cli/internal/workspace"
)

// addCompletion adds the completion command and the completions of
// arguments and flag values. It runs after all commands are added.
func addCompletion(app *App, root *cobra.Command) {
	root.InitDefaultCompletionCmd()
	comp := mustFind(root, "completion")
	comp.Args = noArgs
	// Without RunE, cobra shows the help and skips Args, so an unknown shell would exit 0.
	comp.RunE = func(cmd *cobra.Command, _ []string) error { return cmd.Help() }
	comp.Example = `  source <(openarch completion zsh)
  openarch completion fish > ~/.config/fish/completions/openarch.fish`
	shellExamples := map[string]string{
		"bash":       "  source <(openarch completion bash)",
		"zsh":        "  source <(openarch completion zsh)",
		"fish":       "  openarch completion fish > ~/.config/fish/completions/openarch.fish",
		"powershell": "  openarch completion powershell | Out-String | Invoke-Expression",
	}
	for _, c := range comp.Commands() {
		c.Args = noArgs
		c.Example = shellExamples[c.Name()]
	}

	pf := root.PersistentFlags()
	must(flagValues(root, "output", string(output.Text), string(output.JSON)))
	must(root.RegisterFlagCompletionFunc("context", app.completeContexts))
	must(pf.SetAnnotation("dir", cobra.BashCompSubdirsInDir, []string{}))

	initCmd := mustFind(root, "init")
	must(flagValues(initCmd, "storage", workspace.StorageModes...))
	must(flagValues(initCmd, "tls", workspace.TLSModes...))
	must(flagValues(initCmd, "tls-key-exchange", workspace.KeyExchanges...))
	must(flagValues(initCmd, "bind-ip", "127.0.0.1", "0.0.0.0"))
	must(flagValues(initCmd, "expose", workspace.ExposeOptions...))
	must(flagValues(initCmd, "with", workspace.WithOptions...))
	must(initCmd.MarkFlagFilename("cert", "pem", "crt"))
	must(initCmd.MarkFlagFilename("key", "pem", "key"))
	must(initCmd.MarkFlagFilename("from", "yaml", "yml"))
	must(initCmd.MarkFlagDirname("data-dir"))

	must(mustFind(root, "doctor").RegisterFlagCompletionFunc("check", func(*cobra.Command, []string, string) ([]cobra.Completion, cobra.ShellCompDirective) {
		return doctor.IDs(app.doctorEnv(), doctor.Options{}), cobra.ShellCompDirectiveNoFileComp
	}))
	must(flagValues(mustFind(root, "secrets", "rotate"), "only", stack.RotateTargets...))
	must(flagValues(mustFind(root, "config", "set"), "system", contexts.Systems...))
	must(mustFind(root, "config", "get").RegisterFlagCompletionFunc("name", app.completeContexts))
	for _, name := range []string{"use", "delete"} {
		c := mustFind(root, "config", name)
		c.ValidArgsFunction = func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			return app.completeContexts(cmd, args, toComplete)
		}
	}
	mustFind(root, "logs").ValidArgsFunction = app.completeServices
}

// completeContexts lists the saved context names.
func (a *App) completeContexts(*cobra.Command, []string, string) ([]cobra.Completion, cobra.ShellCompDirective) {
	cfg, err := a.contexts()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return cfg.Names(), cobra.ShellCompDirectiveNoFileComp
}

// completeServices lists the services of the workspace that are not in args yet.
// It reads only openarch.yaml, never the secrets.
func (a *App) completeServices(_ *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
	dir, err := workspace.Find(a.Opts.Dir)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	cfg, err := workspace.Load(filepath.Join(dir, workspace.ConfigFile))
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var names []string
	for _, s := range cfg.ServiceNames() {
		if !slices.Contains(args, s) {
			names = append(names, s)
		}
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}

// valuesAnnotation keeps the fixed values of a flag, for the JSON help.
const valuesAnnotation = "openarch_values"

// flagValues completes the flag name of cmd with a fixed list of values and
// records the list for the JSON help.
func flagValues(cmd *cobra.Command, name string, values ...string) error {
	f := cmd.Flags().Lookup(name)
	if f == nil {
		f = cmd.PersistentFlags().Lookup(name)
	}
	if f == nil {
		return fmt.Errorf("completion: no flag %s on %s", name, cmd.CommandPath())
	}
	if f.Annotations == nil {
		f.Annotations = map[string][]string{}
	}
	f.Annotations[valuesAnnotation] = values
	return cmd.RegisterFlagCompletionFunc(name, fixed(values...))
}

func fixed(values ...string) cobra.CompletionFunc {
	return cobra.FixedCompletions(values, cobra.ShellCompDirectiveNoFileComp)
}

// mustFind returns the command at path. A wrong path is a programming error.
func mustFind(root *cobra.Command, path ...string) *cobra.Command {
	c, _, err := root.Find(path)
	if err != nil || c.CommandPath() != root.Name()+" "+strings.Join(path, " ") {
		panic("completion: no command " + strings.Join(path, " "))
	}
	return c
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
