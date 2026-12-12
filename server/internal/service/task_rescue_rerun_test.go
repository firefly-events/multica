package service

import (
	"testing"

	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/taskfailure"
)

func TestIsRescueRerun(t *testing.T) {
	cases := []struct {
		name       string
		context    string
		wantRescue bool
		wantBranch string
	}{
		{"empty context", ``, false, ""},
		{"plain rerun", `{"fresh_rerun":true}`, false, ""},
		{"rescue without branch", `{"rescue_rerun":true}`, true, ""},
		{"rescue with branch", `{"rescue_rerun":true,"rescue_branch":"pant-1-fix"}`, true, "pant-1-fix"},
		{"branch without rescue is ignored", `{"rescue_branch":"pant-1-fix"}`, false, ""},
		{"malformed context", `{"rescue_rerun":`, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rescue, branch := IsRescueRerun(db.AgentTaskQueue{Context: []byte(tc.context)})
			if rescue != tc.wantRescue || branch != tc.wantBranch {
				t.Fatalf("IsRescueRerun(%s) = (%v, %q), want (%v, %q)", tc.context, rescue, branch, tc.wantRescue, tc.wantBranch)
			}
		})
	}
}

func TestRetryEligibleNeverRetriesRescueReruns(t *testing.T) {
	base := db.AgentTaskQueue{Attempt: 1, MaxAttempts: 3}
	base.IssueID.Valid = true
	reason := string(taskfailure.ReasonRuntimeOffline)

	if !retryEligible(reason, base) {
		t.Fatal("precondition: an ordinary issue task failing with runtime_offline must be retry-eligible")
	}
	rescue := base
	rescue.Context = []byte(`{"rescue_rerun":true,"rescue_branch":"pant-1-fix"}`)
	if retryEligible(reason, rescue) {
		t.Fatal("a rescue rerun must never be retried automatically: the retry would resume the source session without forking it")
	}
}
