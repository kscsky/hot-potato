package runner

import (
	"context"
	"testing"
)

func TestMockRunnerProducesFullHandoffV2Fixture(t *testing.T) {
	m := NewMockRunner(nil)
	res, err := m.Run(context.Background(), Request{
		TurnTitle: "样例棒",
		AgentName: "mock-agent",
		HasNext:   true,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	c := res.Contract
	if c.IsZero() {
		t.Fatal("expected a full handoff v2 contract, got zero value")
	}
	if c.Status != "done" || c.EffectiveStatus != "done" {
		t.Fatalf("unexpected status: %q effective=%q", c.Status, c.EffectiveStatus)
	}
	if c.Confidence != "high" {
		t.Fatalf("unexpected confidence: %q", c.Confidence)
	}
	if len(c.Artifacts) != 3 {
		t.Fatalf("expected 3 artifacts, got %d", len(c.Artifacts))
	}
	for _, artifact := range c.Artifacts {
		if !artifact.Verified || artifact.HashStatus != "hashed" || artifact.SHA256 == "" {
			t.Fatalf("artifact %s not machine-verified: %+v", artifact.Path, artifact)
		}
	}
	if verified, total := c.VerifiedCount(); verified != total || total != 3 {
		t.Fatalf("expected verified 3/3, got %d/%d", verified, total)
	}
	if len(c.Checks) != 3 {
		t.Fatalf("expected 3 checks, got %d", len(c.Checks))
	}
	authorities := map[string]bool{}
	for _, check := range c.Checks {
		authorities[check.Authority] = true
	}
	for _, want := range []string{"self", "daemon", "reviewer"} {
		if !authorities[want] {
			t.Fatalf("expected a check with authority %q, got %+v", want, c.Checks)
		}
	}
	if len(res.OpenQuestions) == 0 {
		t.Fatal("expected open questions in fixture")
	}
	if res.NextBrief == "" {
		t.Fatal("expected next brief when HasNext is true")
	}
}
