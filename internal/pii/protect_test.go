package pii

import (
	"context"
	"testing"
)

type fixedDetector []Match

func (f fixedDetector) Detect(context.Context, string) ([]Match, error) { return f, nil }

// Blocked terms (or whole words of them) are never redacted, so the
// policy can still see and block them. Everything else still is.
func TestProtect(t *testing.T) {
	found := fixedDetector{
		{Kind: Person, Value: "Project Falcon", Start: 25, End: 39},
		{Kind: Person, Value: "Falcon", Start: 50, End: 56},
		{Kind: Person, Value: "Falconry Club", Start: 60, End: 73},
		{Kind: Person, Value: "Anna Schmidt", Start: 0, End: 12},
	}
	d := Protect(found, func() []string { return []string{"project falcon", "salary"} })
	got, err := d.Detect(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	var values []string
	for _, m := range got {
		values = append(values, m.Value)
	}
	want := []string{"Falconry Club", "Anna Schmidt"}
	if len(values) != len(want) || values[0] != want[0] || values[1] != want[1] {
		t.Errorf("kept %q, want %q", values, want)
	}
}

func TestProtectWithoutTerms(t *testing.T) {
	found := fixedDetector{{Kind: Person, Value: "Project Falcon"}}
	got, _ := Protect(found, func() []string { return nil }).Detect(context.Background(), "")
	if len(got) != 1 {
		t.Errorf("without terms, nothing should be dropped: %v", got)
	}
}
