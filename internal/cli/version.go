package cli

import (
	"github.com/spf13/cobra"

	"github.com/AlfrescoLabs/openarch-cli/internal/version"
)

func newVersionCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Long: `Print version information: the CLI build, and the Hyland OpenArch version
tested with this CLI (the default of init --version).`,
		Example: `  openarch version
  openarch version --output json`,
		Args: noArgs,
		RunE: func(*cobra.Command, []string) error {
			return app.Printer.Print(version.Get())
		},
	}
}
