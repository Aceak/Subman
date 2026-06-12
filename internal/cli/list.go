package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

var listCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "List all subscriptions",
	RunE: func(cmd *cobra.Command, args []string) error {
		requireConfig()

		if len(cfg.Subscriptions) == 0 {
			fmt.Println("No subscriptions configured. Use 'subman config' to add one.")
			return nil
		}

		statusWidth := 15
		totalWidth := statusWidth + ansiOverhead

		fmt.Printf("%-16s %-10s %-18s %-18s %-*s %s\n",
			"NAME", "INTERVAL", "LAST-UPDATE", "NEXT-UPDATE",
			totalWidth, statusPaddedPlain("STATUS", statusWidth),
			"OUTPUT")

		for _, s := range cfg.Subscriptions {
			interval := "-"
			if s.AutoUpdate != nil && *s.AutoUpdate {
				interval = s.Interval + "m"
			}

			lastUpdate := "-"
			if s.LastUpdate != "" {
				lastUpdate = formatTime(s.LastUpdate)
			}

			nextUpdate := "-"
			if s.AutoUpdate != nil && *s.AutoUpdate && s.NextUpdate != "" {
				nextUpdate = formatTime(s.NextUpdate)
			}

			fmt.Printf("%-16s %-10s %-18s %-18s %-*s %s\n",
				s.Name,
				interval,
				lastUpdate,
				nextUpdate,
				totalWidth,
				statusPadded(s.LastStatus, s.LastSize, statusWidth),
				cfg.OutputPath(&s),
			)
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(listCmd)
}
