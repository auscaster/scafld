package harden

import (
	"strings"
	"testing"
)

func TestProviderInstructionChallengesRightToExistWithoutFiller(t *testing.T) {
	t.Parallel()

	body := hardenProviderInstructionBody(fixtureModel())
	for _, want := range []string{
		"canonical task input under review",
		"not evidence that the proposed shape",
		"reject/no-op",
		"reuse-existing-behavior",
		"materially better shape",
		"report shrink or reframe",
		"code-shape and system-design gate",
		"not coverage bookkeeping",
		"consumer-by-consumer compliance matrix",
		"bespoke test for every surface",
		"Per-surface implementation correctness belongs to build evidence and review",
		"right to exist",
		"what fails without the change",
		"An optional test gap alone",
		"explicitly required",
		"Do not pad the dossier",
		"weak or speculative observations",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("provider instruction missing %q:\n%s", want, body)
		}
	}
}
