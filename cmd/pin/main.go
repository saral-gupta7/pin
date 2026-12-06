// Command pin is a calm terminal UI for everyday PDF jobs.
package main

import (
	"context"
	"os"

	"github.com/charmbracelet/fang"

	"github.com/saral-gupta7/pin/internal/cli"
)

// Set by the linker: -ldflags "-X main.version=v1.2.3 -X main.commit=abc123".
var (
	version = ""
	commit  = ""
)

func main() {
	opts := []fang.Option{}
	if version != "" {
		opts = append(opts, fang.WithVersion(version))
	}
	if commit != "" {
		opts = append(opts, fang.WithCommit(commit))
	}
	if err := fang.Execute(context.Background(), cli.NewRoot(version), opts...); err != nil {
		os.Exit(1)
	}
}
