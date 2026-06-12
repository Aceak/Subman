package cli

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/neo/subman/internal/state"
	"github.com/spf13/cobra"
)

var startForeground bool

var startCmd = &cobra.Command{
	Use:   "start",
	Short: "Start the daemon",
	RunE: func(cmd *cobra.Command, args []string) error {
		// Check if already running
		if pid, err := readPID(); err == nil && processRunning(pid) {
			return fmt.Errorf("daemon is already running (pid %d)", pid)
		}

		if startForeground {
			// Run daemon in foreground (for debugging)
			fmt.Println("Starting daemon in foreground...")
			return runDaemon()
		}

		// Background: fork self as daemon
		return startBackground()
	},
}

func startBackground() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find executable: %w", err)
	}

	proc := exec.Command(exe, "daemon")
	proc.Stdout = nil
	proc.Stderr = nil
	proc.Stdin = nil
	proc.SysProcAttr = &syscall.SysProcAttr{
		Setsid: true,
	}

	if err := proc.Start(); err != nil {
		return fmt.Errorf("start daemon: %w", err)
	}

	// Wait briefly to see if it stays alive
	time.Sleep(500 * time.Millisecond)
	if !processRunning(proc.Process.Pid) {
		return fmt.Errorf("daemon exited immediately, check logs at %s", daemonLog())
	}

	fmt.Printf("Daemon started (pid %d)\n", proc.Process.Pid)
	return nil
}

func readPID() (int, error) {
	s, err := state.Read(statePath())
	if err != nil {
		return 0, err
	}
	return s.PID, nil
}

func processRunning(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = proc.Signal(syscall.Signal(0))
	return err == nil
}

func init() {
	startCmd.Flags().BoolVarP(&startForeground, "foreground", "f", false, "Run in foreground (debug mode)")
	rootCmd.AddCommand(startCmd)
}
