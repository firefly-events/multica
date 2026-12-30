package daemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClaudeTranscriptExistsSearchesAllProjects(t *testing.T) {
	configDir := t.TempDir()
	projectDir := filepath.Join(configDir, "projects", "-some-other-cwd")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, "sess-1.jsonl"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, "empty.jsonl"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if !claudeTranscriptExists(configDir, "sess-1") {
		t.Fatal("transcript under another project's directory must be found")
	}
	for _, id := range []string{"", "missing", "empty", "*", "../sess-1", "sess-?"} {
		if claudeTranscriptExists(configDir, id) {
			t.Fatalf("claudeTranscriptExists(%q) = true, want false", id)
		}
	}
}

func TestRescuePreflightRefusesWithoutResumableSession(t *testing.T) {
	configDir := t.TempDir()
	env := map[string]string{"CLAUDE_CONFIG_DIR": configDir}
	cwd := t.TempDir()

	cases := []struct {
		name     string
		task     Task
		provider string
		builtin  bool
		want     string
	}{
		{"server withheld", Task{RescueMode: true, RescueUnavailableReason: "source session was retired by a later run"}, "claude", true, "retired"},
		{"no session", Task{RescueMode: true}, "claude", true, "did not hand over"},
		{"other provider", Task{RescueMode: true, PriorSessionID: "sess-1"}, "codex", true, "Claude Code"},
		{"custom command", Task{RescueMode: true, PriorSessionID: "sess-1"}, "claude", false, "Claude Code"},
		{"no transcript", Task{RescueMode: true, PriorSessionID: "sess-1"}, "claude", true, "no transcript"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := rescuePreflight(tc.task, tc.provider, tc.builtin, env, cwd)
			if !strings.Contains(got, tc.want) {
				t.Fatalf("rescuePreflight = %q, want it to mention %q", got, tc.want)
			}
		})
	}

	projectDir := filepath.Join(configDir, "projects", "-old-workdir")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, "sess-1.jsonl"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := rescuePreflight(Task{RescueMode: true, PriorSessionID: "sess-1"}, "claude", true, env, cwd); got != "" {
		t.Fatalf("rescuePreflight with a transcript in the store = %q, want empty", got)
	}
}

func TestRescueBlock(t *testing.T) {
	var o promptOpts
	if got := buildRescueBlock(o); got != "" {
		t.Fatalf("no rescue option must render nothing, got %q", got)
	}

	WithRescue("/new/wd", "/old/wd", "pant-1-fix")(&o)
	got := buildRescueBlock(o)
	for _, want := range []string{"[Rescue]", "interrupted", "`/new/wd`", "could not reuse the old working directory `/old/wd`", "merge `origin/pant-1-fix`", "git push origin HEAD:pant-1-fix"} {
		if !strings.Contains(got, want) {
			t.Fatalf("rescue block missing %q:\n%s", want, got)
		}
	}

	o = promptOpts{}
	WithRescue("/same/wd", "", "")(&o)
	got = buildRescueBlock(o)
	if strings.Contains(got, "could not reuse") {
		t.Fatalf("a reused working directory must not be called unreusable:\n%s", got)
	}
	if !strings.Contains(got, "recreate your edits from your transcript") {
		t.Fatalf("without a branch the block must point at the transcript:\n%s", got)
	}
}

func TestClaudeTranscriptExistsTreatsConfigDirLiterally(t *testing.T) {
	configDir := filepath.Join(t.TempDir(), "[work]", ".claude")
	projectDir := filepath.Join(configDir, "projects", "-some-project")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, "sess-1.jsonl"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !claudeTranscriptExists(configDir, "sess-1") {
		t.Fatal("a config dir containing glob metacharacters must still find the transcript")
	}
}
