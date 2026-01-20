package commands

import (
	"fmt"

	"go.eggybyte.com/frpctl/internal/config"
	"go.eggybyte.com/frpctl/internal/deploy"
	"go.eggybyte.com/frpctl/internal/output"

	"github.com/spf13/cobra"
)

func NewDeployCommand() *cobra.Command {
	var configPath string
	var secretPath string
	var outputDir string

	cmd := &cobra.Command{
		Use:   "deploy",
		Short: "Deploy frps or frpc to target machine",
		Long:  "Deploy configuration files and install systemd services via SSH",
	}

	deployServerCmd := &cobra.Command{
		Use:   "server",
		Short: "Deploy frps to server",
		RunE: func(cmd *cobra.Command, args []string) error {
			if configPath == "" {
				configPath = getDefaultConfigPath()
			}
			if secretPath == "" {
				path, err := config.GetDefaultSecretPath()
				if err == nil {
					secretPath = path
				}
			}
			if outputDir == "" {
				outputDir = ".frpctl"
			}

			cfg, err := config.LoadWithSecret(configPath, secretPath)
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			deployer := deploy.NewDeployer(outputDir)
			if err := deployer.DeployServer(cfg); err != nil {
				return fmt.Errorf("deploy server: %w", err)
			}

			output.Success("Server deployed successfully")
			return nil
		},
	}

	deployClientCmd := &cobra.Command{
		Use:   "client [name]",
		Short: "Deploy frpc to client",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			clientName := args[0]

			if configPath == "" {
				configPath = getDefaultConfigPath()
			}
			if secretPath == "" {
				path, err := config.GetDefaultSecretPath()
				if err == nil {
					secretPath = path
				}
			}
			if outputDir == "" {
				outputDir = ".frpctl"
			}

			cfg, err := config.LoadWithSecret(configPath, secretPath)
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			deployer := deploy.NewDeployer(outputDir)
			if err := deployer.DeployClient(cfg, clientName, secretPath); err != nil {
				return fmt.Errorf("deploy client: %w", err)
			}

			output.Success("Client %s deployed successfully", clientName)
			return nil
		},
	}

	cmd.AddCommand(deployServerCmd)
	cmd.AddCommand(deployClientCmd)

	cmd.PersistentFlags().StringVarP(&configPath, "config", "c", "", "Configuration file path (default: ~/.config/frpctl/config.yaml)")
	cmd.PersistentFlags().StringVarP(&secretPath, "secret", "s", "", "Secret file path (default: ~/.config/frpctl/secret.yaml)")
	cmd.PersistentFlags().StringVarP(&outputDir, "output", "o", ".frpctl", "Output directory")

	return cmd
}
