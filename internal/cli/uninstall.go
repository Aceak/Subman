package cli

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/spf13/cobra"
)

var uninstallPurge bool

var uninstallCmd = &cobra.Command{
	Use:   "uninstall",
	Short: "Uninstall subman (stop daemon, remove service, clean up)",
	RunE: func(cmd *cobra.Command, args []string) error {
		// 1. Stop daemon
		pid, err := readPID()
		if err == nil && processRunning(pid) {
			stopCmd.RunE(cmd, args)
		}

		// 2. Remove systemd service
		servicePath := "/etc/systemd/system/subman.service"
		if _, err := os.Stat(servicePath); err == nil {
			if err := os.Remove(servicePath); err != nil {
				fmt.Printf("  Service remove failed: %v\n", err)
			} else {
				fmt.Println("  Service removed :", servicePath)
				exec.Command("systemctl", "daemon-reload").Run()
			}
		}

		// 3. Remove data directory
		dir := defaultDir()
		if uninstallPurge {
			if err := os.RemoveAll(dir); err != nil {
				fmt.Printf("  Data remove failed: %v\n", err)
			} else {
				fmt.Println("  Data removed    :", dir)
			}

			// 4. Remove binary
			for _, binPath := range []string{"/usr/local/bin/subman", "/usr/bin/subman"} {
				if _, err := os.Stat(binPath); err == nil {
					if err := os.Remove(binPath); err != nil {
						fmt.Printf("  Binary remove failed: %v\n", err)
					} else {
						fmt.Println("  Binary removed  :", binPath)
					}
				}
			}

			fmt.Println("Uninstalled completely.")
		} else {
			fmt.Println("Data preserved at", dir)
			fmt.Println("Use --purge to remove all data and the binary.")
		}

		return nil
	},
}

func init() {
	uninstallCmd.Flags().BoolVar(&uninstallPurge, "purge", false, "Remove all data, config files, and binary")
	rootCmd.AddCommand(uninstallCmd)
}
