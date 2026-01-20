# FRP Configuration Reference

This document describes the FRP configuration format used by frpctl, based on FRP v0.66.0+.

## Architecture Overview

frpctl uses HAProxy as a reverse proxy in front of frps to handle HTTPS traffic on port 443. The architecture is:

```
Internet (443) -> HAProxy (443) -> frps (dataPort: 8443) -> frpc -> Local Traefik (443)
```

- **HAProxy**: Listens on port 443, forwards TCP traffic to frps `dataPort` (default 8443)
- **frps**: Listens on `bindPort` (default 7000) for control connections from frpc, and on `dataPort` (default 8443) for data connections from HAProxy
- **frpc**: Connects to frps `bindPort` (7000) for control, and exposes `remotePort` (8443) for data connections
- **Traefik**: Handles TLS termination locally

This design allows frps to avoid binding to privileged ports while maintaining full TLS passthrough to the local Traefik instance. HAProxy forwards to the data port, while frpc connects to the bind port for control.

## Configuration File Format

FRP supports TOML, YAML, and JSON formats. frpctl uses TOML format for generated configurations. INI format is deprecated and will be removed in future FRP releases.

## Authentication

FRP supports two authentication methods: `token` (default) and `oidc`. frpctl uses token authentication.

### Token Authentication

Token authentication requires configuring the same token in both frps (server) and frpc (client) configuration files.

#### Server Configuration (frps.toml)

```toml
bindPort = 7000

[auth]
token = "your-secret-token"

[webServer]
addr = "0.0.0.0"
port = 7500
user = "admin"
password = "dashboard-password"
```

**Note**: HAProxy listens on port 443 and forwards TCP traffic to frps `dataPort` (default 8443). frpc connects to frps `bindPort` (7000) for control connections.

#### Client Configuration (frpc.toml)

```toml
serverAddr = "frps.example.com"
serverPort = 7000

[auth]
token = "your-secret-token"

[[proxies]]
name = "https-proxy"
type = "https"
customDomains = ["*.example.com"]
localPort = 443
localAddr = "127.0.0.1"
```

**Important**: The token must match exactly in both server and client configurations.

### Token Source Options

Starting from v0.64.0, FRP supports loading tokens from files instead of hardcoding them:

```toml
[auth.tokenSource]
type = "file"
file.path = "/etc/frp/server_token"
```

Starting from v0.66.0, FRP supports loading tokens via external commands:

```toml
[auth.tokenSource]
type = "exec"
exec.command = "/usr/bin/get-token"
exec.args = ["--format", "raw"]
```

**Note**: `tokenSource` is mutually exclusive with `auth.token`. Use only one method.

## Configuration Parameters

### Server (frps.toml)

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `bindPort` | integer | Yes | Port for accepting control connections from frpc (default: 7000) |
| `dataPort` | integer | No | Port for accepting data connections from HAProxy (default: 8443) |
| `auth.token` | string | Yes | Authentication token (must match client) |
| `webServer.addr` | string | No | Dashboard bind address (default: "0.0.0.0") |
| `webServer.port` | integer | No | Dashboard port |
| `webServer.user` | string | No | Dashboard username |
| `webServer.password` | string | No | Dashboard password |

### HAProxy Configuration

HAProxy is automatically deployed and configured by frpctl. It listens on port 443 and forwards TCP traffic to frps `dataPort` (default 8443).

**HAProxy Configuration (haproxy.cfg)**:

```
frontend https_frontend
    bind *:443
    mode tcp
    default_backend frps_backend

backend frps_backend
    mode tcp
    server frps 127.0.0.1:8443 check
```

HAProxy runs as a systemd service and is automatically managed during deployment. The backend server port matches the frps `dataPort` configuration.

### Client (frpc.toml)

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `serverAddr` | string | Yes | FRP server address (IP or domain) |
| `serverPort` | integer | Yes | FRP server port |
| `auth.token` | string | Yes | Authentication token (must match server) |
| `proxies` | array | Yes | Proxy configuration array |

### Proxy Configuration

Each proxy in the `proxies` array supports:

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `name` | string | Yes | Unique proxy name |
| `type` | string | Yes | Proxy type: "tcp", "udp", "http", "https", "stcp", "sudp", "xtcp" |
| `localPort` | integer | Yes* | Local service port (*required for most types) |
| `localAddr` | string | No | Local service address (default: "127.0.0.1") |
| `customDomains` | array | Yes* | Domain names for HTTP/HTTPS proxies (*required for http/https) |
| `remotePort` | integer | Yes* | Remote port (*required for tcp/udp) |

## Configuration Validation

Validate configuration files before deployment:

```bash
frps verify -c frps.toml
frpc verify -c frpc.toml
```

## Migration from Legacy Format

If you're upgrading from older FRP versions, update your configuration:

**Old format (deprecated):**
```toml
token = "your-secret-token"
```

**New format (v0.52.0+):**
```toml
[auth]
token = "your-secret-token"
```

## References

- [FRP Official Documentation](https://gofrp.org/en/docs/)
- [FRP Configuration Reference](https://gofrp.org/en/docs/reference/config/)
- [FRP Authentication Guide](https://gofrp.org/en/docs/features/common/authentication/)
