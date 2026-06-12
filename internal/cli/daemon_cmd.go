package cli

import (
	"github.com/neo/subman/internal/daemon"
	"github.com/spf13/cobra"
)

var daemonCmd = &cobra.Command{
	Use:    "daemon [data-dir]",
	Short:  "Run the daemon (internal command)",
	Hidden: true,
	Args:   cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		dir := defaultDir()
		if len(args) > 0 {
			dir = args[0]
		}
		return daemon.Run(dir + "/config.yaml")
	},
}

func init() {
	rootCmd.AddCommand(daemonCmd)
}

// runDaemon is called by the start command for foreground mode.
func runDaemon() error {
	return daemon.Run(configPath())
}
