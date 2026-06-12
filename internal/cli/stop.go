package cli

import (
	"fmt"
	"os"
	"syscall"
	"time"

	"github.com/spf13/cobra"
)

var stopCmd = &cobra.Command{
	Use:   "stop",
	Short: "Stop the daemon",
	RunE: func(cmd *cobra.Command, args []string) error {
		pid, err := readPID()
		if err != nil {
			return fmt.Errorf("daemon is not running (no PID file)")
		}

		if !processRunning(pid) {
			os.Remove(statePath())
			return fmt.Errorf("daemon is not running (stale PID file cleaned up)")
		}

		// Send SIGTERM
		proc, err := os.FindProcess(pid)
		if err != nil {
			return fmt.Errorf("find process: %w", err)
		}

		if err := proc.Signal(syscall.SIGTERM); err != nil {
			return fmt.Errorf("send SIGTERM: %w", err)
		}

		// Wait for exit
		for i := 0; i < 50; i++ {
			time.Sleep(100 * time.Millisecond)
			if !processRunning(pid) {
				os.Remove(statePath())
				fmt.Println("Daemon stopped")
				return nil
			}
		}

		// Force kill if not exited
		proc.Signal(syscall.SIGKILL)
		os.Remove(statePath())
		fmt.Println("Daemon killed (did not exit gracefully)")
		return nil
	},
}

func init() {
	rootCmd.AddCommand(stopCmd)
}
