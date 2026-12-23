package e2e

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nilstate/scafld/v2/internal/core/session"
)

func TestHeadlinePathExecutesFinalizeReceiptVerify(t *testing.T) {
	bin := testBinary(t)
	root := t.TempDir()
	fakeCodex := writeFakeCodexReviewer(t)

	run(t, bin, "init", "--root", root, "--no-agent-docs")
	initGitWorkspace(t, root)
	runGit(t, root, "config", "user.name", "scafld")
	runGit(t, root, "config", "user.email", "scafld@example.invalid")
	writeFile(t, root, "file.txt", "base\n")
	runGit(t, root, "add", "-A")
	runGit(t, root, "commit", "-m", "base")
	writeFile(t, root, "file.txt", "changed\n")
	head := gitOutput(t, root, "rev-parse", "HEAD")
	run(t, bin, "plan", "--root", root, "headline-path", "--title", "Headline path", "--command", "test -f file.txt")
	run(t, bin, "approve", "--root", root, "headline-path")
	run(t, bin, "build", "--root", root, "headline-path")
	run(t, bin, "build", "--root", root, "headline-path")
	runWithEnv(t, []string{"OPENAI_API_KEY=fake-test-key"}, bin, "review", "--root", root, "headline-path", "--review-scope", "file.txt", "--provider", "codex", "--provider-binary", fakeCodex)
	if err := os.Remove(fakeCodex); err != nil {
		t.Fatal(err)
	}

	finalizeReq := map[string]any{
		"task_id":    "headline-path",
		"root":       root,
		"scope_hint": []string{"file.txt"},
	}
	request, err := json.Marshal(finalizeReq)
	if err != nil {
		t.Fatal(err)
	}
	finalizeOut := runWithInput(t, nil, bin, []string{"finalize", "--json", "--stdin"}, append(request, '\n'))
	var finalizeResp struct {
		OK              bool   `json:"ok"`
		Verdict         string `json:"verdict"`
		ReceiptPath     string `json:"receipt_path"`
		TaskReceiptPath string `json:"task_receipt_path"`
	}
	if err := json.Unmarshal(finalizeOut, &finalizeResp); err != nil {
		t.Fatalf("decode finalize response: %v\n%s", err, finalizeOut)
	}
	if !finalizeResp.OK || finalizeResp.Verdict != "pass" {
		t.Fatalf("finalize response = %+v\n%s", finalizeResp, finalizeOut)
	}
	if filepath.Base(finalizeResp.ReceiptPath) != "latest.json" {
		t.Fatalf("receipt_path = %q, want latest.json", finalizeResp.ReceiptPath)
	}
	for _, path := range []string{finalizeResp.ReceiptPath, finalizeResp.TaskReceiptPath} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("receipt file %s missing: %v", path, err)
		}
	}

	trustedKeys := filepath.Join(root, ".scafld", "trusted-keys.json")
	run(t, bin, "verify", "--root", root, finalizeResp.ReceiptPath, "--target", head, "--trusted-keys", trustedKeys)
	run(t, bin, "verify", "--root", root, "--target", head, "--trusted-keys", trustedKeys)
	archived, err := filepath.Glob(filepath.Join(root, ".scafld", "specs", "archive", "*", "headline-path.md"))
	if err != nil || len(archived) != 1 {
		t.Fatalf("archived specs = %v err=%v, want one", archived, err)
	}
	retryOut := runWithInput(t, nil, bin, []string{"finalize", "--json", "--stdin"}, append(request, '\n'))
	var retryResp struct {
		OK      bool   `json:"ok"`
		Verdict string `json:"verdict"`
	}
	if err := json.Unmarshal(retryOut, &retryResp); err != nil {
		t.Fatalf("decode idempotent finalize response: %v\n%s", err, retryOut)
	}
	if !retryResp.OK || retryResp.Verdict != "pass" {
		t.Fatalf("idempotent finalize response = %+v\n%s", retryResp, retryOut)
	}
}

