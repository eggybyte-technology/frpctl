package deploy

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.eggybyte.com/frpctl/internal/cloudflare"
	"go.eggybyte.com/frpctl/internal/config"
	"go.eggybyte.com/frpctl/internal/output"
	"go.eggybyte.com/frpctl/internal/ssh"
)

type Deployer struct {
	outputDir string
}

func NewDeployer(outputDir string) *Deployer {
	return &Deployer{
		outputDir: outputDir,
	}
}

func (d *Deployer) DeployServer(cfg *config.Config) error {
	output.Step("Connecting to server %s...", cfg.Server.SSH.Host)
	client, err := ssh.NewClient(
		cfg.Server.SSH.Host,
		cfg.Server.SSH.User,
		cfg.Server.SSH.KeyPath,
		cfg.Server.SSH.Port,
	)
	if err != nil {
		return fmt.Errorf("create ssh client: %w", err)
	}
	defer client.Close()

	serverDir := filepath.Join(d.outputDir, "server")

	output.Step("Ensuring frps binary...")
	binaryPath := filepath.Join(serverDir, "frps")
	binaryDeploy := cfg.BinaryDeploy
	if binaryDeploy == "" {
		binaryDeploy = "upload"
	}
	if err := d.ensureBinary(client, binaryPath, "/usr/local/bin/frps", "frps", cfg.FrpVersion, binaryDeploy); err != nil {
		return fmt.Errorf("ensure binary: %w", err)
	}

	output.Step("Uploading configuration...")
	configPath := filepath.Join(serverDir, "frps.toml")
	remoteConfigPath := "/etc/frp/frps.toml"
	if _, err := client.Execute(fmt.Sprintf("sudo rm -f '%s'", remoteConfigPath)); err != nil {
		output.Warning("Failed to remove old config file: %v", err)
	}
	if err := client.UploadFile(configPath, remoteConfigPath); err != nil {
		return fmt.Errorf("upload config: %w", err)
	}

	output.Step("Installing systemd service...")
	servicePath := filepath.Join(serverDir, "frps.service")
	if err := client.UploadFile(servicePath, "/etc/systemd/system/frps.service"); err != nil {
		return fmt.Errorf("upload service: %w", err)
	}

	output.Step("Reloading systemd...")
	if _, err := client.Execute("sudo systemctl daemon-reload"); err != nil {
		return fmt.Errorf("reload systemd: %w", err)
	}

	output.Step("Enabling service...")
	if _, err := client.Execute("sudo systemctl enable frps"); err != nil {
		return fmt.Errorf("enable service: %w", err)
	}

	output.Step("Starting service...")
	if _, err := client.Execute("sudo systemctl restart frps"); err != nil {
		return fmt.Errorf("restart service: %w", err)
	}

	output.Step("Ensuring HAProxy is installed...")
	if _, err := client.Execute("which haproxy || (sudo apt-get update && sudo apt-get install -y haproxy) || (sudo yum install -y haproxy)"); err != nil {
		output.Warning("HAProxy installation check failed, please install manually: %v", err)
	}

	output.Step("Uploading HAProxy configuration...")
	haproxyConfigPath := filepath.Join(serverDir, "haproxy.cfg")
	remoteHAProxyConfigPath := "/etc/haproxy/haproxy.cfg"
	if _, err := client.Execute(fmt.Sprintf("sudo mkdir -p /etc/haproxy && sudo rm -f '%s'", remoteHAProxyConfigPath)); err != nil {
		output.Warning("Failed to prepare HAProxy config directory: %v", err)
	}
	if err := client.UploadFile(haproxyConfigPath, remoteHAProxyConfigPath); err != nil {
		return fmt.Errorf("upload haproxy config: %w", err)
	}

	output.Step("Installing HAProxy systemd service...")
	haproxyServicePath := filepath.Join(serverDir, "haproxy.service")
	if err := client.UploadFile(haproxyServicePath, "/etc/systemd/system/haproxy.service"); err != nil {
		return fmt.Errorf("upload haproxy service: %w", err)
	}

	output.Step("Reloading systemd...")
	if _, err := client.Execute("sudo systemctl daemon-reload"); err != nil {
		return fmt.Errorf("reload systemd: %w", err)
	}

	output.Step("Enabling HAProxy service...")
	if _, err := client.Execute("sudo systemctl enable haproxy"); err != nil {
		return fmt.Errorf("enable haproxy service: %w", err)
	}

	output.Step("Starting HAProxy service...")
	if _, err := client.Execute("sudo systemctl restart haproxy"); err != nil {
		return fmt.Errorf("restart haproxy service: %w", err)
	}

	return nil
}

