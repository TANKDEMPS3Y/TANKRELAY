// Command tankrelay-package-config writes the canonical Core default config
// for the architecture-specific Linux deployment archives.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/armanlife/arman-vpn-client/core/internal/config"
)

func main() {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(config.Default()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