func TestConcurrentFinalizeKeepsOneReceipt(t *testing.T) {
	bin := testBinary(t)
	root := t.TempDir()
	fakeCodex := writeFakeCodexReviewer(t)

	run(t, bin, "init", "--root", root, "--no-agent-docs")
	initGitWorkspace(t, root)
	runGit(t, root, "config", "user.name", "scafld")
	runGit(t, root, "config", "user.email", "scafld@example.invalid")
	writeFile(t, root, "file.txt", "base\n")
	runGit(t, root, "add", "-A")
	runGit(t, root, "commit", "-m", "base")
	writeFile(t, root, "file.txt", "changed\n")
	run(t, bin, "plan", "--root", root, "race-finalize", "--title", "Concurrent finalize", "--command", "test -f file.txt")
	run(t, bin, "approve", "--root", root, "race-finalize")
	run(t, bin, "build", "--root", root, "race-finalize")
	run(t, bin, "build", "--root", root, "race-finalize")
	runWithEnv(t, []string{"OPENAI_API_KEY=fake-test-key"}, bin, "review", "--root", root, "race-finalize", "--review-scope", "file.txt", "--provider", "codex", "--provider-binary", fakeCodex)
	if err := os.Remove(fakeCodex); err != nil {
		t.Fatal(err)
	}

	request, err := json.Marshal(map[string]any{
		"task_id":    "race-finalize",
		"root":       root,
		"scope_hint": []string{"file.txt"},
	})
	if err != nil {
		t.Fatal(err)
	}
	results := runTwoFinalizeCommands(t, nil, bin, append(request, '\n'))
	successes := 0
	failures := 0
	for _, result := range results {
		if result.Err == nil {
			successes++
			continue
		}
		failures++
		if !strings.Contains(result.Stderr, "anchor finalization") || (!strings.Contains(result.Stderr, "ledger") && !strings.Contains(result.Stderr, "different finalization receipt is already anchored")) {
			t.Fatalf("losing finalize did not fail closed on ledger chain:\nstdout:\n%s\nstderr:\n%s\nerr: %v", result.Stdout, result.Stderr, result.Err)
		}
	}
	if successes < 1 || successes+failures != 2 {
		t.Fatalf("successes=%d failures=%d results=%+v", successes, failures, results)
	}

	ledgerData, err := os.ReadFile(filepath.Join(root, ".scafld", "runs", "race-finalize", "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	var ledger session.Session
	if err := json.Unmarshal(ledgerData, &ledger); err != nil {
		t.Fatal(err)
	}
	ledger = session.Replay(ledger)
	if !ledger.LedgerValid {
		t.Fatalf("ledger invalid after race: %s", ledger.LedgerError)
	}
	receipts := 0
	for _, entry := range ledger.Entries {
		if entry.Type == session.EntryReceipt {
			receipts++
		}
	}
	if receipts != 1 {
		t.Fatalf("receipt entries = %d, want 1: %+v", receipts, ledger.Entries)
	}
	archived, err := filepath.Glob(filepath.Join(root, ".scafld", "specs", "archive", "*", "race-finalize.md"))
	if err != nil || len(archived) != 1 {
		t.Fatalf("want one archive after concurrent finalization, got %v: %v", archived, err)
	}
	data, err := os.ReadFile(archived[0])
	if err != nil || !bytes.Contains(data, []byte("status: completed\n")) || !bytes.Contains(data, []byte("Concurrent finalize")) {
		t.Fatalf("archive missing or incomplete after concurrent finalization: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".scafld", "specs", "approved", "race-finalize.md")); !os.IsNotExist(err) {
		t.Fatalf("expected approved spec to move to archive, got %v", err)
	}
	for _, replacement := range [][]byte{nil, bytes.ReplaceAll(data, []byte("Concurrent finalize"), []byte("Other contract"))} {
		if replacement == nil {
			if err := os.Remove(archived[0]); err != nil {
				t.Fatal(err)
			}
		} else if err := os.WriteFile(archived[0], replacement, 0600); err != nil {
			t.Fatal(err)
		}
		for _, result := range runTwoFinalizeCommands(t, nil, bin, append(request, '\n')) {
			if result.Err == nil || !strings.Contains(result.Stderr, "contract") {
				t.Fatalf("replayed receipt without matching source: %+v", result)
			}
		}
	}
	if err := os.WriteFile(archived[0], data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, result := range runTwoFinalizeCommands(t, nil, bin, append(request, '\n')) {
		if result.Err != nil {
			t.Fatalf("intact receipt recovery failed: %s", result.Stderr)
		}
	}
}

func writeFakeCodexReviewer(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "codex")
	script := `#!/bin/sh
set -eu
out=""
while [ "$#" -gt 0 ]; do
  if [ "$1" = "--output-last-message" ]; then
    shift
    out="$1"
  fi
  shift || true
done
if [ -z "$out" ]; then
  echo "missing --output-last-message" >&2
  exit 2
fi
` + reviewCommandPrintf(passingReviewDossierJSON("discover", "clean", "headline path", 6)) + ` > "$out"
`
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

type finalizeCommandResult struct {
	Stdout string
	Stderr string
	Err    error
}

func runTwoFinalizeCommands(t *testing.T, env []string, bin string, input []byte) []finalizeCommandResult {
	t.Helper()
	type running struct {
		cmd    *exec.Cmd
		stdout *bytes.Buffer
		stderr *bytes.Buffer
	}
	runningCommands := make([]running, 0, 2)
	for i := 0; i < 2; i++ {
		cmd := exec.Command(bin, "finalize", "--json", "--stdin")
		cmd.Env = append(os.Environ(), env...)
		cmd.Stdin = bytes.NewReader(input)
		stdout := &bytes.Buffer{}
		stderr := &bytes.Buffer{}
		cmd.Stdout = stdout
		cmd.Stderr = stderr
		if err := cmd.Start(); err != nil {
			t.Fatalf("start finalize %d: %v", i, err)
		}
		runningCommands = append(runningCommands, running{cmd: cmd, stdout: stdout, stderr: stderr})
	}
	results := make([]finalizeCommandResult, 0, len(runningCommands))
	for _, running := range runningCommands {
		err := running.cmd.Wait()
		results = append(results, finalizeCommandResult{Stdout: running.stdout.String(), Stderr: running.stderr.String(), Err: err})
	}
	return results
}

func runWithEnv(t *testing.T, env []string, bin string, args ...string) []byte {
	t.Helper()
	return runWithInput(t, env, bin, args, nil)
}

func runWithInput(t *testing.T, env []string, bin string, args []string, input []byte) []byte {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), env...)
	if input != nil {
		cmd.Stdin = bytes.NewReader(input)
	}
	var out bytes.Buffer
	var errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		t.Fatalf("%s %s failed: %v\nstdout:\n%s\nstderr:\n%s", bin, strings.Join(args, " "), err, out.String(), errOut.String())
	}
	return out.Bytes()
}

func quoteYAML(value string) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return `""`
	}
	return string(encoded)
}

