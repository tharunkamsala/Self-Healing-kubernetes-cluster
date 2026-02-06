# Security Policy and Best Practices

## Security Measures Implemented

### 1. Container Security
- **Base Image**: Using `gcr.io/distroless/static:nonroot` for minimal attack surface
- **Non-root User**: All containers run as non-root user (UID 1000/nonroot)
- **No Shell**: Distroless images have no shell, preventing shell injection attacks
- **Static Binaries**: Built with `CGO_ENABLED=0` for static linking
- **Stripped Binaries**: Using `-trimpath -ldflags="-s -w"` to remove debug info

### 2. File Permissions
- Model/Q-table files written with `0600` permissions (owner read/write only)
- Sensitive data not exposed to group/others

### 3. Input Validation
- Kubernetes resource names validated (alphanumeric with dashes, max 253 chars)
- Replica count bounded (0-100) to prevent resource exhaustion
- Empty names rejected

### 4. Randomness
- Using Go 1.20+ auto-seeded random source
- No deprecated `rand.Seed()` calls

### 5. RBAC (Kubernetes)
- Principle of least privilege in ClusterRole
- Only required permissions for healing actions

## Recommendations for Production

### Environment Variables
Never commit secrets. Use Kubernetes Secrets for:
```yaml
- SLACK_WEBHOOK
- DISCORD_WEBHOOK
- WEBHOOK_URL
```

### Network Policies
Apply network policies to restrict traffic:
```yaml
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: self-healing-policy
spec:
  podSelector:
    matchLabels:
      app: self-healing
  ingress:
    - from:
        - namespaceSelector:
            matchLabels:
              name: monitoring
  egress:
    - to:
        - namespaceSelector: {}
      ports:
        - port: 443
        - port: 6443  # Kubernetes API
```

### Pod Security Standards
Enforce restricted pod security:
```yaml
apiVersion: v1
kind: Namespace
metadata:
  name: self-healing
  labels:
    pod-security.kubernetes.io/enforce: restricted
    pod-security.kubernetes.io/warn: restricted
```

### Secrets Management
Use external secrets operators:
- AWS Secrets Manager
- HashiCorp Vault
- Azure Key Vault

### Audit Logging
Enable Kubernetes audit logging for self-healing actions.

## Vulnerability Scanning

Run regularly:
```bash
# Go vulnerability check
go install golang.org/x/vuln/cmd/govulncheck@latest
govulncheck ./...

# Container scanning
docker scan self-healing-k8s:latest

# Or with Trivy
trivy image self-healing-k8s:latest
```

## Reporting Security Issues

If you discover a security vulnerability, please:
1. Do NOT create a public issue
2. Email: security@example.com
3. Include: description, reproduction steps, impact assessment
