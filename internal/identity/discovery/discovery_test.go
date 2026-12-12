package discovery_test

import (
	"context"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/After-Certainty/pade/internal/identity/discovery"
	"github.com/After-Certainty/pade/internal/identity/gce"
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
		return report(candidate(discovery.ProviderCursor, discovery.StatusNotDetected), candidate(discovery.ProviderGCE, discovery.StatusNotDetected))
	})
	if err == nil || !strings.Contains(err.Error(), "no supported") {
		t.Fatalf("err=%v", err)
	}
}

func TestGCENameNotFoundAllowsCursorAutoSelection(t *testing.T) {
	gceDetection := gce.DetectWith(context.Background(), "http://metadata.test", func(*http.Request) (*http.Response, error) {
		return nil, &net.DNSError{Err: "no such host", Name: "metadata.test", IsNotFound: true}
	})
	if gceDetection.Status != "not detected" {
		t.Fatalf("detection=%+v", gceDetection)
	}
	got, _, err := discovery.SelectWith(context.Background(), "auto", func() discovery.Report {
		return report(candidate(discovery.ProviderCursor, discovery.StatusAvailable), candidate(discovery.ProviderGCE, discovery.Status(gceDetection.Status)))
	})
	if err != nil || got != discovery.ProviderCursor {
		t.Fatalf("provider=%q err=%v", got, err)
	}
}

func TestSelectAutoFailsClosedOnUnresolvedOtherCandidate(t *testing.T) {
	for _, tc := range []struct {
		name      string
		available discovery.Provider
		other     discovery.Provider
	}{
		{"cursor available", discovery.ProviderCursor, discovery.ProviderGCE},
		{"gce available", discovery.ProviderGCE, discovery.ProviderCursor},
	} {
		for _, status := range []discovery.Status{discovery.StatusInaccessible, discovery.StatusIndeterminate, discovery.StatusInvalid} {
			t.Run(tc.name+"/"+string(status), func(t *testing.T) {
				_, _, err := discovery.SelectWith(context.Background(), "auto", func() discovery.Report {
					return report(candidate(tc.available, discovery.StatusAvailable), candidate(tc.other, status))
				})
				if err == nil || !strings.Contains(err.Error(), "indeterminate") {
					t.Fatalf("err=%v", err)
				}
			})
		}
	}
}

func TestExplicitSourcesDoNotProbeAvailability(t *testing.T) {
	for _, provider := range []string{"cursor", "gce"} {
		t.Run(provider, func(t *testing.T) {
			got, src, _, err := discovery.NewTokenSource(context.Background(), provider)
			if err != nil || src == nil || string(got) != provider {
				t.Fatalf("provider=%q source=%v err=%v", got, src, err)
			}
		})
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

func TestExplicitProviderMissingDoesNotFallThroughToAvailableCandidate(t *testing.T) {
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
