package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

var restartCmd = &cobra.Command{
	Use:   "restart",
	Short: "Restart the daemon",
	RunE: func(cmd *cobra.Command, args []string) error {
		// Stop
		pid, err := readPID()
		if err == nil && processRunning(pid) {
			if err := stopCmd.RunE(cmd, args); err != nil {
				fmt.Println("Warning: stop failed:", err)
			}
		}

		// Start
		return startCmd.RunE(cmd, args)
	},
}

func init() {
	rootCmd.AddCommand(restartCmd)
}
