package verify

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"go.eggybyte.com/frpctl/internal/config"
	"go.eggybyte.com/frpctl/internal/output"
	"go.eggybyte.com/frpctl/internal/ssh"
)

type Verifier struct {
	httpClient *http.Client
}

func NewVerifier() *Verifier {
	return &Verifier{
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

func (v *Verifier) VerifyServer(cfg *config.Config) error {
	output.Step("Verifying server %s...", cfg.Server.SSH.Host)

	sshClient, err := ssh.NewClient(
		cfg.Server.SSH.Host,
		cfg.Server.SSH.User,
		cfg.Server.SSH.KeyPath,
		cfg.Server.SSH.Port,
	)
	if err != nil {
		return fmt.Errorf("connect to server: %w", err)
	}
	defer sshClient.Close()

	output.Info("  Checking systemd service status...")
	if err := v.checkServiceStatus(sshClient, "frps"); err != nil {
		if logErr := v.showServiceLogs(sshClient, "frps", 20); logErr != nil {
			output.Warning("  Failed to retrieve service logs: %v", logErr)
		}
		return fmt.Errorf("service status check: %w", err)
	}
	output.Success("  Service is active and running")

	output.Info("  Checking bind port %d...", cfg.Frps.BindPort)
	if err := v.checkPortWithRetry(cfg.Server.SSH.Host, cfg.Frps.BindPort, 3); err != nil {
		return fmt.Errorf("bind port check: %w", err)
	}
	output.Success("  Bind port %d is accessible", cfg.Frps.BindPort)

	output.Info("  Checking HAProxy service status...")
	if err := v.checkServiceStatus(sshClient, "haproxy"); err != nil {
		if logErr := v.showServiceLogs(sshClient, "haproxy", 20); logErr != nil {
			output.Warning("  Failed to retrieve HAProxy logs: %v", logErr)
		}
		return fmt.Errorf("haproxy service check: %w", err)
	}
	output.Success("  HAProxy service is active and running")

	publicIP := cfg.GetPublicIP()
	output.Info("  Checking data port %d...", cfg.Frps.DataPort)
	if err := v.checkPortWithRetry(publicIP, cfg.Frps.DataPort, 3); err != nil {
		return fmt.Errorf("data port check: %w", err)
	}
	output.Success("  Data port %d is accessible", cfg.Frps.DataPort)

	output.Info("  Checking dashboard port %d...", cfg.Frps.Dashboard.Port)
	if err := v.checkPortWithRetry(publicIP, cfg.Frps.Dashboard.Port, 3); err != nil {
		return fmt.Errorf("dashboard port check: %w", err)
	}
	output.Success("  Dashboard port %d is accessible", cfg.Frps.Dashboard.Port)

	output.Info("  Checking DNS resolution...")
	if err := v.checkDNS(publicIP, cfg.Clients); err != nil {
		return fmt.Errorf("dns check: %w", err)
	}
	output.Success("  DNS resolution is correct")

	output.Info("  Checking dashboard API...")
	if err := v.checkDashboard(cfg); err != nil {
		return fmt.Errorf("dashboard check: %w", err)
	}
	output.Success("  Dashboard API is responding")

	return nil
}

func (v *Verifier) VerifyClient(cfg *config.Config, clientName string) error {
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

	output.Step("Verifying client %s (%s)...", clientName, clientCfg.SSH.Host)

	sshClient, err := ssh.NewClient(
		clientCfg.SSH.Host,
		clientCfg.SSH.User,
		clientCfg.SSH.KeyPath,
		clientCfg.SSH.Port,
	)
	if err != nil {
		return fmt.Errorf("connect to client: %w", err)
	}
	defer sshClient.Close()

	serviceName := fmt.Sprintf("frpc-%s", clientName)
	output.Info("  Checking systemd service status...")
	if err := v.checkServiceStatus(sshClient, serviceName); err != nil {
		if logErr := v.showServiceLogs(sshClient, serviceName, 20); logErr != nil {
			output.Warning("  Failed to retrieve service logs: %v", logErr)
		}
		return fmt.Errorf("service status check: %w", err)
	}
	output.Success("  Service is active and running")

	publicIP := cfg.GetPublicIP()
	output.Info("  Checking DNS resolution...")
	if err := v.checkDNS(publicIP, []config.ClientConfig{*clientCfg}); err != nil {
		return fmt.Errorf("dns check: %w", err)
	}
	output.Success("  DNS resolution is correct")

	output.Info("  Checking HTTPS port 443...")
	if err := v.checkPortWithRetry(publicIP, 443, 3); err != nil {
		return fmt.Errorf("https port check: %w", err)
	}
	output.Success("  HTTPS port 443 is accessible")

	testDomain := strings.Replace(clientCfg.Domains[0], "*", "test", 1)
	output.Info("  Checking TLS handshake for %s...", testDomain)
	if err := v.checkTLS(publicIP, testDomain); err != nil {
		return fmt.Errorf("tls check: %w", err)
	}
	output.Success("  TLS handshake successful for %s", testDomain)

	output.Info("  Checking client status in dashboard...")
	if err := v.checkClientInDashboard(cfg, clientName); err != nil {
		return fmt.Errorf("dashboard client check: %w", err)
	}
	output.Success("  Client is online in dashboard")

	return nil
}

func (v *Verifier) checkDNS(publicIP string, clients []config.ClientConfig) error {
	for _, client := range clients {
		for _, domain := range client.Domains {
			testDomain := strings.Replace(domain, "*", "test", 1)
			ips, err := net.LookupIP(testDomain)
			if err != nil {
				return fmt.Errorf("lookup %s: %w", testDomain, err)
			}

			found := false
			for _, ip := range ips {
				if ip.String() == publicIP {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("domain %s does not resolve to %s", testDomain, publicIP)
			}
		}
	}
	return nil
}

func (v *Verifier) checkPort(host string, port int) error {
	addr := fmt.Sprintf("%s:%d", host, port)
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return fmt.Errorf("connect to %s: %w", addr, err)
	}
	conn.Close()
	return nil
}

func (v *Verifier) checkPortWithRetry(host string, port int, retries int) error {
	addr := fmt.Sprintf("%s:%d", host, port)
	var lastErr error
	for i := 0; i < retries; i++ {
		if i > 0 {
			time.Sleep(time.Second)
		}
		conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
		if err == nil {
			conn.Close()
			return nil
		}
		lastErr = err
	}
	return fmt.Errorf("connect to %s after %d attempts: %w", addr, retries, lastErr)
}

func (v *Verifier) checkTLS(host string, domain string) error {
	conn, err := tls.DialWithDialer(
		&net.Dialer{Timeout: 5 * time.Second},
		"tcp",
		fmt.Sprintf("%s:443", host),
		&tls.Config{
			ServerName:         domain,
			InsecureSkipVerify: true,
		},
	)
	if err != nil {
		return fmt.Errorf("tls handshake: %w", err)
	}
	conn.Close()
	return nil
}

func (v *Verifier) checkDashboard(cfg *config.Config) error {
	url := fmt.Sprintf("http://%s:%d/api/proxy/tcp", cfg.GetPublicIP(), cfg.Frps.Dashboard.Port)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	req.SetBasicAuth(cfg.Frps.Dashboard.User, cfg.Frps.Dashboard.Password)

	resp, err := v.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request dashboard: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("dashboard returned status %d: %s", resp.StatusCode, string(body))
	}

	return nil
}

func (v *Verifier) checkClientInDashboard(cfg *config.Config, clientName string) error {
	var clientCfg *config.ClientConfig
	for i := range cfg.Clients {
		if cfg.Clients[i].Name == clientName {
			clientCfg = &cfg.Clients[i]
			break
		}
	}
	if clientCfg == nil {
		return fmt.Errorf("client %s not found in config", clientName)
	}

	clientIP := clientCfg.SSH.Host

	url := fmt.Sprintf("http://%s:%d/api/proxy/tcp", cfg.GetPublicIP(), cfg.Frps.Dashboard.Port)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	req.SetBasicAuth(cfg.Frps.Dashboard.User, cfg.Frps.Dashboard.Password)

	resp, err := v.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request dashboard: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("dashboard returned status %d: %s", resp.StatusCode, string(body))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response body: %w", err)
	}

	var responseData map[string]interface{}
	if err := json.Unmarshal(body, &responseData); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}

	var proxies []map[string]interface{}
	if tcpProxies, ok := responseData["tcp"].([]interface{}); ok {
		for _, p := range tcpProxies {
			if proxy, ok := p.(map[string]interface{}); ok {
				proxies = append(proxies, proxy)
			}
		}
	} else if proxiesArray, ok := responseData["proxies"].([]interface{}); ok {
		for _, p := range proxiesArray {
			if proxy, ok := p.(map[string]interface{}); ok {
				proxies = append(proxies, proxy)
			}
		}
	} else {
		var proxiesArray []map[string]interface{}
		if err := json.Unmarshal(body, &proxiesArray); err == nil {
			proxies = proxiesArray
		} else {
			return fmt.Errorf("unexpected response format: %s", string(body))
		}
	}

	var matchedProxies []map[string]interface{}
	for _, proxy := range proxies {
		name, _ := proxy["name"].(string)
		status, _ := proxy["status"].(string)
		proxyType, _ := proxy["type"].(string)
		
		if proxyType == "tcp" && status == "online" {
			if name == "traefik-https" {
				matchedProxies = append(matchedProxies, proxy)
			}
			if strings.Contains(name, clientName) {
				return nil
			}
		}
	}

	if len(matchedProxies) == 0 {
		return fmt.Errorf("client %s not found or not online in dashboard", clientName)
	}

	if len(matchedProxies) == 1 {
		return nil
	}

	for _, proxy := range matchedProxies {
		client, _ := proxy["client"].(string)
		localIP, _ := proxy["localIP"].(string)
		
		if client != "" {
			if strings.Contains(client, clientIP) || strings.Contains(client, clientName) {
				return nil
			}
		}
		if localIP != "" && localIP == clientCfg.LocalTraefikHost {
			return nil
		}
	}

	return fmt.Errorf("client %s not found or not online in dashboard", clientName)
}

