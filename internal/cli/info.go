package cli

import (
	"fmt"

	"github.com/neo/subman/internal/config"
	"github.com/spf13/cobra"
)

var infoCmd = &cobra.Command{
	Use:   "info [<name>]",
	Short: "Show full subscription details",
	RunE: func(cmd *cobra.Command, args []string) error {
		requireConfig()

		if len(args) > 0 {
			sub := cfg.FindSubscription(args[0])
			if sub == nil {
				return fmt.Errorf("subscription %q not found", args[0])
			}
			printSubInfo(sub)
			return nil
		}

		if len(cfg.Subscriptions) == 0 {
			fmt.Println("No subscriptions configured.")
			return nil
		}

		for i, s := range cfg.Subscriptions {
			if i > 0 {
				fmt.Println("---")
			}
			printSubInfo(&s)
		}
		return nil
	},
}

func printSubInfo(s *config.Subscription) {
	auto := "OFF"
	interval := "-"
	if s.AutoUpdate != nil && *s.AutoUpdate {
		auto = "ON"
		interval = s.Interval
	}

	lastUpdate := "-"
	if s.LastUpdate != "" {
		lastUpdate = formatTime(s.LastUpdate)
	}

	nextUpdate := "-"
	if s.AutoUpdate != nil && *s.AutoUpdate && s.NextUpdate != "" {
		nextUpdate = formatTime(s.NextUpdate)
	}

	status := statusColored(s.LastStatus, s.LastSize, s.LastError)

	created := "-"
	if s.CreatedAt != "" {
		created = formatTime(s.CreatedAt)
	}

	fmt.Printf("Name:      %s\n", s.Name)
	fmt.Printf("URL:       %s\n", s.URL)
	fmt.Printf("Output:    %s\n", cfg.OutputPath(s))
	fmt.Printf("UA:        %s\n", nonEmpty(s.UserAgent, cfg.Defaults.UserAgent))
	fmt.Printf("Auto:      %s\n", auto)
	fmt.Printf("Interval:  %s\n", interval)
	fmt.Printf("Last:      %s\n", lastUpdate)
	fmt.Printf("Next:      %s\n", nextUpdate)
	fmt.Printf("Status:    %s\n", status)
	fmt.Printf("Created:   %s\n", created)

	// Print headers if any
	if len(s.Headers) > 0 {
		fmt.Println("Headers:")
		for k, v := range s.Headers {
			fmt.Printf("  %s: %s\n", k, v)
		}
	}
	// Print proxy if set
	if s.Proxy != "" {
		fmt.Printf("Proxy:     %s\n", s.Proxy)
	}
}

func init() {
	rootCmd.AddCommand(infoCmd)
}
