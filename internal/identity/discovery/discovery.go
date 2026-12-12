// Package discovery selects workload identity from the execution environment.
// It deliberately knows about runtimes, not coding agents.
package discovery

import (
	"context"
	"fmt"
	"strings"

	"github.com/After-Certainty/pade/internal/identity"
	cursorid "github.com/After-Certainty/pade/internal/identity/cursor"
	gceid "github.com/After-Certainty/pade/internal/identity/gce"
)

type Provider string

const (
	ProviderAuto   Provider = "auto"
	ProviderCursor Provider = "cursor"
	ProviderGCE    Provider = "gce"
)

type Status string

const (
	StatusAvailable     Status = "available"
	StatusNotDetected   Status = "not detected"
	StatusInaccessible  Status = "inaccessible"
	StatusIndeterminate Status = "indeterminate"
	StatusInvalid       Status = "invalid"
)

type Candidate struct {
	Provider Provider `json:"provider"`
	Status   Status   `json:"status"`
	Detail   string   `json:"detail,omitempty"`
}

type Report struct {
	Candidates []Candidate `json:"candidates"`
	Selected   Provider    `json:"selected,omitempty"`
}

// Detect performs non-secret availability checks. It never mints a token.
func Detect(ctx context.Context) Report {
	return DetectWith(ctx, func() Candidate { return cursorCandidate() }, func(ctx context.Context) Candidate { return gceCandidate(ctx) })
}

// DetectWith is the deterministic seam for tests and alternate embedders.
func DetectWith(ctx context.Context, cursorProbe func() Candidate, gceProbe func(context.Context) Candidate) Report {
	return Report{Candidates: []Candidate{cursorProbe(), gceProbe(ctx)}}
}

// Select chooses a provider. An omitted broker identity is intentionally not
// passed here: broker bindings preserve their historical Cursor default.
func Select(ctx context.Context, requested string) (Provider, Report, error) {
	choice := Provider(strings.ToLower(strings.TrimSpace(requested)))
	if choice != "" && choice != ProviderAuto && choice != ProviderCursor && choice != ProviderGCE {
		return "", Report{}, fmt.Errorf("unsupported workload identity provider %q (want auto, cursor, or gce)", requested)
	}
	switch choice {
	case ProviderCursor:
		return choice, Report{Candidates: []Candidate{{Provider: choice, Status: StatusAvailable}}, Selected: choice}, nil
	case ProviderGCE:
		return choice, Report{Candidates: []Candidate{{Provider: choice, Status: StatusAvailable}}, Selected: choice}, nil
	default:
		return selectFromReport(requested, Detect(ctx))
	}
}

// SelectWith is the deterministic selection seam for tests.
func SelectWith(_ context.Context, requested string, detect func() Report) (Provider, Report, error) {
	return selectFromReport(requested, detect())
}

func selectFromReport(requested string, report Report) (Provider, Report, error) {
	choice := Provider(strings.ToLower(strings.TrimSpace(requested)))
	if choice == "" {
		choice = ProviderAuto
	}
	if choice != ProviderAuto && choice != ProviderCursor && choice != ProviderGCE {
		return "", Report{}, fmt.Errorf("unsupported workload identity provider %q (want auto, cursor, or gce)", requested)
	}
	if choice != ProviderAuto {
		for _, c := range report.Candidates {
			if c.Provider != choice {
				continue
			}
			if c.Status != StatusAvailable {
				return "", report, fmt.Errorf("workload identity provider %q is %s: %s", choice, c.Status, c.Detail)
			}
			report.Selected = choice
			return choice, report, nil
		}
		return "", report, fmt.Errorf("workload identity provider %q was not detected", choice)
	}
	var available []Provider
	var unresolved []Provider
	for _, c := range report.Candidates {
		if c.Status == StatusAvailable {
			available = append(available, c.Provider)
		} else if c.Status != StatusNotDetected {
			unresolved = append(unresolved, c.Provider)
		}
	}
	if len(unresolved) > 0 {
		return "", report, fmt.Errorf("workload identity discovery is indeterminate: %s; select --provider explicitly or resolve the environment", strings.Join(providerNames(unresolved), ", "))
	}
	if len(available) == 1 {
		report.Selected = available[0]
		return available[0], report, nil
	}
	if len(available) > 1 {
		return "", report, fmt.Errorf("workload identity is ambiguous: %s are available; select --provider explicitly", strings.Join(providerNames(available), ", "))
	}
	return "", report, fmt.Errorf("no supported workload identity is available: %s", reportSummary(report))
}

// NewTokenSource selects and constructs a token source. Discovery itself does
// not mint credentials; callers decide when token acquisition is appropriate.
func NewTokenSource(ctx context.Context, requested string) (Provider, identity.TokenSource, Report, error) {
	choice := Provider(strings.ToLower(strings.TrimSpace(requested)))
	if choice == "" {
		choice = ProviderAuto
	}
	if choice != ProviderAuto && choice != ProviderCursor && choice != ProviderGCE {
		return "", nil, Report{}, fmt.Errorf("unsupported workload identity provider %q (want auto, cursor, or gce)", requested)
	}
	provider, report := choice, Report{Candidates: []Candidate{{Provider: choice, Status: StatusAvailable}}, Selected: choice}
	if choice == ProviderAuto {
		var err error
		provider, report, err = Select(ctx, string(choice))
		if err != nil {
			return "", nil, report, err
		}
	}
	switch provider {
	case ProviderCursor:
		return provider, cursorid.New(), report, nil
	case ProviderGCE:
		return provider, gceid.New(), report, nil
	default:
		return "", nil, report, fmt.Errorf("unsupported selected workload identity provider %q", provider)
	}
}

func cursorCandidate() Candidate {
	d := cursorid.DetectSocket()
	return Candidate{Provider: ProviderCursor, Status: Status(d.Status), Detail: d.Detail}
}

func gceCandidate(ctx context.Context) Candidate {
	d := gceid.Detect(ctx)
	return Candidate{Provider: ProviderGCE, Status: Status(d.Status), Detail: d.Detail}
}

func providerNames(providers []Provider) []string {
	out := make([]string, len(providers))
	for i, p := range providers {
		out[i] = string(p)
	}
	return out
}

func reportSummary(report Report) string {
	parts := make([]string, 0, len(report.Candidates))
	for _, c := range report.Candidates {
		parts = append(parts, string(c.Provider)+": "+string(c.Status))
	}
	return strings.Join(parts, ", ")
}
