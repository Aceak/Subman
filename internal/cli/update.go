package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

var (
	updateAll   bool
	updateForce bool
)

var updateCmd = &cobra.Command{
	Use:   "update [<name>]",
	Short: "Trigger immediate update via daemon",
	RunE: func(cmd *cobra.Command, args []string) error {
		requireConfig()

		if !updateAll && len(args) == 0 {
			return fmt.Errorf("specify a subscription name or use --all")
		}

		if updateAll && len(args) > 0 {
			return fmt.Errorf("cannot specify both --all and a subscription name")
		}

		if len(args) > 0 {
			sub := cfg.FindSubscription(args[0])
			if sub == nil {
				return fmt.Errorf("subscription %q not found", args[0])
			}
		}

		// Connect to daemon IPC
		client, err := newIPCClient(daemonSock())
		if err != nil {
			return fmt.Errorf("daemon not running? %w\n  Hint: run 'subman start' first", err)
		}
		defer client.Close()

		if updateAll {
			fmt.Println("Triggering update for all subscriptions...")
			result, err := client.Call("update_all", map[string]bool{"force": updateForce})
			if err != nil {
				return fmt.Errorf("update failed: %w", err)
			}
			fmt.Println(result)
		} else {
			fmt.Printf("Updating %q...\n", args[0])
			result, err := client.Call("update", map[string]interface{}{
				"name":  args[0],
				"force": updateForce,
			})
			if err != nil {
				return fmt.Errorf("update failed: %w", err)
			}
			fmt.Println(result)
		}

		return nil
	},
}

func init() {
	updateCmd.Flags().BoolVarP(&updateAll, "all", "a", false, "Update all subscriptions")
	updateCmd.Flags().BoolVarP(&updateForce, "force", "f", false, "Force update (ignore ETag)")
	rootCmd.AddCommand(updateCmd)
}
