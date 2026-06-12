package cli

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/neo/subman/internal/config"
	"github.com/spf13/cobra"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Interactively add or edit a subscription",
	RunE: func(cmd *cobra.Command, args []string) error {
		requireConfig()

		reader := bufio.NewReader(os.Stdin)
		sub := config.Subscription{}
		editName := ""

		// Show menu
		fmt.Println("  0. New subscription")
		for i, s := range cfg.Subscriptions {
			fmt.Printf("  %d. %-20s %s\n", i+1, s.Name, s.URL)
		}
		fmt.Println()

		choice := prompt(reader, "Choose", "")
		idx, err := strconv.Atoi(choice)
		if err != nil || idx < 0 || idx > len(cfg.Subscriptions) {
			return fmt.Errorf("invalid choice: %s", choice)
		}

		if idx > 0 {
			editName = cfg.Subscriptions[idx-1].Name
			existing := cfg.FindSubscription(editName)
			sub = *existing
			fmt.Printf("\nEditing %q (press Enter to keep current value)\n", editName)
		}

		// 1. Name
		sub.Name = promptName(reader, sub.Name, editName)

		// 2. URL
		sub.URL = prompt(reader, "URL", sub.URL)
		for sub.URL == "" {
			fmt.Println("  URL is required.")
			sub.URL = prompt(reader, "URL", "")
		}

		// 3. User-Agent
		sub.UserAgent = prompt(reader, "User-Agent (default: clash)", sub.UserAgent)

		// 4. Interval
		sub.Interval, sub.AutoUpdate = promptInterval(reader, sub.Interval, sub.AutoUpdate)

		// 5. Output path
		defaultOutput := ""
		if sub.Output == "" {
			defaultOutput = fmt.Sprintf("profiles/%s.yaml", sub.Name)
		}
		sub.Output = prompt(reader, fmt.Sprintf("Output path (default: %s)", defaultOutput), sub.Output)

		// 6. Headers
		fmt.Println("Headers (key=value, one per line, empty line to finish):")
		if len(sub.Headers) > 0 {
			for k, v := range sub.Headers {
				fmt.Printf("  [current] %s=%s\n", k, v)
			}
		}
		sub.Headers = make(map[string]string)
		for {
			line, _ := reader.ReadString('\n')
			line = strings.TrimSpace(line)
			if line == "" {
				break
			}
			k, v, ok := parseHeader(line)
			if !ok {
				fmt.Println("  Invalid format, use key=value")
				continue
			}
			sub.Headers[k] = v
		}

		// 7. Proxy
		sub.Proxy = prompt(reader, "Proxy URL (optional)", sub.Proxy)

		// Save
		if editName != "" {
			if err := cfg.UpdateSubscription(editName, sub); err != nil {
				return err
			}
			if err := saveConfig(); err != nil {
				return err
			}
			notifyDaemon("reload")
			fmt.Printf("Updated %q\n", sub.Name)
		} else {
			if err := cfg.AddSubscription(sub); err != nil {
				return err
			}
			if err := saveConfig(); err != nil {
				return err
			}
			notifyDaemon("reload")

			client, err := newIPCClient(daemonSock())
			if err != nil {
				fmt.Printf("Added %q\n", sub.Name)
				fmt.Printf("Daemon not running. Run 'subman start' then 'subman update %s' to fetch.\n", sub.Name)
			} else {
				defer client.Close()
				fmt.Printf("Validating %s...\n", sub.Name)
				result, err := client.Call("update", map[string]string{"name": sub.Name})
				if err != nil || strings.Contains(result, "failed") {
					cfg.RemoveSubscription(sub.Name)
					saveConfig()
					notifyDaemon("reload")
					if err != nil {
						return fmt.Errorf("first pull failed: %v", err)
					}
					return fmt.Errorf("download failed: %s", result)
				}
				fmt.Printf("Added %q (%s)\n", sub.Name, result)
			}
		}

		return nil
	},
}

func promptName(reader *bufio.Reader, current string, editing string) string {
	for {
		name := prompt(reader, "Name", current)
		if name == "" {
			fmt.Println("  Name is required.")
			continue
		}
		if len(name) > 20 {
			fmt.Printf("  Name too long (%d chars, max 20).\n", len(name))
			continue
		}
		if strings.ContainsAny(name, " \t") {
			fmt.Println("  Name must not contain spaces.")
			continue
		}
		if name != editing && cfg.FindSubscription(name) != nil {
			fmt.Printf("  Subscription %q already exists.\n", name)
			continue
		}
		return name
	}
}

func promptInterval(reader *bufio.Reader, currentInterval string, autoUpdate *bool) (string, *bool) {
	current := currentInterval
	if autoUpdate != nil && !*autoUpdate {
		current = "0"
	}
	if current == "" {
		current = "0"
	}

	for {
		s := prompt(reader, "Update interval in minutes (0=off, max 1440)", current)
		v, err := strconv.Atoi(s)
		if err != nil || v < 0 || v > 1440 {
			fmt.Println("  Invalid interval. Enter 0-1440 minutes (0 = disable auto update).")
			continue
		}
		if v == 0 {
			f := false
			return "", &f
		}
		t := true
		return s, &t
	}
}

func prompt(reader *bufio.Reader, label string, current string) string {
	if current != "" {
		fmt.Printf("%s [%s]: ", label, current)
	} else {
		fmt.Printf("%s: ", label)
	}
	input, err := reader.ReadString('\n')
	if err != nil {
		fmt.Println()
		os.Exit(1)
	}
	input = strings.TrimSpace(input)
	if input == "" {
		return current
	}
	return input
}

func init() {
	rootCmd.AddCommand(configCmd)
}
