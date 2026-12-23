package markdown

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/nilstate/scafld/v2/internal/core/acceptance"
	corereview "github.com/nilstate/scafld/v2/internal/core/review"
	"github.com/nilstate/scafld/v2/internal/core/spec"
)

// Render converts a normalized model into canonical living Markdown.
func Render(model spec.Model) []byte {
	var b strings.Builder
	writeFrontMatter(&b, model)
	fmt.Fprintf(&b, "# %s\n\n", fallback(model.Title, model.TaskID))
	fmt.Fprintf(&b, "## Current State\n\n")
	fmt.Fprintf(&b, "Status: %s\n", fallback(string(model.Status), "draft"))
	fmt.Fprintf(&b, "Current phase: %s\n", fieldValue(fallback(model.CurrentState.CurrentPhase, "none")))
	fmt.Fprintf(&b, "Next: %s\n", fieldValue(fallback(model.CurrentState.Next, "approve")))
	fmt.Fprintf(&b, "Reason: %s\n", fieldValue(fallback(model.CurrentState.Reason, "new task spec")))
	fmt.Fprintf(&b, "Blockers: %s\n", fieldValue(fallback(model.CurrentState.Blockers, "none")))
	fmt.Fprintf(&b, "Allowed follow-up command: %s\n", codeValue(fallback(model.CurrentState.AllowedFollowUp, "scafld status "+model.TaskID)))
	fmt.Fprintf(&b, "Latest runner update: %s\n", fieldValue(fallback(model.CurrentState.LatestRunnerUpdate, "none")))
	fmt.Fprintf(&b, "Review gate: %s\n\n", fieldValue(fallback(model.CurrentState.ReviewGate, "not_started")))
	fmt.Fprintf(&b, "## Summary\n\n%s\n\n", fallback(model.Summary, "No summary yet."))
	renderContext(&b, model.Context)
	renderStringList(&b, "Objectives", model.Objectives)
	renderStringList(&b, "Scope", model.Scope)
	renderStringList(&b, "Dependencies", model.Dependencies)
	renderStringList(&b, "Assumptions", model.Assumptions)
	renderStringList(&b, "Touchpoints", model.Touchpoints)
	renderRisks(&b, model.Risks)
	fmt.Fprintf(&b, "## Acceptance\n\n")
	if model.Acceptance.ValidationProfile != "" {
		fmt.Fprintf(&b, "Profile: %s\n", fieldValue(model.Acceptance.ValidationProfile))
	}
	if len(model.Acceptance.Criteria) > 0 {
		fmt.Fprintf(&b, "\nValidation:\n")
		renderCriteria(&b, model.Acceptance.Criteria)
	}
	fmt.Fprintf(&b, "\n")
	for index, phase := range model.Phases {
		number := phaseDisplayNumber(phase, index)
		fmt.Fprintf(&b, "## Phase %d: %s\n\n", number, fallback(phase.Name, phase.ID))
		fmt.Fprintf(&b, "Status: %s\n", fieldValue(fallback(phase.Status, "pending")))
		fmt.Fprintf(&b, "Dependencies: %s\n\n", csvValue(phase.Dependencies))
		if phase.Objective != "" {
			fmt.Fprintf(&b, "Objective: %s\n\n", fieldValue(phase.Objective))
		}
		fmt.Fprintf(&b, "Changes:\n")
		renderBullets(&b, phase.Changes)
		fmt.Fprintf(&b, "\nAcceptance:\n")
		renderCriteria(&b, phase.Acceptance)
		if len(phase.Acceptance) == 0 {
			fmt.Fprintf(&b, "- none\n")
		}
		fmt.Fprintf(&b, "\n")
	}
	renderStringList(&b, "Rollback", model.Rollback)
	renderReview(&b, model.Review)
	renderStringList(&b, "Self Eval", model.SelfEval)
	renderStringList(&b, "Deviations", model.Deviations)
	fmt.Fprintf(&b, "## Metadata\n\n")
	if len(model.Metadata) == 0 {
		fmt.Fprintf(&b, "- none\n")
	} else {
		keys := make([]string, 0, len(model.Metadata))
		for key := range model.Metadata {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			fmt.Fprintf(&b, "- %s: %s\n", key, fieldValue(model.Metadata[key]))
		}
	}
	fmt.Fprintf(&b, "\n## Origin\n\nCreated by: %s\nSource: %s\n\n", fieldValue(fallback(model.Origin.CreatedBy, "scafld")), fieldValue(fallback(model.Origin.Source, "plan")))
	fmt.Fprintf(&b, "## Harden Rounds\n\n")
	if len(model.HardenRounds) == 0 {
		fmt.Fprintf(&b, "- none\n")
	} else {
		for _, round := range model.HardenRounds {
			renderHardenRound(&b, round)
		}
	}
	fmt.Fprintf(&b, "\n## Planning Log\n\n")
	if len(model.PlanningLog) == 0 {
		fmt.Fprintf(&b, "- none\n")
	} else {
		for _, event := range model.PlanningLog {
			fmt.Fprintf(&b, "- %s %s\n", event.Time, event.Text)
		}
	}
	return []byte(b.String())
}