func (d *Deployer) DeployClient(cfg *config.Config, clientName string, secretPath string) error {
	var clientCfg *config.ClientConfig
	for i := range cfg.Clients {
		if cfg.Clients[i].Name == clientName {
			clientCfg = &cfg.Clients[i]
			break
		}
	}
	if clientCfg == nil {
		return fmt.Errorf("client %s not found", clientName)
	}

	if secretPath != "" {
		if err := d.syncCloudflareDNS(cfg, clientCfg, secretPath); err != nil {
			output.Warning("Failed to sync Cloudflare DNS: %v", err)
		}
	}

	output.Step("Connecting to client %s (%s)...", clientName, clientCfg.SSH.Host)
	client, err := ssh.NewClient(
		clientCfg.SSH.Host,
		clientCfg.SSH.User,
		clientCfg.SSH.KeyPath,
		clientCfg.SSH.Port,
	)
	if err != nil {
		return fmt.Errorf("create ssh client: %w", err)
	}
	defer client.Close()

	clientDir := filepath.Join(d.outputDir, "clients", clientName)

	output.Step("Ensuring frpc binary...")
	binaryPath := filepath.Join(clientDir, "frpc")
	binaryDeploy := clientCfg.BinaryDeploy
	if binaryDeploy == "" {
		binaryDeploy = cfg.BinaryDeploy
	}
	if binaryDeploy == "" {
		binaryDeploy = "upload"
	}
	frpVersion := cfg.FrpVersion
	if frpVersion == "" {
		frpVersion = "0.52.3"
	}
	if err := d.ensureBinary(client, binaryPath, "/usr/local/bin/frpc", "frpc", frpVersion, binaryDeploy); err != nil {
		return fmt.Errorf("ensure binary: %w", err)
	}

	output.Step("Uploading configuration...")
	configPath := filepath.Join(clientDir, fmt.Sprintf("frpc-%s.toml", clientName))
	remoteConfigPath := fmt.Sprintf("/etc/frp/frpc-%s.toml", clientName)
	if _, err := client.Execute(fmt.Sprintf("sudo rm -f '%s'", remoteConfigPath)); err != nil {
		output.Warning("Failed to remove old config file: %v", err)
	}
	if err := client.UploadFile(configPath, remoteConfigPath); err != nil {
		return fmt.Errorf("upload config: %w", err)
	}

	output.Step("Installing systemd service...")
	servicePath := filepath.Join(clientDir, fmt.Sprintf("frpc-%s.service", clientName))
	if err := client.UploadFile(servicePath, fmt.Sprintf("/etc/systemd/system/frpc-%s.service", clientName)); err != nil {
		return fmt.Errorf("upload service: %w", err)
	}

	output.Step("Reloading systemd...")
	if _, err := client.Execute("sudo systemctl daemon-reload"); err != nil {
		return fmt.Errorf("reload systemd: %w", err)
	}

	serviceName := fmt.Sprintf("frpc-%s", clientName)
	output.Step("Enabling service...")
	if _, err := client.Execute(fmt.Sprintf("sudo systemctl enable %s", serviceName)); err != nil {
		return fmt.Errorf("enable service: %w", err)
	}

	output.Step("Starting service...")
	if _, err := client.Execute(fmt.Sprintf("sudo systemctl restart %s", serviceName)); err != nil {
		return fmt.Errorf("restart service: %w", err)
	}

	return nil
}

