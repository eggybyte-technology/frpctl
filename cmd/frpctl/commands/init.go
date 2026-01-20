package commands

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"go.eggybyte.com/frpctl/internal/config"
	"go.eggybyte.com/frpctl/internal/output"

	"github.com/spf13/cobra"
)

func NewInitCommand() *cobra.Command {
	var configPath string
	var secretPath string
	var force bool

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Generate configuration file template",
		Long:  "Generate configuration file template at specified path (default: ~/.config/frpctl/config.yaml)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if configPath == "" {
				path, err := config.GetDefaultConfigPath()
				if err != nil {
					return fmt.Errorf("get default config path: %w", err)
				}
				configPath = path
			}

			if secretPath == "" {
				path, err := config.GetDefaultSecretPath()
				if err != nil {
					return fmt.Errorf("get default secret path: %w", err)
				}
				secretPath = path
			}

			if _, err := os.Stat(configPath); err == nil {
				if !force {
					return fmt.Errorf("configuration file already exists: %s (use -f to force overwrite)", configPath)
				}
				output.Info("Overwriting existing configuration file: %s", configPath)
			}

			if _, err := os.Stat(secretPath); err == nil {
				if !force {
					return fmt.Errorf("secret file already exists: %s (use -f to force overwrite)", secretPath)
				}
				output.Info("Overwriting existing secret file: %s", secretPath)
			}

			reader := bufio.NewReader(os.Stdin)
			interactive := askYesNo(reader, "Enter interactive mode?", true)
			
			if interactive {
				return runInteractiveInit(reader, configPath, secretPath)
			}

			return copyTemplate(configPath, secretPath)
		},
	}

	cmd.Flags().StringVarP(&configPath, "config", "c", "", "Configuration file path (default: ~/.config/frpctl/config.yaml)")
	cmd.Flags().StringVarP(&secretPath, "secret", "s", "", "Secret file path (default: ~/.config/frpctl/secret.yaml)")
	cmd.Flags().BoolVarP(&force, "force", "f", false, "Force overwrite existing configuration file")

	return cmd
}

func runInteractiveInit(reader *bufio.Reader, configPath, secretPath string) error {
	cfg := config.Config{}
	secret := config.SecretConfig{}

	output.Step("Server Configuration")
	serverIP := askInput(reader, "Server IP", "")
	if serverIP == "" {
		return fmt.Errorf("server IP is required")
	}

	sshUser := askInput(reader, "SSH user", "root")
	sshKeyPath := askSSHKey(reader)
	sshPort := askInt(reader, "SSH port", 22)

	frpsBindPort := askInt(reader, "FRPS bind port", 7000)
	frpsDataPort := askInt(reader, "FRPS data port", 8443)
	dashboardPort := askInt(reader, "Dashboard port", 7500)
	dashboardUser := askInput(reader, "Dashboard user", "admin")

	token, err := config.GenerateRandomString(32)
	if err != nil {
		return fmt.Errorf("generate token: %w", err)
	}

	dashboardPassword, err := config.GenerateRandomString(16)
	if err != nil {
		return fmt.Errorf("generate dashboard password: %w", err)
	}

	numClients := askInt(reader, "Number of clients", 1)

	secret.Token = token
	secret.DashboardPassword = dashboardPassword

	cfg.Server = config.ServerConfig{
		SSH: config.SSHConfig{
			Host:    serverIP,
			User:    sshUser,
			Port:    sshPort,
			KeyPath: sshKeyPath,
		},
	}

	cfg.Frps = config.FrpsConfig{
		BindPort: frpsBindPort,
		DataPort: frpsDataPort,
		Dashboard: config.DashboardConfig{
			Port:     dashboardPort,
			User:     dashboardUser,
		},
	}

	cfg.Clients = make([]config.ClientConfig, 0, numClients)
	for i := 0; i < numClients; i++ {
		output.Step("Client %d Configuration", i+1)
		clientName := askInput(reader, fmt.Sprintf("Client %d name", i+1), fmt.Sprintf("client%d", i+1))
		clientSSHHost := askInput(reader, fmt.Sprintf("Client %d SSH host", i+1), "")
		if clientSSHHost == "" {
			return fmt.Errorf("client %d SSH host is required", i+1)
		}
		clientSSHUser := askInput(reader, fmt.Sprintf("Client %d SSH user", i+1), "root")
		clientSSHKeyPath := askSSHKey(reader)
		clientSSHPort := askInt(reader, fmt.Sprintf("Client %d SSH port", i+1), 22)

		domainsStr := askInput(reader, fmt.Sprintf("Client %d domains (comma-separated)", i+1), "")
		if domainsStr == "" {
			return fmt.Errorf("client %d domains are required", i+1)
		}
		domains := strings.Split(domainsStr, ",")
		for j := range domains {
			domains[j] = strings.TrimSpace(domains[j])
		}

		localTraefikPort := askInt(reader, fmt.Sprintf("Client %d local Traefik port", i+1), 443)
		localTraefikHost := askInput(reader, fmt.Sprintf("Client %d local Traefik host", i+1), "127.0.0.1")

		cfg.Clients = append(cfg.Clients, config.ClientConfig{
			Name: clientName,
			SSH: config.SSHConfig{
				Host:    clientSSHHost,
				User:    clientSSHUser,
				Port:    clientSSHPort,
				KeyPath: clientSSHKeyPath,
			},
			Domains:          domains,
			LocalTraefikPort: localTraefikPort,
			LocalTraefikHost: localTraefikHost,
		})
	}

	output.Step("Cloudflare Configuration")
	useCloudflare := askYesNo(reader, "Configure Cloudflare DNS?", false)
	if useCloudflare {
		for {
			apiToken := askInput(reader, "Cloudflare API token", "")
			if apiToken == "" {
				break
			}
			domainsStr := askInput(reader, "Domains for this token (comma-separated)", "")
			if domainsStr == "" {
				break
			}
			domains := strings.Split(domainsStr, ",")
			for j := range domains {
				domains[j] = strings.TrimSpace(domains[j])
			}

			secret.Cloudflare = append(secret.Cloudflare, config.CloudflareConfig{
				APIToken: apiToken,
				Domains:  domains,
				ZoneIDs:  make(map[string]string),
			})

			if !askYesNo(reader, "Add another Cloudflare token?", false) {
				break
			}
		}
	}

	if err := saveConfig(configPath, &cfg); err != nil {
		return fmt.Errorf("save config: %w", err)
	}

	if err := config.SaveSecret(secretPath, &secret); err != nil {
		return fmt.Errorf("save secret: %w", err)
	}
	output.Success("Secret file generated at %s", secretPath)

	output.Success("Configuration file generated at %s", configPath)
	output.Info("Generated token: %s", token)
	output.Info("Generated dashboard password: %s", dashboardPassword)
	return nil
}

