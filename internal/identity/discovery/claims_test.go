package discovery_test

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/After-Certainty/pade/internal/identity/discovery"
)

func TestDecodeSafeClaimsAllowlistAndUnverifiedMarker(t *testing.T) {
	payload, err := json.Marshal(map[string]any{
		"iss": "https://accounts.google.com", "sub": "123", "aud": []string{"broker", "other"},
		"exp": 4102444800, "secret": "must-not-appear", "nested": map[string]any{"x": "y"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tok := "header." + base64.RawURLEncoding.EncodeToString(payload) + ".signature"
	claims, err := discovery.DecodeSafeClaims(discovery.ProviderGCE, tok)
	if err != nil {
		t.Fatal(err)
	}
	if !claims.Unverified || claims.Provider != "gce" || claims.Subject != "123" || claims.Audience != "broker" {
		t.Fatalf("claims=%+v", claims)
	}
	encoded, _ := json.Marshal(claims)
	if strings.Contains(string(encoded), "must-not-appear") || strings.Contains(string(encoded), "nested") {
		t.Fatalf("claims leaked non-allowlisted data: %s", encoded)
	}
}

func TestDecodeSafeClaimsRejectsMalformedJWT(t *testing.T) {
	for _, token := range []string{"not-a-jwt", "a.!!!.c", "a." + base64.RawURLEncoding.EncodeToString([]byte("not json")) + ".c"} {
		if _, err := discovery.DecodeSafeClaims(discovery.ProviderGCE, token); err == nil {
			t.Fatalf("token %q was accepted", token)
		}
	}
}
