package main

import (
	"encoding/json"
	"fmt"
	"io"
	"text/tabwriter"
	"time"

	"github.com/After-Certainty/pade/internal/identity/discovery"
	"github.com/spf13/cobra"
)

func newIdentityCmd(jsonOut *bool) *cobra.Command {
	var audience, provider string
	var detect bool
	cmd := &cobra.Command{
		Use: "identity", Short: "Discover or inspect workload identity (Cursor or GCE)",
		Long: `Discover a supported execution-environment identity and, when an audience is supplied, mint a short-lived token and print safe decoded claims.

The default provider is auto. Use --provider cursor or --provider gce to make
selection explicit. --detect never requires an audience and never mints a
credential. Identity inspection is diagnostic only: local claims are
unverified, and the broker remains responsible for verification and
authorization. The coding agent invoking PADE does not select identity.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			_ = args
			if detect && audience != "" {
				return fmt.Errorf("--detect cannot be combined with --audience")
			}
			if detect {
				report := discovery.Detect(cmd.Context())
				_, selected, err := discovery.SelectWith(cmd.Context(), provider, func() discovery.Report { return report })
				if selected.Candidates != nil {
					report = selected
				}
				if writeErr := writeDetection(cmd.OutOrStdout(), *jsonOut, report); writeErr != nil {
					return writeErr
				}
				return err
			}
			if audience == "" {
				return fmt.Errorf("--audience is required unless --detect is used")
			}
			selected, src, _, err := discovery.NewTokenSource(cmd.Context(), provider)
			if err != nil {
				return err
			}
			tok, err := src.Token(cmd.Context(), audience)
			if err != nil {
				return err
			}
			claims, err := discovery.DecodeSafeClaims(selected, tok.Value)
			if err != nil {
				return err
			}
			if claims.ExpiresAt == "" && !tok.ExpiresAt.IsZero() {
				claims.ExpiresAt = tok.ExpiresAt.UTC().Format(time.RFC3339)
			}
			if *jsonOut {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(claims)
			}
			return writeIdentityHuman(cmd.OutOrStdout(), claims)
		},
	}
	cmd.Flags().StringVar(&audience, "audience", "", "OIDC audience to request (required unless --detect is used)")
	cmd.Flags().StringVar(&provider, "provider", "auto", "workload identity provider: auto, cursor, or gce")
	cmd.Flags().BoolVar(&detect, "detect", false, "diagnose identity availability without minting credentials")
	return cmd
}

func writeDetection(w io.Writer, jsonOut bool, report discovery.Report) error {
	if jsonOut {
		return json.NewEncoder(w).Encode(struct {
			Discovery         string                `json:"discovery"`
			Candidates        []discovery.Candidate `json:"candidates"`
			Selected          discovery.Provider    `json:"selected,omitempty"`
			CredentialsMinted bool                  `json:"credentialsMinted"`
		}{"workload identity discovery", report.Candidates, report.Selected, false})
	}
	fmt.Fprintln(w, "Workload identity discovery")
	for _, c := range report.Candidates {
		fmt.Fprintf(w, "%-10s %s", c.Provider+":", c.Status)
		if c.Detail != "" {
			fmt.Fprintf(w, " (%s)", c.Detail)
		}
		fmt.Fprintln(w)
	}
	if report.Selected != "" {
		fmt.Fprintf(w, "\nSelected provider: %s\n", report.Selected)
	} else {
		fmt.Fprintln(w, "\nSelected provider: none")
	}
	fmt.Fprintln(w, "Credentials minted: no")
	return nil
}

func writeIdentityHuman(w io.Writer, claims discovery.SafeClaims) error {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintf(tw, "provider:\t%s\n", claims.Provider)
	if claims.Issuer != "" {
		fmt.Fprintf(tw, "issuer:\t%s\n", claims.Issuer)
	}
	if claims.Subject != "" {
		fmt.Fprintf(tw, "subject:\t%s\n", claims.Subject)
	}
	if claims.CloudAgentID != "" {
		fmt.Fprintf(tw, "cloud_agent:\t%s\n", claims.CloudAgentID)
	}
	if claims.AgentRuntime != "" {
		fmt.Fprintf(tw, "runtime:\t%s\n", claims.AgentRuntime)
	}
	if claims.OwnerUserID != "" {
		fmt.Fprintf(tw, "owner_user_id:\t%s\n", claims.OwnerUserID)
	}
	if claims.TeamID != "" {
		fmt.Fprintf(tw, "team_id:\t%s\n", claims.TeamID)
	}
	if claims.Audience != "" {
		fmt.Fprintf(tw, "audience:\t%s\n", claims.Audience)
	}
	if claims.EnvironmentID != "" {
		fmt.Fprintf(tw, "environment:\t%s\n", claims.EnvironmentID)
	}
	if claims.Source != "" {
		fmt.Fprintf(tw, "source:\t%s\n", claims.Source)
	}
	if claims.RepoCount > 0 {
		fmt.Fprintf(tw, "repo_count:\t%d\n", claims.RepoCount)
	}
	if len(claims.RepoURLs) > 0 {
		fmt.Fprintln(tw, "repos:")
		for _, r := range claims.RepoURLs {
			fmt.Fprintf(tw, "  - %s\n", r)
		}
	} else if claims.RepoURL != "" {
		fmt.Fprintf(tw, "repo_url (primary only):\t%s\n", claims.RepoURL)
		fmt.Fprintln(tw, "note:\trepo_url alone does not prove single-repo confinement")
	}
	if claims.ExpiresAt != "" {
		fmt.Fprintf(tw, "expires:\t%s\n", claims.ExpiresAt)
	}
	fmt.Fprintln(tw, "note:\traw JWT not printed")
	fmt.Fprintln(tw, "note:\tdecoded claims are unverified")
	fmt.Fprintln(tw, "note:\tidentity represents the workload, not the coding agent")
	return tw.Flush()
}