func writeFrontMatter(b *strings.Builder, model spec.Model) {
	fmt.Fprintf(b, "---\n")
	fmt.Fprintf(b, "spec_version: '%s'\n", fallback(model.Version, "2.0"))
	fmt.Fprintf(b, "task_id: %s\n", model.TaskID)
	fmt.Fprintf(b, "created: '%s'\n", model.Created)
	fmt.Fprintf(b, "updated: '%s'\n", model.Updated)
	fmt.Fprintf(b, "status: %s\n", fallback(string(model.Status), "draft"))
	fmt.Fprintf(b, "harden_status: %s\n", fallback(string(model.HardenStatus), "not_run"))
	if model.Size != "" {
		fmt.Fprintf(b, "size: %s\n", string(model.Size))
	}
	if model.RiskLevel != "" {
		fmt.Fprintf(b, "risk_level: %s\n", string(model.RiskLevel))
	}
	fmt.Fprintf(b, "---\n\n")
}

func renderStringList(b *strings.Builder, title string, items []string) {
	fmt.Fprintf(b, "## %s\n\n", title)
	renderBullets(b, items)
	fmt.Fprintf(b, "\n")
}

func renderContext(b *strings.Builder, context spec.Context) {
	if context.CWD == "" && len(context.Packages) == 0 && len(context.FilesImpacted) == 0 && len(context.Invariants) == 0 && len(context.RelatedDocs) == 0 {
		return
	}
	fmt.Fprintf(b, "## Context\n\n")
	if context.CWD != "" {
		fmt.Fprintf(b, "CWD: %s\n\n", codeValue(context.CWD))
	}
	renderContextList(b, "Packages", context.Packages)
	renderContextList(b, "Files impacted", context.FilesImpacted)
	renderContextList(b, "Invariants", context.Invariants)
	renderContextList(b, "Related docs", context.RelatedDocs)
}

func renderContextList(b *strings.Builder, title string, items []string) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(b, "%s:\n", title)
	renderBullets(b, items)
	fmt.Fprintf(b, "\n")
}

func renderRisks(b *strings.Builder, risks []spec.Risk) {
	fmt.Fprintf(b, "## Risks\n\n")
	if len(risks) == 0 {
		fmt.Fprintf(b, "- none\n\n")
		return
	}
	for _, risk := range risks {
		fmt.Fprintf(b, "- %s", risk.Description)
		if risk.Mitigation != "" {
			fmt.Fprintf(b, " - %s", risk.Mitigation)
		}
		fmt.Fprintf(b, "\n")
	}
	fmt.Fprintf(b, "\n")
}

