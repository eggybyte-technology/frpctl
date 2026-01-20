# frpctl

A minimal FRP management tool for managing FRP-based intranet penetration services.

## Features

- **Interactive Configuration**: Generate configuration files through an interactive wizard
- **Template Rendering**: Generate frps/frpc configuration files and systemd unit files from unified configuration
- **One-Click Deployment**: Deploy configurations via SSH and install systemd services
- **DNS Synchronization**: Automatically sync DNS records to Cloudflare during client deployment
- **Health Verification**: Verify DNS resolution, port connectivity, TLS handshake, and Dashboard status

## Installation

### Using go install (Recommended)

```bash
go install go.eggybyte.com/frpctl/cmd/frpctl@latest
```

This will install `frpctl` to `$GOPATH/bin` (or `$HOME/go/bin` if `GOPATH` is not set). Make sure `$GOPATH/bin` is in your `PATH`.

### Build from Source

```bash
git clone <repository-url>
cd frpctl
go build -o .frpctl/frpctl ./cmd/frpctl
```

Or using Task:

```bash
task build
```

## Quick Start

### Initialize Configuration

Run the interactive configuration wizard:

```bash
frpctl init
```

This will:
- Prompt for server and client configuration
- Generate secure tokens and passwords automatically
- Create `~/.config/frpctl/config.yaml` (public configuration)
- Create `~/.config/frpctl/secret.yaml` (sensitive data: tokens, passwords, Cloudflare API tokens)

### Workflow

```bash
# 1. Initialize configuration (if not done)
frpctl init

# 2. Render configuration files
frpctl render

# 3. Deploy server
frpctl deploy server

# 4. Deploy client (with optional Cloudflare DNS sync)
frpctl deploy client client1

# 5. Verify deployment
frpctl verify server
frpctl verify client client1
```

## Prerequisites

- Go 1.22+
- SSH key access to target machines (server and clients)
- FRP binaries (frps/frpc) available in `bin/` directory or pre-installed on target machines
- Traefik running on clients (for TLS termination)
- Cloudflare API token (optional, for DNS synchronization)

## Configuration Files

### config.yaml

Public configuration file (default: `~/.config/frpctl/config.yaml`):

```yaml
server:
  ssh:
    host: "server.example.com"
    user: "root"
    port: 22
    key_path: "~/.ssh/id_ed25519"

frps:
  bind_port: 7000
  dashboard:
    port: 7500
    user: "admin"

clients:
  - name: "client1"
    ssh:
      host: "192.168.1.100"
      user: "root"
      port: 22
      key_path: "~/.ssh/id_ed25519"
    domains:
      - "*.internal.example.com"
      - "*.api.example.com"
    local_traefik_port: 443
    local_traefik_host: "127.0.0.1"
```

### secret.yaml

Sensitive data file (default: `~/.config/frpctl/secret.yaml`, permissions: 0600):

```yaml
token: "generated-server-token"
dashboard_password: "generated-dashboard-password"
cloudflare:
  - api_token: "your-cloudflare-api-token"
    domains:
      - "example.com"
    zone_ids: {}
```

## Commands

### init

Interactive configuration wizard:

```bash
frpctl init [-f] [--config path] [--secret path]
```

- `-f`: Force overwrite existing configuration files
- Generates both `config.yaml` and `secret.yaml`
- Automatically generates secure tokens and passwords

### render

Generate configuration files:

```bash
frpctl render [--config path] [--output dir]
```

Default output directory is `.frpctl/`. Generates:
- `frps.toml` - FRP server configuration
- `frps.service` - systemd unit file for frps
- `haproxy.cfg` - HAProxy configuration (forwards 443 to frps internal port)
- `haproxy.service` - systemd unit file for HAProxy
- `frpc-{name}.toml` - FRP client configuration for each client
- `frpc-{name}.service` - systemd unit file for each client

### deploy

Deploy to target machines:

```bash
# Deploy server
frpctl deploy server [--config path] [--secret path] [--output dir] [--binary-dir dir]

# Deploy client
frpctl deploy client <name> [--config path] [--secret path] [--output dir] [--binary-dir dir]
```

Default output directory is `.frpctl/`. Default binary directory is `bin/`.

Deployment process:
1. SSH connection to target machine
2. Ensure FRP binary exists (upload if missing)
3. Upload configuration files
4. Install and enable systemd service
5. Start service
6. (Server only) Install HAProxy, upload HAProxy config, and start HAProxy service
7. (Client only) Sync DNS records to Cloudflare if configured

### verify

Verify deployment status:

```bash
# Verify server
frpctl verify server [--config path]

# Verify client
frpctl verify client <name> [--config path]
```

Verification checks:
- **Server**: 
  - Systemd service status (frps active/running)
  - HAProxy service status (active/running)
  - Bind port connectivity (with retry)
  - Dashboard port connectivity (with retry)
  - HTTPS port 443 connectivity (HAProxy)
  - DNS resolution for client domains
  - Dashboard API health
  - Service logs (shown on failure)
- **Client**: 
  - Systemd service status (active/running)
  - DNS resolution for client domains
  - HTTPS port 443 connectivity (with retry)
  - TLS handshake validation
  - Client online status in Dashboard
  - Service logs (shown on failure)

## Project Structure

```
frpctl/
├── README.md              # This file
├── Taskfile.yml           # Task runner configuration
├── go.mod                 # Go module definition
├── cmd/frpctl/           # CLI entry point
│   ├── main.go
│   └── commands/        # Command implementations
│       ├── init.go      # Interactive configuration wizard
│       ├── render.go    # Template rendering
│       ├── deploy.go     # Deployment logic
│       └── verify.go     # Verification logic
├── internal/             # Internal packages
│   ├── config/          # Configuration parsing and management
│   ├── render/          # Template rendering engine
│   ├── deploy/           # Deployment orchestrator
│   ├── verify/           # Health verification
│   ├── ssh/              # SSH client wrapper
│   ├── cloudflare/       # Cloudflare DNS API client
│   └── output/           # Unified output formatting
├── templates/            # Configuration templates
│   ├── config.yaml.tmpl  # Configuration template
│   ├── frps.toml.tmpl    # FRP server template
│   ├── frpc.toml.tmpl    # FRP client template
│   └── *.service.tmpl    # systemd unit templates
├── .frpctl/              # Build output directory (generated)
└── docs/                 # Documentation
    ├── ARCHITECTURE.md   # Architecture overview
    ├── DESIGN.md         # Design decisions
    └── FRP_CONFIGURATION.md  # FRP configuration format reference
```

## Documentation

See [docs/](./docs/) for detailed documentation:
- [Architecture](./docs/ARCHITECTURE.md) - System architecture and components
- [Design](./docs/DESIGN.md) - Design decisions and rationale
- [FRP Configuration](./docs/FRP_CONFIGURATION.md) - FRP configuration format reference (v0.66.0+)
