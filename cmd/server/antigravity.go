package main

import (
	"fmt"
	"os"
	"strconv"

	"github.com/claude-code/observability/internal/antigravity"
	"github.com/claude-code/observability/internal/config"
)

func antigravityCommand(args []string, cfg *config.Config) error {
	if len(args) > 0 && args[0] == "hook" {
		// Exactly one neutral stdout response. No approval, denial, injected
		// context, tool output overrides or request to continue the turn.
		defer fmt.Println("{}")
		if len(args) != 2 {
			return nil
		}
		port, err := strconv.Atoi(args[1])
		if err != nil || port < 1 || port > 65535 {
			return nil
		}
		if err := antigravity.Forward(os.Stdin, port, cfg.Capture); err != nil {
			fmt.Fprintln(os.Stderr, "Antigravity IDE telemetry skipped:", err)
		}
		return nil
	}
	if len(args) != 2 || (args[0] != "install" && args[0] != "uninstall") {
		return fmt.Errorf("usage: server antigravity install|uninstall WORKSPACE")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	remove := args[0] == "uninstall"
	if err = antigravity.Configure(args[1], exe, cfg.Port, remove); err != nil {
		return err
	}
	if remove {
		fmt.Println("Antigravity IDE monitoring removed from this workspace.")
	} else {
		fmt.Printf("Antigravity IDE hooks ready. Start the collector on port %d and reopen the project.\n", cfg.Port)
	}
	return nil
}
