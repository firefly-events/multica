package repocache

import (
	"os/exec"
	"strings"
	"testing"
)

func TestTaskBranchName(t *testing.T) {
	t.Parallel()
	const taskID = "a1b2c3d4-e5f6-7890-abcd-ef1234567890"
	key := taskKey(taskID) // "ef1234567890"

	cases := []struct {
		name   string
		params WorktreeParams
		want   string
	}{
		{
			name:   "issue task gets ticket and title slug",
			params: WorktreeParams{AgentName: "flayr-review", TaskID: taskID, IssueIdentifier: "FFE-123", IssueTitle: "Reject expired invites"},
			want:   "agent/flayr-review/ffe-123-reject-expired-invites-" + key,
		},
		{
			name:   "long title is cut at a word boundary",
			params: WorktreeParams{AgentName: "flayr-build", TaskID: taskID, IssueIdentifier: "FFE-666", IssueTitle: "Multica checkout: name agent branches agent/<agent>/<ticket>-<slug>, not a task hash"},
			want:   "agent/flayr-build/ffe-666-multica-checkout-name-agent-" + key,
		},
		{
			name:   "title with nothing usable falls back to the ticket",
			params: WorktreeParams{AgentName: "j", TaskID: taskID, IssueIdentifier: "MUL-7", IssueTitle: "修复登录"},
			want:   "agent/j/mul-7-" + key,
		},
		{
			name:   "no title",
			params: WorktreeParams{AgentName: "j", TaskID: taskID, IssueIdentifier: "MUL-7"},
			want:   "agent/j/mul-7-" + key,
		},
		{
			name:   "task without an issue keeps the task-scoped name",
			params: WorktreeParams{AgentName: "Code Reviewer", TaskID: taskID, IssueTitle: "ignored without an identifier"},
			want:   "agent/code-reviewer/" + key,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := taskBranchName(tc.params)
			if got != tc.want {
				t.Fatalf("taskBranchName = %q, want %q", got, tc.want)
			}
			if err := exec.Command("git", "check-ref-format", "--branch", got).Run(); err != nil {
				t.Fatalf("%q is not a valid branch name: %v", got, err)
			}
		})
	}
}

func TestBranchSlug(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in     string
		maxLen int
		want   string
	}{
		{"  Fix: the --thing!  ", 32, "fix-the-thing"},
		{"abcdefghij klm", 10, "abcdefghij"},   // cut lands exactly on a boundary
		{"abcdefghijklmnop", 10, "abcdefghij"}, // one long word is hard-cut
		{"abc defghijklmnop", 10, "abc"},       // otherwise back off to the last word
		{"---", 10, ""},
	}
	for _, tc := range cases {
		if got := branchSlug(tc.in, tc.maxLen); got != tc.want {
			t.Errorf("branchSlug(%q, %d) = %q, want %q", tc.in, tc.maxLen, got, tc.want)
		}
	}
}

// End to end through CreateWorktree: the checkout lands on the readable branch,
// and a repeated checkout by the same task recognises it as its own.
func TestCreateWorktreeNamesBranchAfterIssue(t *testing.T) {
	t.Parallel()
	sourceRepo := createTestRepo(t)
	cache := New(t.TempDir(), testLogger())
	if err := cache.Sync("ws-1", []RepoInfo{{URL: sourceRepo}}); err != nil {
		t.Fatalf("sync failed: %v", err)
	}

	params := WorktreeParams{
		WorkspaceID:     "ws-1",
		RepoURL:         sourceRepo,
		WorkDir:         t.TempDir(),
		AgentName:       "flayr-review",
		TaskID:          "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
		IssueIdentifier: "FFE-123",
		IssueTitle:      "Reject expired invites",
	}
	result, err := cache.CreateWorktree(params)
	if err != nil {
		t.Fatalf("CreateWorktree failed: %v", err)
	}
	want := "agent/flayr-review/ffe-123-reject-expired-invites-ef1234567890"
	if result.BranchName != want {
		t.Fatalf("branch = %q, want %q", result.BranchName, want)
	}
	out, err := exec.Command("git", "-C", result.Path, "branch", "--show-current").Output()
	if err != nil {
		t.Fatalf("show branch failed: %v", err)
	}
	if got := strings.TrimSpace(string(out)); got != want {
		t.Fatalf("checked out %q, want %q", got, want)
	}

	again, err := cache.CreateWorktree(params)
	if err != nil {
		t.Fatalf("second CreateWorktree failed: %v", err)
	}
	if again.Kept != KeptTaskBranch || again.BranchName != want {
		t.Fatalf("second checkout = (kept %q, branch %q), want (kept %q, branch %q)", again.Kept, again.BranchName, KeptTaskBranch, want)
	}
}
