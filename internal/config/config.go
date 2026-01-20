package config

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server      ServerConfig   `yaml:"server"`
	Frps        FrpsConfig     `yaml:"frps"`
	Clients     []ClientConfig `yaml:"clients"`
	FrpVersion  string         `yaml:"frp_version,omitempty"`
	BinaryDeploy string        `yaml:"binary_deploy,omitempty"` // "upload" or "download"
}

type SecretConfig struct {
	Token            string             `yaml:"token"`
	DashboardPassword string            `yaml:"dashboard_password"`
	Cloudflare       []CloudflareConfig `yaml:"cloudflare"`
}

type CloudflareConfig struct {
	APIToken string   `yaml:"api_token"`
	Domains  []string `yaml:"domains"`
	ZoneIDs  map[string]string `yaml:"zone_ids,omitempty"`
}

type ServerConfig struct {
	Token    string    `yaml:"token,omitempty"`
	SSH      SSHConfig `yaml:"ssh"`
}

type SSHConfig struct {
	Host    string `yaml:"host"`
	User    string `yaml:"user"`
	Port    int    `yaml:"port"`
	KeyPath string `yaml:"key_path"`
}

type FrpsConfig struct {
	BindPort          int           `yaml:"bind_port"`
	DataPort          int           `yaml:"data_port,omitempty"` // Port for TCP proxy data connections (default: bind_port + 1)
	Dashboard         DashboardConfig `yaml:"dashboard"`
}

type DashboardConfig struct {
	Port     int    `yaml:"port"`
	User     string `yaml:"user"`
	Password string `yaml:"password,omitempty"`
}

type ClientConfig struct {
	Name              string     `yaml:"name"`
	SSH               SSHConfig  `yaml:"ssh"`
	Domains           []string   `yaml:"domains"`
	LocalTraefikPort  int        `yaml:"local_traefik_port"`
	LocalTraefikHost  string     `yaml:"local_traefik_host"`
	BinaryDeploy      string     `yaml:"binary_deploy,omitempty"` // "upload" or "download", overrides global setting
}

func Load(path string) (*Config, error) {
	return LoadWithSecret(path, "")
}

func LoadWithSecret(configPath, secretPath string) (*Config, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("read config file: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	if secretPath == "" {
		secretPath, _ = GetDefaultSecretPath()
	}
	if secretPath != "" {
		if secret, err := LoadSecret(secretPath); err == nil {
			if secret.Token != "" {
				cfg.Server.Token = secret.Token
			}
			if secret.DashboardPassword != "" {
				cfg.Frps.Dashboard.Password = secret.DashboardPassword
			}
		}
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validate config: %w", err)
	}

	return &cfg, nil
}

func GetDefaultSecretPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "frpctl", "secret.yaml"), nil
}

func LoadSecret(path string) (*SecretConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read secret file: %w", err)
	}

	var secret SecretConfig
	if err := yaml.Unmarshal(data, &secret); err != nil {
		return nil, fmt.Errorf("parse secret file: %w", err)
	}

	return &secret, nil
}

func MarshalConfig(cfg *Config) ([]byte, error) {
	var buf strings.Builder
	encoder := yaml.NewEncoder(&buf)
	encoder.SetIndent(2)
	if err := encoder.Encode(cfg); err != nil {
		return nil, err
	}
	if err := encoder.Close(); err != nil {
		return nil, err
	}
	return []byte(buf.String()), nil
}

func SaveSecret(path string, secret *SecretConfig) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create secret directory: %w", err)
	}

	var buf strings.Builder
	encoder := yaml.NewEncoder(&buf)
	encoder.SetIndent(2)
	if err := encoder.Encode(secret); err != nil {
		return fmt.Errorf("marshal secret: %w", err)
	}
	if err := encoder.Close(); err != nil {
		return fmt.Errorf("close encoder: %w", err)
	}

	if err := os.WriteFile(path, []byte(buf.String()), 0600); err != nil {
		return fmt.Errorf("write secret file: %w", err)
	}

	return nil
}

func (c *Config) GetPublicIP() string {
	return c.Server.SSH.Host
}

func (c *Config) Validate() error {
	if err := c.Server.SSH.Validate(); err != nil {
		return fmt.Errorf("server.ssh: %w", err)
	}
	if c.Frps.BindPort == 0 {
		return fmt.Errorf("frps.bind_port is required")
	}
	if c.Frps.DataPort == 0 {
		c.Frps.DataPort = 8443
	}
	if err := c.Frps.Dashboard.Validate(); err != nil {
		return fmt.Errorf("frps.dashboard: %w", err)
	}
	for i, client := range c.Clients {
		if err := client.Validate(); err != nil {
			return fmt.Errorf("clients[%d]: %w", i, err)
		}
	}
	return nil
}

