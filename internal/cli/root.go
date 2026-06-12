package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/neo/subman/internal/config"
	"github.com/spf13/cobra"
)

var cfg *config.Config

// defaultDir returns the default subman data directory.
func defaultDir() string {
	if d := os.Getenv("SUBMAN_HOME"); d != "" {
		return d
	}
	return "/etc/subman"
}

// configPath returns the path to config.yaml.
func configPath() string {
	return filepath.Join(defaultDir(), "config.yaml")
}

// daemonSock returns the path to daemon socket.
func daemonSock() string {
	return filepath.Join(defaultDir(), "daemon.sock")
}

// statePath returns the path to daemon state file.
func statePath() string {
	return filepath.Join(defaultDir(), "state.json")
}

// daemonLog returns the path to daemon log file.
func daemonLog() string {
	return filepath.Join(defaultDir(), "daemon.log")
}

// loadConfig loads the config file.
func loadConfig() error {
	var err error
	cfg, err = config.Load(configPath())
	return err
}

// saveConfig saves the config file.
func saveConfig() error {
	return cfg.Save()
}

// requireConfig ensures config is loaded, printing an error and exiting if not.
func requireConfig() {
	if cfg == nil {
		if err := loadConfig(); err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
	}
}

// Version is set at build time via ldflags. Default for dev builds.
var version = "dev"

var rootCmd = &cobra.Command{
	Use:     "subman",
	Short:   "Subscription manager for proxy configurations",
	Version: version,
	Long: `Subman manages remote subscription configurations for proxy software.
It downloads and auto-updates subscription profiles via a background daemon.`,
	SilenceUsage:  true,
	SilenceErrors: true,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		// Skip install check for install/help/completion commands
		switch cmd.Name() {
		case "install", "help", "completion", "__complete":
			return nil
		}
		exe, _ := os.Executable()
		if exe != installPath {
			return fmt.Errorf("subman is not installed. Run '%s install' first.", os.Args[0])
		}
		return nil
	},
}

// Execute runs the root command.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

// notifyDaemon sends an IPC command to the daemon. Best-effort, ignores errors.
func notifyDaemon(method string) {
	client, err := newIPCClient(daemonSock())
	if err != nil {
		return
	}
	defer client.Close()
	client.Call(method, nil)
}

// ANSI color helpers. All wrappers add exactly 9 chars (5 + 4) so that
// columns stay aligned when mixed with plain text that has 9 compensation spaces.
const (
	colorGreen  = "\033[32m"
	colorRed    = "\033[31m"
	colorReset  = "\033[0m"
	colorPlain  = "\033[39m" // default foreground, same length as green/red
	ansiOverhead = 9         // 5 (start) + 4 (reset)
)

func green(s string) string  { return colorGreen + s + colorReset }
func red(s string) string    { return colorRed + s + colorReset }
func plain(s string) string  { return colorPlain + s + colorReset }

func statusText(lastStatus string, lastSize int64) string {
	switch lastStatus {
	case "success":
		if lastSize < 1024 {
			return fmt.Sprintf("OK (%dB)", lastSize)
		}
		return fmt.Sprintf("OK (%dKB)", lastSize/1024)
	case "failed":
		return "FAILED"
	default:
		return "-"
	}
}

// statusPadded pads the visible text to width, then wraps with color.
// All color wrappers add exactly ansiOverhead chars, so columns stay aligned.
func statusPadded(lastStatus string, lastSize int64, width int) string {
	s := statusText(lastStatus, lastSize)
	for len(s) < width {
		s += " "
	}
	switch lastStatus {
	case "success":
		return green(s)
	case "failed":
		return red(s)
	default:
		return plain(s)
	}
}

// statusPaddedPlain is like statusPadded but always uses plain color (for header).
func statusPaddedPlain(text string, width int) string {
	for len(text) < width {
		text += " "
	}
	return plain(text)
}

func statusColored(lastStatus string, lastSize int64, lastError string) string {
	s := statusText(lastStatus, lastSize)
	if lastError != "" {
		s = lastError
	}
	switch lastStatus {
	case "success":
		return green(s)
	case "failed":
		return red(s)
	default:
		return s
	}
}

func formatTime(t string) string {
	if t == "" {
		return "-"
	}
	// "2026-06-11T17:36:05+08:00" → "2026-06-11 17:36"
	if len(t) >= 16 {
		return t[:10] + " " + t[11:16]
	}
	return t
}

func nonEmpty(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func parseHeader(s string) (key, value string, ok bool) {
	for i := 0; i < len(s); i++ {
		if s[i] == '=' {
			return s[:i], s[i+1:], true
		}
	}
	return "", "", false
}

func init() {
	// Subcommands register themselves via their init() functions.
}
