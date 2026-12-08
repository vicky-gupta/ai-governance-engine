package explain

import (
	"fmt"
	"strings"
)

// Basis is a reason a decision was made: a law it relates to, or the
// organisation's own rule. Kind tells which, so a page never presents an
// internal rule as a legal requirement.
//
// The articles are the ones the compliance report uses
// (internal/report), plus AI Act Art. 5 for prohibited systems. They say
// where a control helps; they are not a claim of compliance.
type Basis struct {
	Kind    string `json:"kind"` // "law" or "policy"
	Law     string `json:"law"`
	Article string `json:"article,omitempty"`
	Title   string `json:"title"`
	Why     string `json:"why"` // why it applies to this request
}

// basisFor derives the basis from what happened, most decisive first.
func basisFor(e Explanation) []Basis {
	var out []Basis
	add := func(b Basis) { out = append(out, b) }
	ran := func(check, action string) bool {
		for _, s := range e.Steps {
			if s.Check == check && (action == "" || s.Action == action) {
				return true
			}
		}
		return false
	}

	switch {
	case e.DecidedBy == "risk_tier":
		add(Basis{Kind: "law", Law: "EU AI Act", Article: "Art. 5", Title: "Prohibited AI practices",
			Why: "This AI system is classified as unacceptable risk, so the gateway refuses every request from it."})

	case e.Decision == "hold":
		add(Basis{Kind: "law", Law: "EU AI Act", Article: "Art. 14", Title: "Human oversight",
			Why: "A named person has to review this before it takes effect."})
		if e.DecidedBy == "policy" {
			add(Basis{Kind: "law", Law: "GDPR", Article: "Art. 22", Title: "Automated decisions about people",
				Why: "A decision with significant effects on a person, like credit, must not be left to an AI system alone."})
		}

	case e.DecidedBy == "model_policy" && e.Decision == "block" && mentionsRegion(e.Reason):
		add(Basis{Kind: "law", Law: "GDPR", Article: "Art. 44-49", Title: "Transfers outside the EU",
			Why: "High-risk AI systems may only use EU-hosted models here, so their data is never transferred outside the EU."})

	case e.DecidedBy == "model_policy" && e.Decision == "block":
		add(Basis{Kind: "policy", Law: "Organisation policy", Title: "Approved models only",
			Why: "Only models in the organisation's approved catalog may be used."})

	case e.DecidedBy == "rate_limit":
		add(Basis{Kind: "policy", Law: "Organisation policy", Title: "Rate limit",
			Why: "Each AI system has a limit on requests per minute."})

	case e.Decision == "block":
		// A rule written by the organisation (policies/*.rego): a blocked
		// term, an unapproved tool, an answer that may not go out.
		add(Basis{Kind: "policy", Law: "Organisation policy", Title: "Policy as code",
			Why: capitalise(e.Reason) + "."})
	}

	if ran("pii_redaction", "modify") {
		add(Basis{Kind: "law", Law: "GDPR", Article: "Art. 5(1)(c)", Title: "Data minimisation",
			Why: "Personal data was replaced with tokens before the prompt went anywhere, so the model only received what it needed."})
	}
	if e.Forwarded && e.Region != "" && !strings.EqualFold(e.Region, "eu") {
		add(Basis{Kind: "law", Law: "GDPR", Article: "Art. 44-49", Title: "Transfers outside the EU",
			Why: fmt.Sprintf("The request went to a provider hosted in %q, outside the EU. This is allowed for %s-risk systems, and only the redacted text was sent.",
				e.Region, e.RiskTier)})
	}
	if e.Audited {
		add(Basis{Kind: "law", Law: "EU AI Act", Article: "Art. 12", Title: "Record-keeping",
			Why: "The decision was written to a hash-chained audit log, so it can't be changed afterwards without detection."})
	}
	return out
}

func mentionsRegion(reason string) bool {
	r := strings.ToLower(reason)
	return strings.Contains(r, "hosted") || strings.Contains(r, "region")
}

func capitalise(s string) string {
	if s == "" {
		return "Blocked by a rule in the organisation's policy"
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