func (s *SSHConfig) Validate() error {
	if s.Host == "" {
		return fmt.Errorf("host is required")
	}
	if s.User == "" {
		return fmt.Errorf("user is required")
	}
	if s.Port == 0 {
		s.Port = 22
	}
	if s.KeyPath == "" {
		s.KeyPath = "~/.ssh/id_rsa"
	}
	expanded, err := expandPath(s.KeyPath)
	if err != nil {
		return fmt.Errorf("expand key_path: %w", err)
	}
	if _, err := os.Stat(expanded); err != nil {
		return fmt.Errorf("key file not found: %s", expanded)
	}
	return nil
}

func (d *DashboardConfig) Validate() error {
	if d.Port == 0 {
		return fmt.Errorf("port is required")
	}
	if d.User == "" {
		return fmt.Errorf("user is required")
	}
	return nil
}

func (c *ClientConfig) Validate() error {
	if c.Name == "" {
		return fmt.Errorf("name is required")
	}
	if err := c.SSH.Validate(); err != nil {
		return fmt.Errorf("ssh: %w", err)
	}
	if len(c.Domains) == 0 {
		return fmt.Errorf("domains is required")
	}
	if c.LocalTraefikPort == 0 {
		c.LocalTraefikPort = 443
	}
	if c.LocalTraefikHost == "" {
		c.LocalTraefikHost = "127.0.0.1"
	}
	return nil
}

func expandPath(path string) (string, error) {
	if len(path) > 0 && path[0] == '~' {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(home, path[1:])
	}
	return filepath.Abs(path)
}

func GetDefaultConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "frpctl", "config.yaml"), nil
}

// GetTemplateDir returns the directory containing template files
func GetTemplateDir() (string, error) {
	execPath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("get executable path: %w", err)
	}
	execDir := filepath.Dir(execPath)
	templateDir := filepath.Join(execDir, "templates")
	if _, err := os.Stat(templateDir); err == nil {
		return templateDir, nil
	}
	// Try relative path for development
	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get current directory: %w", err)
	}
	templateDir = filepath.Join(cwd, "templates")
	if _, err := os.Stat(templateDir); err == nil {
		return templateDir, nil
	}
	return "", fmt.Errorf("template directory not found")
}

// GenerateRandomString generates a random base64-encoded string of specified length
func GenerateRandomString(length int) (string, error) {
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("generate random bytes: %w", err)
	}
	return base64.URLEncoding.EncodeToString(bytes)[:length], nil
}

// DetectSSHKeys detects available SSH private keys in ~/.ssh directory
func DetectSSHKeys() ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("get home directory: %w", err)
	}

	sshDir := filepath.Join(home, ".ssh")
	if _, err := os.Stat(sshDir); os.IsNotExist(err) {
		return nil, nil
	}

	entries, err := os.ReadDir(sshDir)
	if err != nil {
		return nil, fmt.Errorf("read ssh directory: %w", err)
	}

	var keys []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		// Common SSH key file patterns (excluding .pub files and known_hosts)
		if strings.HasPrefix(name, "id_") && !strings.HasSuffix(name, ".pub") {
			keyPath := filepath.Join(sshDir, name)
			// Check if it's readable
			if _, err := os.Stat(keyPath); err == nil {
				keys = append(keys, keyPath)
			}
		}
	}

	return keys, nil
}

// GenerateConfigTemplate generates a configuration file with auto-generated values
func GenerateConfigTemplate(path string, token, dashboardPassword, sshKeyPath string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}

	cfg := Config{
		Server: ServerConfig{
			Token:    token,
			SSH: SSHConfig{
				Host:    "server.example.com",
				User:    "root",
				Port:    22,
				KeyPath: sshKeyPath,
			},
		},
		Frps: FrpsConfig{
			BindPort: 7000,
			DataPort: 8443,
			Dashboard: DashboardConfig{
				Port:     7500,
				User:     "admin",
				Password: dashboardPassword,
			},
		},
		FrpVersion: "0.52.3",
		Clients: []ClientConfig{
			{
				Name: "client1",
				SSH: SSHConfig{
					Host:    "192.168.1.100",
					User:    "root",
					Port:    22,
					KeyPath: sshKeyPath,
				},
				Domains: []string{
					"*.internal.example.com",
					"*.api.example.com",
				},
				LocalTraefikPort: 443,
				LocalTraefikHost: "127.0.0.1",
			},
		},
	}

	data, err := yaml.Marshal(&cfg)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}

	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("write config file: %w", err)
	}

	return nil
}
