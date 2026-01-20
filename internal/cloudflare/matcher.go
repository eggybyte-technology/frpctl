package cloudflare

import (
	"fmt"
	"strings"

	"go.eggybyte.com/frpctl/internal/config"
)

func MatchDomainToToken(domain string, cloudflareConfigs []config.CloudflareConfig) (*config.CloudflareConfig, error) {
	domainParts := strings.Split(strings.TrimPrefix(domain, "*."), ".")
	if len(domainParts) < 2 {
		return nil, fmt.Errorf("invalid domain: %s", domain)
	}

	rootDomain := strings.Join(domainParts[len(domainParts)-2:], ".")

	for i := range cloudflareConfigs {
		cf := &cloudflareConfigs[i]
		for _, cfgDomain := range cf.Domains {
			cfgDomainParts := strings.Split(strings.TrimPrefix(cfgDomain, "*."), ".")
			if len(cfgDomainParts) < 2 {
				continue
			}
			cfgRootDomain := strings.Join(cfgDomainParts[len(cfgDomainParts)-2:], ".")
			if cfgRootDomain == rootDomain {
				return cf, nil
			}
		}
	}

	return nil, fmt.Errorf("no cloudflare config found for domain: %s", domain)
}

func ResolveZoneIDs(secret *config.SecretConfig) error {
	for i := range secret.Cloudflare {
		cf := &secret.Cloudflare[i]
		if cf.ZoneIDs == nil {
			cf.ZoneIDs = make(map[string]string)
		}

		client := NewClient(cf.APIToken)
		for _, domain := range cf.Domains {
			rootDomain := extractRootDomain(domain)
			if _, exists := cf.ZoneIDs[rootDomain]; exists {
				continue
			}

			zoneID, err := client.GetZoneID(rootDomain)
			if err != nil {
				return fmt.Errorf("get zone id for %s: %w", rootDomain, err)
			}

			cf.ZoneIDs[rootDomain] = zoneID
		}
	}
	return nil
}

func ExtractRootDomain(domain string) string {
	domain = strings.TrimPrefix(domain, "*.")
	parts := strings.Split(domain, ".")
	if len(parts) < 2 {
		return domain
	}
	return strings.Join(parts[len(parts)-2:], ".")
}

func extractRootDomain(domain string) string {
	return ExtractRootDomain(domain)
}
