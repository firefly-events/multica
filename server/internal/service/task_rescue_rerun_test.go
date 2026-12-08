package service

import (
	"testing"

	db "github.com/multica-ai/multica/server/pkg/db/generated"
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