func (d *Deployer) syncCloudflareDNS(cfg *config.Config, clientCfg *config.ClientConfig, secretPath string) error {
	secret, err := config.LoadSecret(secretPath)
	if err != nil {
		return fmt.Errorf("load secret: %w", err)
	}

	if len(secret.Cloudflare) == 0 {
		return nil
	}

	if err := cloudflare.ResolveZoneIDs(secret); err != nil {
		return fmt.Errorf("resolve zone ids: %w", err)
	}

	publicIP := cfg.GetPublicIP()
	for _, domain := range clientCfg.Domains {
		cfConfig, err := cloudflare.MatchDomainToToken(domain, secret.Cloudflare)
		if err != nil {
			output.Info("Skipping domain %s: %v", domain, err)
			continue
		}

		rootDomain := cloudflare.ExtractRootDomain(domain)
		zoneID, exists := cfConfig.ZoneIDs[rootDomain]
		if !exists {
			output.Info("Zone ID not found for %s, querying...", rootDomain)
			client := cloudflare.NewClient(cfConfig.APIToken)
			zoneID, err = client.GetZoneID(rootDomain)
			if err != nil {
				return fmt.Errorf("get zone id for %s: %w", rootDomain, err)
			}
			if cfConfig.ZoneIDs == nil {
				cfConfig.ZoneIDs = make(map[string]string)
			}
			cfConfig.ZoneIDs[rootDomain] = zoneID
		}

		var recordName string
		if strings.HasPrefix(domain, "*.") {
			recordName = domain
		} else {
			recordName = domain
		}

		output.Step("Syncing DNS record %s -> %s", recordName, publicIP)
		client := cloudflare.NewClient(cfConfig.APIToken)
		if err := client.UpsertDNSRecord(zoneID, "A", recordName, publicIP, 300); err != nil {
			return fmt.Errorf("upsert dns record for %s: %w", recordName, err)
		}
		output.Success("DNS record synced: %s -> %s", recordName, publicIP)
	}

	return nil
}

func (d *Deployer) ensureBinary(client *ssh.Client, localPath, remotePath, binaryName, frpVersion, deployMode string) error {
	exists, err := client.FileExists(remotePath)
	if err != nil {
		return err
	}
	if exists {
		output.Info("Binary %s already exists", remotePath)
		return nil
	}

	if deployMode == "download" {
		return d.downloadBinary(client, remotePath, binaryName, frpVersion)
	}

	if _, err := os.Stat(localPath); err != nil {
		return fmt.Errorf("binary not found at %s, please run 'frpctl render' first", localPath)
	}

	output.Step("Uploading binary %s...", binaryName)
	if err := client.UploadFile(localPath, remotePath); err != nil {
		return fmt.Errorf("upload binary: %w", err)
	}

	if _, err := client.Execute(fmt.Sprintf("sudo chmod +x %s", remotePath)); err != nil {
		return fmt.Errorf("make binary executable: %w", err)
	}

	return nil
}

func (d *Deployer) downloadBinary(client *ssh.Client, remotePath, binaryName, frpVersion string) error {
	if frpVersion == "" {
		return fmt.Errorf("frp_version is required for download mode")
	}

	output.Step("Detecting remote platform...")
	osType, arch, err := client.DetectPlatform()
	if err != nil {
		return fmt.Errorf("detect platform: %w", err)
	}

	url := fmt.Sprintf("https://github.com/fatedier/frp/releases/download/v%s/frp_%s_%s_%s.tar.gz",
		frpVersion, frpVersion, osType, arch)

	tempTarGz := fmt.Sprintf("/tmp/frp_%s_%s_%s.tar.gz", frpVersion, osType, arch)
	tempBinary := fmt.Sprintf("/tmp/%s", binaryName)

	output.Step("Downloading binary %s from GitHub...", binaryName)
	if err := client.DownloadBinary(url, tempTarGz); err != nil {
		return fmt.Errorf("download binary: %w", err)
	}

	output.Step("Extracting binary...")
	if err := client.ExtractTarGz(tempTarGz, tempBinary, binaryName); err != nil {
		return fmt.Errorf("extract binary: %w", err)
	}

	escapedTempBinary := strings.ReplaceAll(tempBinary, "'", "'\"'\"'")
	escapedRemotePath := strings.ReplaceAll(remotePath, "'", "'\"'\"'")
	if _, err := client.Execute(fmt.Sprintf("sudo mv '%s' '%s'", escapedTempBinary, escapedRemotePath)); err != nil {
		return fmt.Errorf("move binary to final location: %w", err)
	}

	if _, err := client.Execute(fmt.Sprintf("sudo chmod +x %s", remotePath)); err != nil {
		return fmt.Errorf("make binary executable: %w", err)
	}

	return nil
}
