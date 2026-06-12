package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/neo/subman/internal/config"
	"github.com/spf13/cobra"
)

var (
	initDir       string
	initForce     bool
	initNoService bool
)

const serviceUnit = `[Unit]
Description=Subman subscription updater daemon
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=%s daemon %s
Restart=on-failure
RestartSec=30
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
`

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Initialize subman directories, config, and systemd service",
	RunE: func(cmd *cobra.Command, args []string) error {
		dir := initDir
		if dir == "" {
			dir = defaultDir()
		}

		// 1. Create directories
		for _, d := range []string{dir, filepath.Join(dir, "profiles")} {
			if err := os.MkdirAll(d, 0755); err != nil {
				return fmt.Errorf("create %s: %w", d, err)
			}
		}

		// 2. Create config (skip if exists, overwrite with --force)
		cfgPath := filepath.Join(dir, "config.yaml")
		if _, err := os.Stat(cfgPath); os.IsNotExist(err) || initForce {
			cfg := config.New()
			cfg.SetPath(cfgPath)
			if err := cfg.Save(); err != nil {
				return fmt.Errorf("save config: %w", err)
			}
			fmt.Println("  Config created   :", cfgPath)
		} else {
			fmt.Println("  Config exists     :", cfgPath)
		}

		// 3. Install systemd service
		if !initNoService {
			servicePath := "/etc/systemd/system/subman.service"
			content := fmt.Sprintf(serviceUnit, installPath, dir)
			if err := os.WriteFile(servicePath, []byte(content), 0644); err != nil {
				fmt.Fprintf(os.Stderr, "  Warning: cannot install service: %v\n", err)
			} else {
				fmt.Println("  Service installed :", servicePath)
				runSystemctl("daemon-reload")
				if err := runSystemctl("enable", "--now", "subman"); err != nil {
					fmt.Fprintf(os.Stderr, "  Warning: failed to enable service: %v\n", err)
				} else {
					fmt.Println("  Daemon enabled and started.")
				}
			}
		}

		return nil
	},
}

func runSystemctl(args ...string) error {
	return exec.Command("systemctl", args...).Run()
}

func init() {
	initCmd.Flags().StringVarP(&initDir, "dir", "d", "", "Data directory (default /etc/subman)")
	initCmd.Flags().BoolVarP(&initForce, "force", "f", false, "Overwrite existing config")
	initCmd.Flags().BoolVar(&initNoService, "no-service", false, "Skip systemd service installation")
	rootCmd.AddCommand(initCmd)
}
