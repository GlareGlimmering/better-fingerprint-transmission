package cmd

import (
	"context"
	"h-ui/upgrade"

	"github.com/spf13/cobra"
)

func init() {
	addPanelServiceCommands(rootCmd, upgrade.ControlPanelService)
}

func addPanelServiceCommands(root *cobra.Command, control func(context.Context, string) error) {
	for _, operation := range []struct{ name, action, description string }{
		{"start", "start", "Start the BFT service"},
		{"restart", "restart", "Restart the BFT service"},
		{"end", "stop", "Stop the BFT service"},
	} {
		operation := operation
		root.AddCommand(&cobra.Command{
			Use:   operation.name,
			Short: operation.description,
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				return control(cmd.Context(), operation.action)
			},
		})
	}
}