func renderReview(b *strings.Builder, review spec.ReviewState) {
	fmt.Fprintf(b, "## Review\n\nStatus: %s\nVerdict: %s\n", fieldValue(fallback(review.Status, "not_started")), fieldValue(fallback(review.Verdict, "none")))
	if review.Mode != "" {
		fmt.Fprintf(b, "Mode: %s\n", review.Mode)
	}
	if review.Provider != "" {
		if review.Model != "" {
			fmt.Fprintf(b, "Provider: %s\n", fieldValue(review.Provider+":"+review.Model))
		} else {
			fmt.Fprintf(b, "Provider: %s\n", fieldValue(review.Provider))
		}
	}
	if review.OutputFormat != "" {
		fmt.Fprintf(b, "Output: %s\n", fieldValue(review.OutputFormat))
	}
	if len(review.Normalizations) > 0 {
		fmt.Fprintf(b, "Normalizations: %s\n", csvValue(review.Normalizations))
	}
	if review.Summary != "" {
		fmt.Fprintf(b, "Summary: %s\n", fieldValue(review.Summary))
	}
	if len(review.AttackLog) > 0 {
		fmt.Fprintf(b, "\nAttack log:\n")
		for _, attack := range review.AttackLog {
			fmt.Fprintf(b, "- %s: %s -> %s", codeValue(fallback(attack.Target, "target")), fieldValue(fallback(attack.Attack, "attack")), fallback(string(attack.Result), "result"))
			if attack.Notes != "" {
				fmt.Fprintf(b, " (%s)", fieldValue(attack.Notes))
			}
			fmt.Fprintf(b, "\n")
		}
	}
	fmt.Fprintf(b, "\nFindings:\n")
	if len(review.Findings) == 0 {
		fmt.Fprintf(b, "- none\n\n")
		return
	}
	for _, finding := range review.Findings {
		blocking := "non-blocking"
		if corereview.BlocksCompletion(finding) {
			blocking = "blocks completion"
		}
		fmt.Fprintf(b, "- [%s/%s] %s %s\n", fallback(string(finding.Severity), string(corereview.SeverityLow)), blocking, codeValue(fallback(finding.ID, "finding")), fieldValue(fallback(finding.Summary, "No summary recorded.")))
		if finding.Category != "" {
			fmt.Fprintf(b, "  - Category: %s\n", fieldValue(finding.Category))
		}
		if finding.Confidence != "" {
			fmt.Fprintf(b, "  - Confidence: %s\n", finding.Confidence)
		}
		if finding.Status != "" {
			fmt.Fprintf(b, "  - Status: %s\n", finding.Status)
		}
		if finding.ReviewPass != "" {
			fmt.Fprintf(b, "  - Review pass: %s\n", fieldValue(finding.ReviewPass))
		}
		if finding.Location != nil && finding.Location.Path != "" {
			if finding.Location.Line > 0 {
				fmt.Fprintf(b, "  - Location: %s\n", codeValue(fmt.Sprintf("%s:%d", finding.Location.Path, finding.Location.Line)))
			} else {
				fmt.Fprintf(b, "  - Location: %s\n", codeValue(finding.Location.Path))
			}
		}
		if finding.Evidence != "" {
			fmt.Fprintf(b, "  - Evidence: %s\n", fieldValue(finding.Evidence))
		}
		if finding.Impact != "" {
			fmt.Fprintf(b, "  - Impact: %s\n", fieldValue(finding.Impact))
		}
		if finding.Reproducer != "" {
			fmt.Fprintf(b, "  - Reproducer: %s\n", fieldValue(finding.Reproducer))
		}
		if finding.SuggestedFix != "" {
			fmt.Fprintf(b, "  - Suggested fix: %s\n", fieldValue(finding.SuggestedFix))
		}
		if finding.Validation != "" {
			fmt.Fprintf(b, "  - Validation: %s\n", fieldValue(finding.Validation))
		}
		if finding.RelatedSpec != "" {
			fmt.Fprintf(b, "  - Related spec: %s\n", fieldValue(finding.RelatedSpec))
		}
	}
	fmt.Fprintf(b, "\n")
}

func csvValue(items []string) string {
	if items == nil {
		return "none"
	}
	// The phase digest distinguishes an explicit empty CSV from absence.
	if len(items) == 0 {
		return ","
	}
	joined := strings.Join(items, ", ")
	// splitCSV reserves a bare "none" for absence and ignores empty items.
	if joined == "none" {
		return "none,"
	}
	return fieldValue(joined)
}

func codeValue(value string) string {
	if strings.ContainsAny(value, "\r\n`") {
		return strconv.Quote(value)
	}
	return "`" + value + "`"
}

// A field occupies one physical line. Use the parser's existing quoted
// value grammar for embedded breaks and values it would otherwise decode.
func fieldValue(value string) string {
	if strings.ContainsAny(value, "\r\n") || cleanSpecValue(value) != value {
		return strconv.Quote(value)
	}
	return value
}

