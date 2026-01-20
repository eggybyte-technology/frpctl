# Design Decisions

## Configuration Separation

**Decision**: Separate public configuration from secrets into two files.

**Rationale**:
- Enables safe version control of configuration
- Reduces risk of credential exposure
- Simplifies secret rotation without affecting configuration structure
- Aligns with security best practices for infrastructure-as-code

## Interactive Initialization

**Decision**: Provide interactive wizard for initial configuration setup.

**Rationale**:
- Reduces configuration errors through guided input
- Automatically generates secure tokens and passwords
- Detects and suggests SSH keys from standard locations
- Provides immediate feedback on configuration validity

## Template-Based Rendering

**Decision**: Use text templates for configuration generation.

**Rationale**:
- Separation of concerns: configuration logic vs. output format
- Easy customization without code changes
- Consistent formatting across generated files
- Template validation at build time

## SSH-Based Deployment

**Decision**: Use SSH for all remote operations.

**Rationale**:
- Universal availability on Linux systems
- No additional agent installation required
- Leverages existing authentication infrastructure
- Supports both interactive and automated workflows

## Cloudflare DNS Integration

**Decision**: Integrate DNS synchronization into deployment workflow.

**Rationale**:
- Eliminates manual DNS configuration steps
- Ensures DNS records match actual deployment
- Supports wildcard domain patterns
- Handles zone ID resolution automatically

## Verification as First-Class Operation

**Decision**: Provide dedicated verification command separate from deployment.

**Rationale**:
- Enables post-deployment validation
- Supports troubleshooting workflows
- Can be run independently for health checks
- Provides comprehensive status reporting

## Single Binary Distribution

**Decision**: Package as single executable with embedded templates.

**Rationale**:
- Simplifies installation and distribution
- No external template file dependencies
- Consistent behavior across environments
- Reduced attack surface
