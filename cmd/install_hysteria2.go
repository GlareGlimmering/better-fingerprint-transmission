package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"h-ui/util"
)

var installHysteria2Cmd = &cobra.Command{
	Use:    "install-hysteria2",
	Short:  "Install the pinned BFT transport kernel",
	Hidden: true,
	Args:   cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if dataDir := os.Getenv("HUI_DATA"); dataDir != "" {
			if err := os.Chdir(dataDir); err != nil {
				return err
			}
		}
		var err error
		if len(args) == 1 {
			err = util.InstallPairedHysteria2File(args[0])
		} else {
			err = util.DownloadHysteria2(util.ManagedHysteria2Version())
		}
		if err != nil {
			return err
		}
		version, err := util.InstalledHysteria2Version()
		if err != nil {
			return err
		}
		fmt.Println("Hysteria2 installed:", version)
		return nil
	},
}

func init() { rootCmd.AddCommand(installHysteria2Cmd) }
