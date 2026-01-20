package commands

import (
	"fmt"

	"go.eggybyte.com/frpctl/internal/config"
	"go.eggybyte.com/frpctl/internal/output"
	"go.eggybyte.com/frpctl/internal/verify"

	"github.com/spf13/cobra"
)

func NewVerifyCommand() *cobra.Command {
	var configPath string

	cmd := &cobra.Command{
		Use:   "verify",
		Short: "Verify frps or frpc deployment status",
		Long:  "Check DNS, port connectivity, TLS handshake and Dashboard status",
	}

	verifyServerCmd := &cobra.Command{
		Use:   "server",
		Short: "Verify server",
		RunE: func(cmd *cobra.Command, args []string) error {
			if configPath == "" {
				configPath = getDefaultConfigPath()
			}

			var secretPath string
			path, err := config.GetDefaultSecretPath()
			if err == nil {
				secretPath = path
			}
			cfg, err := config.LoadWithSecret(configPath, secretPath)
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			verifier := verify.NewVerifier()
			if err := verifier.VerifyServer(cfg); err != nil {
				return fmt.Errorf("verify server: %w", err)
			}

			output.Success("All checks passed!")
			return nil
		},
	}

	verifyClientCmd := &cobra.Command{
		Use:   "client [name]",
		Short: "Verify client",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			clientName := args[0]

			if configPath == "" {
				configPath = getDefaultConfigPath()
			}

			var secretPath string
			path, err := config.GetDefaultSecretPath()
			if err == nil {
				secretPath = path
			}
			cfg, err := config.LoadWithSecret(configPath, secretPath)
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			verifier := verify.NewVerifier()
			if err := verifier.VerifyClient(cfg, clientName); err != nil {
				return fmt.Errorf("verify client: %w", err)
			}

			output.Success("All checks passed!")
			return nil
		},
	}

	cmd.AddCommand(verifyServerCmd)
	cmd.AddCommand(verifyClientCmd)

	cmd.PersistentFlags().StringVarP(&configPath, "config", "c", "", "Configuration file path (default: ~/.config/frpctl/config.yaml)")

	return cmd
}
