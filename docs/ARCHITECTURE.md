# Architecture

## Overview

frpctl is a declarative configuration management tool for FRP-based intranet penetration services. It follows a unidirectional data flow: configuration → rendering → deployment → verification.

## Core Components

### Configuration Management

The system separates public configuration (`config.yaml`) from sensitive data (`secret.yaml`):

- **Public Configuration**: SSH endpoints, ports, domain mappings, service settings
- **Secret Configuration**: Authentication tokens, passwords, API credentials

This separation enables safe version control of configuration while keeping secrets isolated.

### Template Rendering

The rendering engine uses Go's `text/template` package to generate:
- FRP server/client TOML configurations
- systemd unit files
- Service-specific naming conventions

Templates are embedded at build time, ensuring consistent deployment across environments.

### Deployment Orchestration

Deployment follows a deterministic sequence:
1. SSH connection establishment
2. Binary availability verification (with optional upload)
3. Configuration file upload
4. systemd service installation
5. Service activation and startup
6. DNS synchronization (client deployments only)

The orchestrator handles error recovery and provides detailed progress feedback.

### Verification System

Multi-stage verification ensures deployment correctness:
- **DNS Resolution**: Validates domain-to-IP mapping
- **Port Connectivity**: Confirms service accessibility
- **TLS Handshake**: Verifies HTTPS endpoint functionality
- **Dashboard Integration**: Checks client registration and health status

## Data Flow

```
User Input (init)
    ↓
config.yaml + secret.yaml
    ↓
Template Rendering (render)
    ↓
frps.toml, frpc.toml, *.service
    ↓
SSH Deployment (deploy)
    ↓
Remote System Configuration
    ↓
Health Verification (verify)
```

## Security Model

- **Secret Isolation**: Sensitive credentials stored separately with restricted file permissions (0600)
- **SSH Key Authentication**: All remote operations use SSH key-based authentication
- **Token Generation**: Cryptographically secure random token generation for FRP authentication
- **Cloudflare API**: Scoped API tokens with domain-level permissions

## Extension Points

The architecture supports extension through:
- **Template System**: Custom templates for different FRP configurations
- **Verification Plugins**: Additional health check implementations
- **DNS Providers**: Pluggable DNS synchronization backends (currently Cloudflare)
