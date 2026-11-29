package pii

import (
	"context"
	"regexp"
	"strings"
)

// Protect wraps a Detector so it never reports text that is, or is part
// of, one of the protected terms.
//
// Why: the PII check runs before the policy, so the policy only sees
// redacted text. A language model can take a blocked term for a name
// ("Project Falcon" looks like one) and replace it with [PERSON_1]; the
// policy would then never see the term and couldn't block it. Terms the
// policy is looking for are not personal data, so they stay.
//
// terms is called on every Detect, so a policy reload takes effect at once.
func Protect(d Detector, terms func() []string) Detector {
	return protected{d: d, terms: terms}
}

type protected struct {
	d     Detector
	terms func() []string
}

func (p protected) Detect(ctx context.Context, text string) ([]Match, error) {
	matches, err := p.d.Detect(ctx, text)
	if err != nil {
		return nil, err
	}
	terms := p.terms()
	if len(terms) == 0 {
		return matches, nil
	}
	norm := make([]string, len(terms))
	for i, t := range terms {
		norm[i] = " " + normalizeWords(t) + " "
	}
	kept := matches[:0]
	for _, m := range matches {
		if !partOfAny(" "+normalizeWords(m.Value)+" ", norm) {
			kept = append(kept, m)
		}
	}
	return kept, nil
}

// partOfAny: is the match one of the terms, or whole words of one? The
// spaces around both make "falcon" match "project falcon" but not
// "falconry".
func partOfAny(match string, terms []string) bool {
	if strings.TrimSpace(match) == "" {
		return false
	}
	for _, t := range terms {
		if strings.Contains(t, match) {
			return true
		}
	}
	return false
}

var nonWord = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// normalizeWords matches the policy's normalize(): lower case, anything
// that isn't a letter or digit becomes one space.
func normalizeWords(s string) string {
	return strings.TrimSpace(nonWord.ReplaceAllString(strings.ToLower(s), " "))
}
