package review

import (
	"fmt"
	"github.com/nilstate/scafld/v2/internal/core/reviewgate"
	"github.com/nilstate/scafld/v2/internal/core/session"
	"strings"

	"github.com/nilstate/scafld/v2/internal/core/review"
)

func reviewMode(input Input, hasBlockers bool) review.Mode {
	if input.ForceMode {
		if input.Mode == review.ModeVerify {
			return review.ModeVerify
		}
		return review.ModeDiscover
	}
	switch strings.TrimSpace(input.RerunPolicy) {
	case "", "verify_open_blockers":
		if hasBlockers {
			return review.ModeVerify
		}
	case "discover":
		return review.ModeDiscover
	case "verify":
		return review.ModeVerify
	}
	if input.Mode == review.ModeVerify {
		return review.ModeVerify
	}
	return review.ModeDiscover
}

// Resolve the request from one preflight snapshot. Missing evidence of a
// failed review must not turn a repair into a fresh discovery pass.
func reviewTargets(ledger session.Session, input Input) (review.Mode, []review.Finding, error) {
	var findings []review.Finding
	for i := len(ledger.Entries) - 1; i >= 0; i-- {
		entry := ledger.Entries[i]
		if entry.Type != "review" {
			continue
		}
		dossier, ok := reviewgate.ReviewDossier(entry)
		if entry.Status == review.VerdictFail && (!ok || dossier.Verdict != review.VerdictFail || review.OpenBlockerCount(dossier.Findings) == 0) {
			return "", nil, fmt.Errorf("previous failed review has no readable blocker evidence")
		}
		for _, f := range dossier.Findings {
			if review.BlocksCompletion(f) {
				findings = append(findings, f)
			}
		}
		break
	}
	mode := reviewMode(input, len(findings) > 0)
	if mode != review.ModeVerify {
		findings = nil
	}
	return mode, findings, nil
}

func reviewBudget(input Input, findings int, attacks int) review.Budget {
	return review.Budget{
		MaxFindings:        input.MaxFindings,
		MinAttackAngles:    input.MinAttackAngles,
		ActualFindings:     findings,
		ActualAttackAngles: attacks,
		Depth:              strings.TrimSpace(input.ReviewDepth),
	}
}

func applyRequestedBudget(dossier review.Dossier, requested review.Budget) review.Dossier {
	if requested.MaxFindings > 0 {
		dossier.Budget.MaxFindings = requested.MaxFindings
	}
	if requested.MinAttackAngles > 0 {
		dossier.Budget.MinAttackAngles = requested.MinAttackAngles
	}
	if strings.TrimSpace(dossier.Budget.Depth) == "" {
		dossier.Budget.Depth = requested.Depth
	}
	dossier.Budget.ActualFindings = len(dossier.Findings)
	dossier.Budget.ActualAttackAngles = len(dossier.AttackLog)
	return dossier
}

func validateRequestedBudget(dossier review.Dossier) error {
	if dossier.Budget.MinAttackAngles > 0 && len(dossier.AttackLog) < dossier.Budget.MinAttackAngles {
		return fmt.Errorf("%w: attack_log has %d entries, requested at least %d", review.ErrInvalidDossier, len(dossier.AttackLog), dossier.Budget.MinAttackAngles)
	}
	if dossier.Budget.MaxFindings > 0 && len(dossier.Findings) > dossier.Budget.MaxFindings {
		return fmt.Errorf("%w: findings has %d entries, requested at most %d", review.ErrInvalidDossier, len(dossier.Findings), dossier.Budget.MaxFindings)
	}
	return nil
}
