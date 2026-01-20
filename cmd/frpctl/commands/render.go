package commands

import (
	"fmt"
	"os"
	"path/filepath"

	"go.eggybyte.com/frpctl/internal/config"
	"go.eggybyte.com/frpctl/internal/download"
	"go.eggybyte.com/frpctl/internal/output"
	"go.eggybyte.com/frpctl/internal/render"

	"github.com/spf13/cobra"
)

func NewRenderCommand() *cobra.Command {
	var configPath string
	var outputDir string

	cmd := &cobra.Command{
		Use:   "render",
		Short: "Generate frps and frpc configuration files",
		Long:  "Generate frps.toml, frpc.toml and systemd unit files from configuration file",
		RunE: func(cmd *cobra.Command, args []string) error {
			if configPath == "" {
				configPath = getDefaultConfigPath()
			}
			if outputDir == "" {
				outputDir = ".frpctl"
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

			frpVersion := cfg.FrpVersion
			if frpVersion == "" {
				frpVersion = "0.52.3"
			}

			serverDir := filepath.Join(outputDir, "server")
			serverFrpsPath := filepath.Join(serverDir, "frps")
			if !fileExists(serverFrpsPath) {
				if err := os.MkdirAll(serverDir, 0755); err != nil {
					return fmt.Errorf("create server directory: %w", err)
				}
				if err := download.DownloadFRPBinary(frpVersion, "frps", serverDir); err != nil {
					return fmt.Errorf("download frps: %w", err)
				}
			}

			clientsDir := filepath.Join(outputDir, "clients")
			for _, client := range cfg.Clients {
				clientDir := filepath.Join(clientsDir, client.Name)
				clientFrpcPath := filepath.Join(clientDir, "frpc")
				if !fileExists(clientFrpcPath) {
					if err := os.MkdirAll(clientDir, 0755); err != nil {
						return fmt.Errorf("create client directory: %w", err)
					}
					if err := download.DownloadFRPBinary(frpVersion, "frpc", clientDir); err != nil {
						return fmt.Errorf("download frpc for %s: %w", client.Name, err)
					}
				}
			}

			renderer := render.NewRenderer(outputDir)
			if err := renderer.RenderAll(cfg); err != nil {
				return fmt.Errorf("render: %w", err)
			}

			output.Success("Configuration files generated in %s/", outputDir)
			return nil
		},
	}

	cmd.Flags().StringVarP(&configPath, "config", "c", "", "Configuration file path (default: ~/.config/frpctl/config.yaml)")
	cmd.Flags().StringVarP(&outputDir, "output", "o", ".frpctl", "Output directory")

	return cmd
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
