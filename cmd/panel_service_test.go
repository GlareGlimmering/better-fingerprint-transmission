package cmd

import (
	"context"
	"testing"

	"github.com/spf13/cobra"
)

func TestPanelServiceCommandsUseTheirOwnActions(t *testing.T) {
	for _, tt := range []struct{ command, want string }{
		{"start", "start"},
		{"restart", "restart"},
		{"end", "stop"},
	} {
		t.Run(tt.command, func(t *testing.T) {
			cli := &cobra.Command{Use: "bft"}
			var got string
			addPanelServiceCommands(cli, func(_ context.Context, action string) error {
				got = action
				return nil
			})
			cli.SetArgs([]string{tt.command})
			if err := cli.Execute(); err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("systemctl action = %q, want %q", got, tt.want)
			}
		})
	}
}
