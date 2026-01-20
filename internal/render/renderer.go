package render

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"go.eggybyte.com/frpctl/internal/config"
)

type Renderer struct {
	outputDir   string
	templateDir string
}

func NewRenderer(outputDir string) *Renderer {
	return &Renderer{
		outputDir:   outputDir,
		templateDir: getTemplateDir(),
	}
}

func getTemplateDir() string {
	// Try executable directory first
	if execPath, err := os.Executable(); err == nil {
		templateDir := filepath.Join(filepath.Dir(execPath), "templates")
		if _, err := os.Stat(templateDir); err == nil {
			return templateDir
		}
	}
	// Try current working directory for development
	if cwd, err := os.Getwd(); err == nil {
		templateDir := filepath.Join(cwd, "templates")
		if _, err := os.Stat(templateDir); err == nil {
			return templateDir
		}
	}
	return "templates"
}

func (r *Renderer) RenderAll(cfg *config.Config) error {
	if err := os.MkdirAll(r.outputDir, 0755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	if err := r.renderFrps(cfg); err != nil {
		return fmt.Errorf("render frps: %w", err)
	}

	if err := r.renderFrpsService(cfg); err != nil {
		return fmt.Errorf("render frps service: %w", err)
	}

	if err := r.renderHAProxy(cfg); err != nil {
		return fmt.Errorf("render haproxy: %w", err)
	}

	if err := r.renderHAProxyService(cfg); err != nil {
		return fmt.Errorf("render haproxy service: %w", err)
	}

	for _, client := range cfg.Clients {
		if err := r.renderFrpc(client, cfg.Server, cfg.Frps.BindPort, cfg.Frps.DataPort); err != nil {
			return fmt.Errorf("render frpc for %s: %w", client.Name, err)
		}
		if err := r.renderFrpcService(client); err != nil {
			return fmt.Errorf("render frpc service for %s: %w", client.Name, err)
		}
	}

	return nil
}

func (r *Renderer) renderFrps(cfg *config.Config) error {
	templatePath := filepath.Join(r.templateDir, "frps.toml.tmpl")
	tmplData, err := os.ReadFile(templatePath)
	if err != nil {
		return fmt.Errorf("read template file: %w", err)
	}

	t, err := template.New("frps").Parse(string(tmplData))
	if err != nil {
		return fmt.Errorf("parse template: %w", err)
	}

	serverDir := filepath.Join(r.outputDir, "server")
	if err := os.MkdirAll(serverDir, 0755); err != nil {
		return fmt.Errorf("create server directory: %w", err)
	}
	path := filepath.Join(serverDir, "frps.toml")
	return r.writeTemplate(t, path, cfg)
}

func (r *Renderer) renderFrpsService(cfg *config.Config) error {
	templatePath := filepath.Join(r.templateDir, "frps.service.tmpl")
	tmplData, err := os.ReadFile(templatePath)
	if err != nil {
		return fmt.Errorf("read template file: %w", err)
	}

	t, err := template.New("frps.service").Parse(string(tmplData))
	if err != nil {
		return fmt.Errorf("parse template: %w", err)
	}

	serverDir := filepath.Join(r.outputDir, "server")
	if err := os.MkdirAll(serverDir, 0755); err != nil {
		return fmt.Errorf("create server directory: %w", err)
	}
	path := filepath.Join(serverDir, "frps.service")
	return r.writeTemplate(t, path, cfg)
}

func (r *Renderer) renderFrpc(client config.ClientConfig, server config.ServerConfig, bindPort int, dataPort int) error {
	templatePath := filepath.Join(r.templateDir, "frpc.toml.tmpl")
	tmplData, err := os.ReadFile(templatePath)
	if err != nil {
		return fmt.Errorf("read template file: %w", err)
	}

	t, err := template.New("frpc").Funcs(template.FuncMap{
		"sanitizeDomain": func(domain string) string {
			domain = strings.ReplaceAll(domain, "*", "wildcard")
			domain = strings.ReplaceAll(domain, ".", "-")
			return domain
		},
	}).Parse(string(tmplData))
	if err != nil {
		return fmt.Errorf("parse template: %w", err)
	}

	data := struct {
		Server   config.ServerConfig
		BindPort int
		DataPort int
		Client   config.ClientConfig
	}{
		Server:   server,
		BindPort: bindPort,
		DataPort: dataPort,
		Client:   client,
	}

	clientDir := filepath.Join(r.outputDir, "clients", client.Name)
	if err := os.MkdirAll(clientDir, 0755); err != nil {
		return fmt.Errorf("create client directory: %w", err)
	}
	path := filepath.Join(clientDir, fmt.Sprintf("frpc-%s.toml", client.Name))
	return r.writeTemplate(t, path, data)
}

func (r *Renderer) renderFrpcService(client config.ClientConfig) error {
	templatePath := filepath.Join(r.templateDir, "frpc.service.tmpl")
	tmplData, err := os.ReadFile(templatePath)
	if err != nil {
		return fmt.Errorf("read template file: %w", err)
	}

	t, err := template.New("frpc.service").Parse(string(tmplData))
	if err != nil {
		return fmt.Errorf("parse template: %w", err)
	}

	clientDir := filepath.Join(r.outputDir, "clients", client.Name)
	if err := os.MkdirAll(clientDir, 0755); err != nil {
		return fmt.Errorf("create client directory: %w", err)
	}
	path := filepath.Join(clientDir, fmt.Sprintf("frpc-%s.service", client.Name))
	return r.writeTemplate(t, path, client)
}

func (r *Renderer) renderHAProxy(cfg *config.Config) error {
	templatePath := filepath.Join(r.templateDir, "haproxy.cfg.tmpl")
	tmplData, err := os.ReadFile(templatePath)
	if err != nil {
		return fmt.Errorf("read template file: %w", err)
	}

	t, err := template.New("haproxy").Parse(string(tmplData))
	if err != nil {
		return fmt.Errorf("parse template: %w", err)
	}

	serverDir := filepath.Join(r.outputDir, "server")
	if err := os.MkdirAll(serverDir, 0755); err != nil {
		return fmt.Errorf("create server directory: %w", err)
	}
	path := filepath.Join(serverDir, "haproxy.cfg")
	return r.writeTemplate(t, path, cfg)
}

func (r *Renderer) renderHAProxyService(cfg *config.Config) error {
	templatePath := filepath.Join(r.templateDir, "haproxy.service.tmpl")
	tmplData, err := os.ReadFile(templatePath)
	if err != nil {
		return fmt.Errorf("read template file: %w", err)
	}

	t, err := template.New("haproxy.service").Parse(string(tmplData))
	if err != nil {
		return fmt.Errorf("parse template: %w", err)
	}

	serverDir := filepath.Join(r.outputDir, "server")
	if err := os.MkdirAll(serverDir, 0755); err != nil {
		return fmt.Errorf("create server directory: %w", err)
	}
	path := filepath.Join(serverDir, "haproxy.service")
	return r.writeTemplate(t, path, cfg)
}

func (r *Renderer) writeTemplate(t *template.Template, path string, data interface{}) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create file: %w", err)
	}
	defer f.Close()

	if err := t.Execute(f, data); err != nil {
		return fmt.Errorf("execute template: %w", err)
	}

	return nil
}
