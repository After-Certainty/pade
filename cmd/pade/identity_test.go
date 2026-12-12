package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/After-Certainty/pade/internal/identity/discovery"
)

func TestIdentityDetectHumanOutput(t *testing.T) {
	var out bytes.Buffer
	err := writeDetection(&out, false, discovery.Report{
		Candidates: []discovery.Candidate{{Provider: discovery.ProviderCursor, Status: discovery.StatusNotDetected}, {Provider: discovery.ProviderGCE, Status: discovery.StatusAvailable}},
		Selected:   discovery.ProviderGCE,
	})
	if err != nil || !strings.Contains(out.String(), "Selected provider: gce") || !strings.Contains(out.String(), "Credentials minted: no") {
		t.Fatalf("err=%v output=%q", err, out.String())
	}
}

func TestIdentityDetectJSONOutput(t *testing.T) {
	var out bytes.Buffer
	if err := writeDetection(&out, true, discovery.Report{Selected: discovery.ProviderGCE}); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Selected          string `json:"selected"`
		CredentialsMinted bool   `json:"credentialsMinted"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Selected != "gce" || got.CredentialsMinted {
		t.Fatalf("got=%+v", got)
	}
}

func TestIdentityFlagsValidateAudienceAndDetect(t *testing.T) {
	jsonOut := false
	cmd := newIdentityCmd(&jsonOut)
	cmd.SetContext(context.Background())
	cmd.SetArgs([]string{"--detect", "--audience", "broker"})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "cannot be combined") {
		t.Fatalf("err=%v", err)
	}
	cmd = newIdentityCmd(&jsonOut)
	cmd.SetContext(context.Background())
	cmd.SetArgs(nil)
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "audience is required") {
		t.Fatalf("err=%v", err)
	}
}
