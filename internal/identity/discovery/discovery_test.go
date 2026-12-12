package discovery_test

import (
	"context"
	"strings"
	"testing"

	"github.com/After-Certainty/pade/internal/identity/discovery"
)

func candidate(provider discovery.Provider, status discovery.Status) discovery.Candidate {
	return discovery.Candidate{Provider: provider, Status: status, Detail: string(status)}
}

func report(candidates ...discovery.Candidate) discovery.Report {
	return discovery.Report{Candidates: candidates}
}

func TestSelectAutoCursorOnly(t *testing.T) {
	got, _, err := discovery.SelectWith(context.Background(), "auto", func() discovery.Report {
		return report(candidate(discovery.ProviderCursor, discovery.StatusAvailable), candidate(discovery.ProviderGCE, discovery.StatusNotDetected))
	})
	if err != nil || got != discovery.ProviderCursor {
		t.Fatalf("provider=%q err=%v", got, err)
	}
}

func TestSelectAutoGCEOnly(t *testing.T) {
	got, _, err := discovery.SelectWith(context.Background(), "auto", func() discovery.Report {
		return report(candidate(discovery.ProviderCursor, discovery.StatusNotDetected), candidate(discovery.ProviderGCE, discovery.StatusAvailable))
	})
	if err != nil || got != discovery.ProviderGCE {
		t.Fatalf("provider=%q err=%v", got, err)
	}
}

func TestSelectAutoAmbiguous(t *testing.T) {
	_, _, err := discovery.SelectWith(context.Background(), "auto", func() discovery.Report {
		return report(candidate(discovery.ProviderCursor, discovery.StatusAvailable), candidate(discovery.ProviderGCE, discovery.StatusAvailable))
	})
	if err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("err=%v", err)
	}
}

func TestSelectAutoUnavailable(t *testing.T) {
	_, _, err := discovery.SelectWith(context.Background(), "auto", func() discovery.Report {
		return report(candidate(discovery.ProviderCursor, discovery.StatusInaccessible), candidate(discovery.ProviderGCE, discovery.StatusNotDetected))
	})
	if err == nil || !strings.Contains(err.Error(), "no supported") {
		t.Fatalf("err=%v", err)
	}
}

func TestExplicitProviderDoesNotFallback(t *testing.T) {
	_, _, err := discovery.SelectWith(context.Background(), "gce", func() discovery.Report {
		return report(candidate(discovery.ProviderCursor, discovery.StatusAvailable), candidate(discovery.ProviderGCE, discovery.StatusNotDetected))
	})
	if err == nil || !strings.Contains(err.Error(), "gce") {
		t.Fatalf("err=%v", err)
	}
}

func TestUnknownProvider(t *testing.T) {
	_, _, err := discovery.SelectWith(context.Background(), "aws", func() discovery.Report { return discovery.Report{} })
	if err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("err=%v", err)
	}
}
