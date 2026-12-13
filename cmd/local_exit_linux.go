package cmd

import (
	"github.com/spf13/cobra"
	"h-ui/service/localexit"
)

func init() {
	var check bool
	setup := &cobra.Command{
		Use: "setup-local-exit", Short: "Initialize the optional local WireGuard Exit on a standard installation",
		Args: cobra.NoArgs, SilenceUsage: true,
		RunE: func(_ *cobra.Command, args []string) error { return localexit.Setup(check) },
	}
	setup.Flags().BoolVar(&check, "check", false, "Check local Exit prerequisites without writing files")
	rootCmd.AddCommand(setup)
	rootCmd.AddCommand(&cobra.Command{
		Use: "local-exit-runtime {apply|down}", Hidden: true, Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error { return localexit.RunSystem(args[0]) },
	})
}