func copyTemplate(configPath, secretPath string) error {
	templatePath, err := config.GetTemplateDir()
	if err != nil {
		return fmt.Errorf("get template dir: %w", err)
	}

	templateFile := filepath.Join(templatePath, "config.yaml.tmpl")
	if _, err := os.Stat(templateFile); err != nil {
		return fmt.Errorf("template file not found: %s", templateFile)
	}

	data, err := os.ReadFile(templateFile)
	if err != nil {
		return fmt.Errorf("read template: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(configPath), 0755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}

	if err := os.WriteFile(configPath, data, 0644); err != nil {
		return fmt.Errorf("write config file: %w", err)
	}

	secret := config.SecretConfig{
		Cloudflare: []config.CloudflareConfig{},
	}
	if err := config.SaveSecret(secretPath, &secret); err != nil {
		return fmt.Errorf("save secret: %w", err)
	}

	output.Success("Configuration file copied from template to %s", configPath)
	output.Success("Secret file generated at %s", secretPath)
	return nil
}

func saveConfig(path string, cfg *config.Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}

	data, err := config.MarshalConfig(cfg)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}

	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("write config file: %w", err)
	}

	return nil
}

func askInput(reader *bufio.Reader, prompt string, defaultValue string) string {
	if defaultValue != "" {
		fmt.Printf("%s [%s]: ", prompt, defaultValue)
	} else {
		fmt.Printf("%s: ", prompt)
	}
	input, _ := reader.ReadString('\n')
	input = strings.TrimSpace(input)
	if input == "" {
		return defaultValue
	}
	return input
}

func askInt(reader *bufio.Reader, prompt string, defaultValue int) int {
	fmt.Printf("%s [%d]: ", prompt, defaultValue)
	input, _ := reader.ReadString('\n')
	input = strings.TrimSpace(input)
	if input == "" {
		return defaultValue
	}
	val, err := strconv.Atoi(input)
	if err != nil {
		return defaultValue
	}
	return val
}

func askYesNo(reader *bufio.Reader, prompt string, defaultValue bool) bool {
	if defaultValue {
		fmt.Printf("%s [Y/n]: ", prompt)
	} else {
		fmt.Printf("%s [y/N]: ", prompt)
	}
	input, _ := reader.ReadString('\n')
	input = strings.TrimSpace(strings.ToLower(input))
	if input == "" {
		return defaultValue
	}
	return input == "y" || input == "yes"
}

func askSSHKey(reader *bufio.Reader) string {
	keys, err := config.DetectSSHKeys()
	if err != nil || len(keys) == 0 {
		return askInput(reader, "SSH key path", "~/.ssh/id_rsa")
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return askInput(reader, "SSH key path", "~/.ssh/id_rsa")
	}

	var defaultKeyPath string
	relPath, err := filepath.Rel(home, keys[0])
	if err != nil {
		defaultKeyPath = keys[0]
	} else {
		defaultKeyPath = "~/" + relPath
	}

	output.Info("Found SSH keys:")
	for i, key := range keys {
		relPath, err := filepath.Rel(home, key)
		if err != nil {
			relPath = key
		} else {
			relPath = "~/" + relPath
		}
		output.Info("  [%d] %s", i+1, relPath)
	}

	for {
		fmt.Printf("Select SSH key (1-%d) or press Enter for default [%s]: ", len(keys), defaultKeyPath)
		input, _ := reader.ReadString('\n')
		input = strings.TrimSpace(input)
		if input == "" {
			return defaultKeyPath
		}

		index, err := strconv.Atoi(input)
		if err != nil || index < 1 || index > len(keys) {
			output.Error("Invalid selection, please try again")
			continue
		}

		selectedKey := keys[index-1]
		relPath, err := filepath.Rel(home, selectedKey)
		if err != nil {
			relPath = selectedKey
		} else {
			relPath = "~/" + relPath
		}
		return relPath
	}
}
