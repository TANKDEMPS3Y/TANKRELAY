package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
)

func main() {
	dataDir := flag.String("data-dir", "", "manager data directory")
	configDir := flag.String("config-dir", "", "optional directory containing config.json")
	logDir := flag.String("log-dir", "", "optional directory for daily private log files")
	countries := flag.String("countries", "", "comma-separated country codes to enable (empty restores state)")
	disableAll := flag.Bool("disable-all", false, "close all country listeners and persist an empty country selection")
	verbose := flag.Bool("verbose", false, "enable verbose Core logging")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected arguments")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	requested := splitCodes(*countries)
	if *disableAll && strings.TrimSpace(*countries) != "" {
		fmt.Fprintln(os.Stderr, "-disable-all cannot be combined with -countries")
		os.Exit(2)
	}
	restore := strings.TrimSpace(*countries) == "" && !*disableAll
	if *disableAll {
		requested = nil
	}
	if err := runManagerSelection(ctx, *dataDir, *configDir, *logDir, requested, restore, *verbose); err != nil {
		fmt.Fprintln(os.Stderr, "TANK Relay:", err)
		os.Exit(1)
	}
}

func splitCodes(value string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, raw := range strings.Split(value, ",") {
		code := strings.ToUpper(strings.TrimSpace(raw))
		if code != "" && !seen[code] {
			seen[code] = true
			out = append(out, code)
		}
	}
	return out
}
