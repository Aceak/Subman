package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
)

const installPath = "/usr/local/bin/subman"

var installCmd = &cobra.Command{
	Use:   "install",
	Short: "Install subman binary to /usr/local/bin",
	RunE: func(cmd *cobra.Command, args []string) error {
		exePath, err := os.Executable()
		if err != nil {
			return fmt.Errorf("cannot find own binary: %w", err)
		}

		if exePath == installPath {
			fmt.Println("Already installed:", installPath)
			return nil
		}

		src, err := os.Open(exePath)
		if err != nil {
			return err
		}
		defer src.Close()

		dst, err := os.Create(installPath)
		if err != nil {
			return fmt.Errorf("create %s: %w", installPath, err)
		}
		defer dst.Close()

		if _, err := io.Copy(dst, src); err != nil {
			return err
		}
		dst.Sync()
		os.Chmod(installPath, 0755)

		fmt.Println("Installed:", installPath)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(installCmd)
}
