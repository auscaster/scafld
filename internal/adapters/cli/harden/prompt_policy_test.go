package harden

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nilstate/scafld/v2/internal/adapters/markdown"
	appharden "github.com/nilstate/scafld/v2/internal/app/harden"
	"github.com/nilstate/scafld/v2/internal/core/spec"
)

func TestPromptFramesHardenBudgetAsRealFindingsNotFiller(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".scafld"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".scafld", "config.yaml"), []byte(`
harden:
  max_issues_per_round: 3
`), 0o644); err != nil {
		t.Fatal(err)
	}
	prompt := Prompt(context.Background(), root)
	for _, want := range []string{
		"draft as a hypothesis",
		"not evidence that the proposed",
		"reject` / no-op",
		"reuse or move ownership",
		"materially better shape",
		"report shrink or\nreframe",
		"code-shape and system-design gate",
		"not coverage bookkeeping",
		"consumer-by-consumer compliance matrix",
		"bespoke test for every surface",
		"Per-surface implementation correctness belongs to build evidence and review",
		"Block only on a concrete failure",
		"budget for real findings, not filler",
		"right-to-exist",
		"shared core/app contract",
		"API, MCP, CLI",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
}

func TestEmbeddedContractForRepairedDraft(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	root := t.TempDir()
	store := markdown.Store{Root: root}
	contract, err := Contract(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	m := spec.Model{TaskID: "repair", Title: "Guard writes", Status: spec.StatusDraft, Summary: "Use the current guard."}
	m.HardenRounds = []spec.HardenRound{{
		ID: "round-1", Status: string(spec.HardenNeedsRevision), SpecDigest: spec.HardenContractDigest(m),
		Shape: spec.HardenShape{Decision: "keep", RequiredSpecEdits: []string{"Specify the guard."}},
	}}
	m.Summary = "Use the existing validation guard before writing."
	if _, err = store.CreateDraft(ctx, m); err != nil {
		t.Fatal(err)
	}
	out, err := appharden.Run(ctx, store, nil, appharden.Input{TaskID: m.TaskID, Root: root, Contract: contract})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Repair verification", "Specify the guard.", "During discovery only", "For a repair, explain how"} {
		if !strings.Contains(out.Context, want) {
			t.Errorf("missing %q from rendered repair context", want)
		}
	}
	for _, forbidden := range []string{"Before choosing `keep", "A keep decision must state why"} {
		if strings.Contains(out.Context, forbidden) {
			t.Errorf("unconditional discovery instruction %q", forbidden)
		}
	}
}
