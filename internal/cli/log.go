package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"
)

var (
	logFollow bool
	logLines  int
)

var logCmd = &cobra.Command{
	Use:   "log",
	Short: "View daemon log",
	RunE: func(cmd *cobra.Command, args []string) error {
		path := daemonLog()
		f, err := os.Open(path)
		if err != nil {
			return fmt.Errorf("open log: %w", err)
		}
		defer f.Close()

		if logFollow {
			return followLog(f)
		}

		if logLines > 0 {
			return tailLog(f, logLines)
		}

		// Print entire log
		_, err = io.Copy(os.Stdout, f)
		return err
	},
}

func tailLog(f *os.File, n int) error {
	// Simple tail: read all lines, print last n
	var lines []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if scanner.Err() != nil {
		return scanner.Err()
	}

	start := len(lines) - n
	if start < 0 {
		start = 0
	}
	for _, line := range lines[start:] {
		fmt.Println(line)
	}
	return nil
}

func followLog(f *os.File) error {
	// Seek to end
	f.Seek(0, io.SeekEnd)
	reader := bufio.NewReader(f)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				time.Sleep(200 * time.Millisecond)
				continue
			}
			return err
		}
		fmt.Print(line)
	}
}

func init() {
	logCmd.Flags().BoolVarP(&logFollow, "follow", "f", false, "Follow log output")
	logCmd.Flags().IntVarP(&logLines, "lines", "n", 0, "Show last N lines")
	rootCmd.AddCommand(logCmd)
}
