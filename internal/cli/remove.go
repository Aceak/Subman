package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

var removePurge bool

var removeCmd = &cobra.Command{
	Use:     "remove <name>",
	Aliases: []string{"rm"},
	Short:   "Remove a subscription",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		requireConfig()

		name := args[0]
		sub := cfg.FindSubscription(name)
		if sub == nil {
			return fmt.Errorf("subscription %q not found", name)
		}

		if err := cfg.RemoveSubscription(name); err != nil {
			return err
		}

		if err := saveConfig(); err != nil {
			return err
		}

		fmt.Printf("Removed subscription %q\n", name)

		// Notify daemon to reload (best-effort)
		notifyDaemon("reload")

		if removePurge {
			dir := filepath.Dir(cfg.OutputPath(sub))
			if err := os.RemoveAll(dir); err != nil {
				fmt.Fprintf(os.Stderr, "Warning: failed to purge files: %v\n", err)
			} else {
				fmt.Printf("Purged files in %s\n", dir)
			}
		}

		// TODO: notify daemon to reload

		return nil
	},
}

func init() {
	removeCmd.Flags().BoolVar(&removePurge, "purge", false, "Also delete downloaded files")
	rootCmd.AddCommand(removeCmd)
}