func (v *Verifier) checkServiceStatus(sshClient *ssh.Client, serviceName string) error {
	activeOutput, err := sshClient.Execute(fmt.Sprintf("systemctl is-active %s", serviceName))
	if err != nil {
		statusOutput, _ := sshClient.Execute(fmt.Sprintf("systemctl status %s --no-pager -l", serviceName))
		return fmt.Errorf("service is not active: %s\n%s", strings.TrimSpace(activeOutput), statusOutput)
	}

	status := strings.TrimSpace(activeOutput)
	if status != "active" {
		statusOutput, _ := sshClient.Execute(fmt.Sprintf("systemctl status %s --no-pager -l", serviceName))
		return fmt.Errorf("service status is '%s', expected 'active'\n%s", status, statusOutput)
	}

	enabledOutput, err := sshClient.Execute(fmt.Sprintf("systemctl is-enabled %s", serviceName))
	if err == nil {
		enabled := strings.TrimSpace(enabledOutput)
		if enabled != "enabled" {
			output.Info("    Service is not enabled (status: %s)", enabled)
		}
	}

	return nil
}

func (v *Verifier) showServiceLogs(sshClient *ssh.Client, serviceName string, lines int) error {
	output.Info("  Recent service logs (last %d lines):", lines)
	logOutput, err := sshClient.Execute(fmt.Sprintf("journalctl -u %s -n %d --no-pager", serviceName, lines))
	if err != nil {
		return fmt.Errorf("retrieve logs: %w", err)
	}

	logLines := strings.Split(strings.TrimSpace(logOutput), "\n")
	errorPattern := regexp.MustCompile(`(?i)(error|failed|failure|exception|panic)`)
	hasErrors := false

	for _, line := range logLines {
		if len(line) > 0 {
			if errorPattern.MatchString(line) {
				output.Error("    %s", line)
				hasErrors = true
			} else {
				output.Info("    %s", line)
			}
		}
	}

	if !hasErrors {
		output.Info("    No obvious errors found in recent logs")
	}

	return nil
}
