package cmd

import (
	"github.com/spf13/cobra"
	"h-ui/service/localexit"
)

func init() {
	rootCmd.AddCommand(&cobra.Command{
		Use: "local-exit-runtime {apply|down}", Hidden: true, Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error { return localexit.RunSystem(args[0]) },
	})
}
