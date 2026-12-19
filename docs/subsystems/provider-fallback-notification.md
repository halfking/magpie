# Provider Fallback Notification

## Problem

When a provider's quota is exhausted and marked as `held`, Codex clients may continue attempting to use it, even when other providers with available quota exist. This happens because:

1. The gateway's `held` status is per-provider and blocks that provider from routing
2. The fallback mechanism exists at the gateway level but clients aren't notified
3. Clients cache provider configurations and don't automatically discover alternatives

## Current Behavior

**Gateway side** (`internal/gateway/provider_budget.go`):
- Checks `spent + in-flight >= budget`
- Sets `held = true` when exhausted
- Excludes held providers from routing candidates
- Returns 429 if no alternatives available

**Client side** (Codex):
- Keeps using the last configured provider
- Doesn't know the provider is held until requests fail
- Requires manual restart or config change to switch

## Proposed Solution

### 1. Add Provider Status Endpoint

Add a new API endpoint that clients can poll for provider availability:

```go
// internal/gui/providers.go

type ProviderStatus struct {
    ID        string  `json:"id"`
    Available bool    `json:"available"`
    Held      bool    `json:"held"`
    Reason    string  `json:"reason,omitempty"`
    Fallback  string  `json:"fallback,omitempty"` // Suggested alternative
}

func (s *Server) handleProviderStatus(w http.ResponseWriter, r *http.Request) {
    // Return current status of all configured providers
    // Include suggested fallback when primary is held
}
```

### 2. Client-Side Polling

Codex daemon should poll this endpoint when:
- Making requests that return 429
- Periodically (every 5 minutes when active)
- After any provider-related error

### 3. Automatic Provider Switching

When a held provider is detected:
1. Gateway returns 429 with `X-Fallback-Provider` header
2. Client automatically retries with suggested fallback
3. Client updates its configuration to use the fallback

## Implementation Priority

**Phase 1 (Quick Fix)**:
- Add `X-Provider-Status: held` header to 429 responses
- Add `X-Fallback-Provider: <id>` header with suggestion
- Client logs warning and suggests manual switch

**Phase 2 (Automatic)**:
- Implement `/api/providers/status` endpoint
- Client auto-switches on held detection
- Update configuration atomically

**Phase 3 (Proactive)**:
- Real-time WebSocket notifications
- Predictive switching before quota exhaustion
- Load balancing across multiple available providers

## Related Code

- Gateway routing: `internal/gateway/fallback.go`
- Budget checking: `internal/gateway/provider_budget.go`
- Held status: `internal/provider/keys.go:102`
- Codex switching: `internal/provider/codex_switch.go`

## Testing

Add test cases for:
- Held provider triggers fallback notification
- Client successfully switches to suggested provider
- Configuration persists across restarts
- Multiple simultaneous provider failures