func renderHardenRound(b *strings.Builder, round spec.HardenRound) {
	fmt.Fprintf(b, "### %s\n\n", fallback(round.ID, "round"))
	fmt.Fprintf(b, "Status: %s\n", fieldValue(fallback(round.Status, "in_progress")))
	fmt.Fprintf(b, "Started: %s\n", fieldValue(fallback(round.StartedAt, "none")))
	fmt.Fprintf(b, "Ended: %s\n", fieldValue(fallback(round.EndedAt, "none")))
	if round.SpecDigest != "" {
		fmt.Fprintf(b, "Spec digest: %s\n", fieldValue(round.SpecDigest))
	}
	if round.Verdict != "" {
		fmt.Fprintf(b, "Verdict: %s\n", fieldValue(round.Verdict))
	}
	if round.Provider != "" {
		fmt.Fprintf(b, "Provider: %s\n", fieldValue(round.Provider))
	}
	if round.Model != "" {
		fmt.Fprintf(b, "Model: %s\n", fieldValue(round.Model))
	}
	if round.OutputFormat != "" {
		fmt.Fprintf(b, "Output format: %s\n", fieldValue(round.OutputFormat))
	}
	if round.Summary != "" {
		fmt.Fprintf(b, "Summary: %s\n", fieldValue(round.Summary))
	}
	if round.DiagnosticPath != "" {
		diagnostic := strconv.Quote(round.DiagnosticPath)
		if !strings.ContainsAny(round.DiagnosticPath, "\r\n`") {
			diagnostic = "`" + round.DiagnosticPath + "`"
		}
		fmt.Fprintf(b, "Diagnostic: %s\n", diagnostic)
	}
	renderHardenShape(b, round.Shape)
	fmt.Fprintf(b, "\n")
	fmt.Fprintf(b, "Observations:\n")
	if len(round.Observations) == 0 {
		fmt.Fprintf(b, "- none\n\n")
	} else {
		for _, observation := range round.Observations {
			fmt.Fprintf(b, "- %s\n", fieldValue(fallback(observation.Dimension, "observation")))
			fmt.Fprintf(b, "  - Result: %s\n", fieldValue(observation.Result))
			fmt.Fprintf(b, "  - Anchor: %s\n", fieldValue(observation.Anchor))
			if observation.Note != "" {
				fmt.Fprintf(b, "  - Note: %s\n", fieldValue(observation.Note))
			}
			if observation.Question != "" {
				fmt.Fprintf(b, "  - Question: %s\n", fieldValue(observation.Question))
			}
			if observation.Recommended != "" {
				fmt.Fprintf(b, "  - Recommended answer: %s\n", fieldValue(observation.Recommended))
			}
			if observation.IfUnanswered != "" {
				fmt.Fprintf(b, "  - If unanswered: %s\n", fieldValue(observation.IfUnanswered))
			}
			if observation.Default != "" {
				fmt.Fprintf(b, "  - Default: %s\n", fieldValue(observation.Default))
			}
			if observation.Status != "" {
				fmt.Fprintf(b, "  - Status: %s\n", fieldValue(observation.Status))
			}
		}
		fmt.Fprintf(b, "\n")
	}
}

func renderHardenShape(b *strings.Builder, shape spec.HardenShape) {
	fmt.Fprintf(b, "Shape decision: %s\n", fieldValue(fallback(shape.Decision, "")))
	fmt.Fprintf(b, "True shape: %s\n", fieldValue(fallback(shape.TrueShape, "")))
	fmt.Fprintf(b, "Minimal plan: %s\n", fieldValue(fallback(shape.MinimalPlan, "")))
	fmt.Fprintf(b, "Shared owner: %s\n", fieldValue(fallback(shape.SharedOwner, "")))
	fmt.Fprintf(b, "Adapter boundaries: %s\n", fieldValue(fallback(strings.Join(shape.AdapterBoundaries, "; "), "")))
	fmt.Fprintf(b, "Required spec edits: %s\n", fieldValue(strings.Join(shape.RequiredSpecEdits, "; ")))
}

func renderBullets(b *strings.Builder, items []string) {
	if len(items) == 0 {
		fmt.Fprintf(b, "- none\n")
		return
	}
	for _, item := range items {
		fmt.Fprintf(b, "- %s\n", item)
	}
}

func renderCriteria(b *strings.Builder, criteria []spec.Criterion) {
	for _, c := range criteria {
		title := c.Title
		if title != "" {
			title = " " + title
		}
		fmt.Fprintf(b, "- [%s] `%s` %s -%s\n", checked(c.Status), c.ID, fallback(c.Type, "command"), title)
		if c.Command != "" {
			fmt.Fprintf(b, "  - Command: %s\n", codeValue(c.Command))
		}
		fmt.Fprintf(b, "  - Expected kind: `%s`\n", string(expectedKindForRender(c)))
		fmt.Fprintf(b, "  - Status: %s\n", fieldValue(fallback(c.Status, "pending")))
		if c.Evidence != "" {
			fmt.Fprintf(b, "  - Evidence: %s\n", fieldValue(c.Evidence))
		}
		if c.SourceEvent != "" {
			fmt.Fprintf(b, "  - Source event: %s\n", fieldValue(c.SourceEvent))
		}
	}
}

func expectedKindForRender(criterion spec.Criterion) acceptance.ExpectedKind {
	if criterion.ExpectedKind != "" {
		return criterion.ExpectedKind
	}
	switch fallback(criterion.Type, "command") {
	case "browser":
		return acceptance.ExpectedBrowserEvidence
	case "manual":
		return acceptance.ExpectedManual
	default:
		return acceptance.ExpectedExitCodeZero
	}
}

func phaseDisplayNumber(phase spec.Phase, index int) int {
	if phase.Number != 0 {
		return phase.Number
	}
	if strings.HasPrefix(phase.ID, "phase") {
		var number int
		if _, err := fmt.Sscanf(phase.ID, "phase%d", &number); err == nil {
			return number
		}
	}
	return index + 1
}

func checked(status string) string {
	if status == "pass" || status == "completed" {
		return "x"
	}
	return " "
}

func fallback(value, fb string) string {
	if strings.TrimSpace(value) == "" {
		return fb
	}
	return value
}
