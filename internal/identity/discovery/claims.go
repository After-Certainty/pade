package discovery

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// SafeClaims contains only an allowlist of diagnostic claims. Values are
// decoded locally and are explicitly unverified; the broker remains the trust
// and authorization boundary.
type SafeClaims struct {
	Provider      string   `json:"provider"`
	Unverified    bool     `json:"unverified"`
	Issuer        string   `json:"issuer,omitempty"`
	Subject       string   `json:"subject,omitempty"`
	Audience      string   `json:"audience,omitempty"`
	ExpiresAt     string   `json:"expiresAt,omitempty"`
	CloudAgentID  string   `json:"cloudAgentId,omitempty"`
	AgentRuntime  string   `json:"agentRuntime,omitempty"`
	OwnerUserID   string   `json:"ownerUserId,omitempty"`
	TeamID        string   `json:"teamId,omitempty"`
	RepoURL       string   `json:"repoUrl,omitempty"`
	RepoURLs      []string `json:"repoUrls,omitempty"`
	RepoCount     int      `json:"repoCount,omitempty"`
	EnvironmentID string   `json:"environmentId,omitempty"`
	Source        string   `json:"source,omitempty"`
}

func DecodeSafeClaims(provider Provider, token string) (SafeClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return SafeClaims{}, fmt.Errorf("%s identity: token is not a JWT", provider)
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		payload, err = base64.URLEncoding.DecodeString(parts[1])
	}
	if err != nil {
		return SafeClaims{}, fmt.Errorf("%s identity: invalid JWT payload encoding", provider)
	}
	var raw map[string]any
	if err := json.Unmarshal(payload, &raw); err != nil {
		return SafeClaims{}, fmt.Errorf("%s identity: invalid JWT payload JSON", provider)
	}
	out := SafeClaims{Provider: string(provider), Unverified: true, Issuer: stringClaim(raw, "iss"), Subject: stringClaim(raw, "sub"), Audience: audienceClaim(raw["aud"])}
	if exp, ok := raw["exp"].(float64); ok {
		out.ExpiresAt = time.Unix(int64(exp), 0).UTC().Format(time.RFC3339)
	}
	if provider == ProviderCursor {
		out.CloudAgentID, out.AgentRuntime, out.OwnerUserID, out.TeamID = stringClaim(raw, "cloud_agent_id"), stringClaim(raw, "agent_runtime"), stringClaim(raw, "owner_user_id"), stringClaim(raw, "team_id")
		out.RepoURL, out.EnvironmentID, out.Source = stringClaim(raw, "repo_url"), stringClaim(raw, "environment_id"), stringClaim(raw, "source")
		if n, ok := raw["repo_count"].(float64); ok {
			out.RepoCount = int(n)
		}
		if urls, ok := raw["repo_urls"].([]any); ok {
			for _, u := range urls {
				if s, ok := u.(string); ok && s != "" {
					out.RepoURLs = append(out.RepoURLs, s)
				}
			}
		}
	}
	return out, nil
}

func stringClaim(raw map[string]any, key string) string {
	v, ok := raw[key]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	if n, ok := v.(float64); ok {
		return fmt.Sprintf("%.0f", n)
	}
	return ""
}

func audienceClaim(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	if list, ok := v.([]any); ok {
		for _, item := range list {
			if s, ok := item.(string); ok && s != "" {
				return s
			}
		}
	}
	return ""
}
