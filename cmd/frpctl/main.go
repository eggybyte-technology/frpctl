package main

import (
	"os"

	"go.eggybyte.com/frpctl/cmd/frpctl/commands"
	"go.eggybyte.com/frpctl/internal/output"

	"github.com/spf13/cobra"
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "frpctl",
		Short: "FRP management tool",
		Long:  "A minimal FRP management tool for managing FRP-based intranet penetration services",
	}

	rootCmd.AddCommand(commands.NewInitCommand())
	rootCmd.AddCommand(commands.NewRenderCommand())
	rootCmd.AddCommand(commands.NewDeployCommand())
	rootCmd.AddCommand(commands.NewVerifyCommand())

	if err := rootCmd.Execute(); err != nil {
		output.Error("%v", err)
		os.Exit(1)
	}
}
