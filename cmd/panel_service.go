package cmd

import (
	"h-ui/upgrade"

	"github.com/spf13/cobra"
)

func init() {
	for _, operation := range []struct{ name, action, description string }{
		{"start", "start", "Start the BFT service"},
		{"restart", "restart", "Restart the BFT service"},
		{"end", "stop", "Stop the BFT service"},
	} {
		rootCmd.AddCommand(&cobra.Command{
			Use:   operation.name,
			Short: operation.description,
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				return upgrade.ControlPanelService(cmd.Context(), operation.action)
			},
		})
	}
}
