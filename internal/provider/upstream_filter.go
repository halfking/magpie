package provider

import (
	"slices"
	"strings"
	"sync"
)

// UpstreamFilter holds the configuration for filtering models from specific
// upstream providers to prevent circular references when magpie acts as both
// a client and a server.
//
// When magpie is registered as a provider to an upstream gateway (e.g.,
// llm.itestu.cn), it should not expose models that originate from that same
// gateway to prevent infinite loops.

var (
	upstreamFilterMu     sync.RWMutex
	upstreamFilterDomains []string
)

// SetUpstreamFilterDomains configures the domains/hosts that should be
// filtered from the model list. Models originating from Remote magpie
// providers with these domains will not be exposed when magpie serves
// as a provider itself.
//
// Example domains: "llm.itestu.cn", "llm.kxpms.cn", "192.168.31.211"
func SetUpstreamFilterDomains(domains []string) {
	upstreamFilterMu.Lock()
	defer upstreamFilterMu.Unlock()
	upstreamFilterDomains = slices.Clone(domains)
}

// GetUpstreamFilterDomains returns the currently configured filter domains.
func GetUpstreamFilterDomains() []string {
	upstreamFilterMu.RLock()
	defer upstreamFilterMu.RUnlock()
	return slices.Clone(upstreamFilterDomains)
}

// ShouldFilterProvider checks if a provider should be filtered based on
// its address. Returns true if the provider's address matches any of the
// configured upstream filter domains.
func ShouldFilterProvider(providerChat string) bool {
	if providerChat == "" {
		return false
	}

	upstreamFilterMu.RLock()
	domains := upstreamFilterDomains
	upstreamFilterMu.RUnlock()

	if len(domains) == 0 {
		return false
	}

	// Extract host from the provider's chat URL
	// providerChat is typically "http://host:port" or "https://host:port"
	chat := strings.ToLower(strings.TrimSpace(providerChat))

	for _, domain := range domains {
		if domain == "" {
			continue
		}
		d := strings.ToLower(strings.TrimSpace(domain))
		// Check if the provider's address contains the filtered domain
		// This handles both "llm.itestu.cn" and "192.168.31.211:3425"
		if strings.Contains(chat, d) {
			return true
		}
	}

	return false
}

// IsFromFilteredUpstream checks if a model originates from a filtered
// upstream provider by resolving its model ID to a provider and checking
// if that provider matches any configured filter domains.
func IsFromFilteredUpstream(modelID string) bool {
	if modelID == "" {
		return false
	}

	// Resolve the model ID to get its provider
	p, _, found := Resolve(modelID)
	if !found {
		return false
	}

	// Only filter Remote magpie providers
	if !p.IsRemoteMagpie() {
		return false
	}

	if ShouldFilterProvider(p.Chat) {
		return true
	}

	// Also check Addresses for multi-address Remote magpies
	for _, addr := range p.Addresses {
		if ShouldFilterProvider(addr) {
			return true
		}
	}

	return false
}