func gitOutput(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestFinalizeRecoversAuditedHumanReview(t *testing.T) {
	bin, root := testBinary(t), t.TempDir()
	run(t, bin, "init", "--root", root, "--no-agent-docs")
	initGitWorkspace(t, root)
	writeFile(t, root, "file.txt", "base\n")
	gitCommitAll(t, root, "base")
	writeFile(t, root, "file.txt", "changed\n")
	const task = "reviewed-task"
	run(t, bin, "plan", "--root", root, task, "--title", "Reviewed task", "--command", "test -f file.txt")
	run(t, bin, "approve", "--root", root, task)
	for range 2 {
		run(t, bin, "build", "--root", root, task)
	}
	run(t, bin, "review", "--root", root, task, "--human-reviewed", "--reason", "Test operator checked the change")
	request, err := json.Marshal(map[string]any{"task_id": task, "root": root, "scope_hint": []string{"file.txt"}})
	if err != nil {
		t.Fatal(err)
	}
	specPath := filepath.Join(root, ".scafld", "specs", "approved", task+".md")
	original, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(specPath); err != nil {
		t.Fatal(err)
	}
	for _, replacement := range [][]byte{nil, bytes.ReplaceAll(original, []byte("Reviewed task"), []byte("Changed title"))} {
		if replacement != nil {
			if err := os.WriteFile(specPath, replacement, 0600); err != nil {
				t.Fatal(err)
			}
		}
		for _, r := range runTwoFinalizeCommands(t, nil, bin, append(request, '\n')) {
			if r.Err == nil || !strings.Contains(r.Stderr, "stale") {
				t.Fatalf("missing or replaced reviewed source accepted: %s", r.Stderr)
			}
		}
	}
	if err := os.WriteFile(specPath, original, 0600); err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		for _, r := range runTwoFinalizeCommands(t, nil, bin, append(request, '\n')) {
			if r.Err != nil && (i == 1 || !strings.Contains(r.Stderr, "anchor finalization")) {
				t.Fatalf("finalize: %s", r.Stderr)
			}
		}
	}

	archived, err := filepath.Glob(filepath.Join(root, ".scafld", "specs", "archive", "*", task+".md"))
	if err != nil || len(archived) != 1 {
		t.Fatalf("archive after human review: %v %v", archived, err)
	}
	if err := os.Rename(archived[0], specPath); err != nil {
		t.Fatal(err)
	}
	for _, r := range runTwoFinalizeCommands(t, nil, bin, append(request, '\n')) {
		if r.Err != nil {
			t.Fatalf("completed source recovery: %s", r.Stderr)
		}
	}
	if _, err := os.Stat(specPath); !os.IsNotExist(err) {
		t.Fatal("completed source left in approved directory")
	}
	if _, err := os.Stat(archived[0]); err != nil {
		t.Fatal(err)
	}
}
