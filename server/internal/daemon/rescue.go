package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/multica-ai/multica/server/pkg/agent"
)

// Rescue reruns (PANT-1232) continue a run that died mid-work by resuming its
// Claude Code session with --fork-session. The fork writes a new transcript, so
// the interrupted run's transcript is read but never modified, and the rescue
// can be repeated. A rescue never degrades into a fresh session: if the source
// session cannot be resumed the run fails with one of these reasons, so the
// caller sees a failed rescue instead of a run that silently starts over.
const (
	// The session was unavailable before launch: withheld by the server,
	// unsupported provider, or no transcript in this runtime's session store.
	failureReasonRescueSessionUnavailable = "rescue_session_unavailable"
	// The CLI was launched and refused to resume the session.
	failureReasonRescueResumeFailed = "rescue_resume_failed"
)

// claudeTranscriptExists reports whether configDir holds a non-empty Claude
// Code transcript for sessionID in any project directory. Claude Code resolves
// --resume <id> by the same global search when the id is not under the current
// cwd's project directory, so a rescue does not need to copy the transcript.
func claudeTranscriptExists(configDir, sessionID string) bool {
	if configDir == "" || sessionID == "" || sessionID == "." || sessionID == ".." ||
		strings.ContainsAny(sessionID, "/\\:*?[]\x00") {
		return false
	}
	// Enumerate with ReadDir rather than filepath.Glob so configDir is taken
	// literally: a path containing glob metacharacters must still match.
	projectsDir := filepath.Join(configDir, "projects")
	projects, err := os.ReadDir(projectsDir)
	if err != nil {
		return false
	}
	for _, project := range projects {
		path := filepath.Join(projectsDir, project.Name(), sessionID+".jsonl")
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
			return true
		}
	}
	return false
}

// rescuePreflight returns an empty string when task can be rescued on this
// runtime, and otherwise the reason it cannot. It must run before any resume
// gate that could drop the session.
func rescuePreflight(task Task, provider string, builtin bool, childEnv map[string]string, cwd string) string {
	if task.RescueUnavailableReason != "" {
		return task.RescueUnavailableReason
	}
	if task.PriorSessionID == "" {
		return "the server did not hand over a session to resume"
	}
	if provider != "claude" || !builtin {
		return fmt.Sprintf("rescue needs the built-in Claude Code runtime, this agent runs %q", provider)
	}
	configDir, err := agent.ClaudeConfigDir(childEnv, cwd)
	if err != nil {
		return "could not resolve the Claude config directory: " + err.Error()
	}
	if !claudeTranscriptExists(configDir, task.PriorSessionID) {
		return fmt.Sprintf("session %s has no transcript in this runtime's Claude session store", task.PriorSessionID)
	}
	return ""
}

// rescueFailureComment is the run comment for a rescue that could not resume.
func rescueFailureComment(reason string) string {
	return "Rescue failed: " + reason + ". The interrupted run's session was not resumed and no fresh session was started."
}

// WithRescue adds the rescue block to the prompt: the agent is continuing an
// interrupted run from a new working directory and must recover its work.
func WithRescue(cwd, priorWorkDir, branch string) PromptOption {
	return func(o *promptOpts) {
		o.rescue = true
		o.rescueCwd = cwd
		o.rescuePriorWorkDir = priorWorkDir
		o.rescueBranch = branch
	}
}

func buildRescueBlock(o promptOpts) string {
	if !o.rescue {
		return ""
	}
	var b strings.Builder
	b.WriteString("[Rescue]\n")
	b.WriteString("You were interrupted: your previous run stopped before it finished. This run continues that conversation.\n")
	if o.rescueCwd != "" {
		fmt.Fprintf(&b, "Your working directory is now `%s`.", o.rescueCwd)
	}
	if o.rescuePriorWorkDir != "" && o.rescuePriorWorkDir != o.rescueCwd {
		fmt.Fprintf(&b, " This run could not reuse the old working directory `%s`; do not rely on files you did not push from it.", o.rescuePriorWorkDir)
	}
	b.WriteString("\n")
	if o.rescueBranch != "" {
		fmt.Fprintf(&b, "Branch `%s` holds the work you pushed. Stay on your current branch: fetch and merge `origin/%s` into it instead of switching HEAD, then push your branch to it (`git push origin HEAD:%s`) so its existing pull request picks up the work. Recreate from your transcript any edits that are not on it.\n", o.rescueBranch, o.rescueBranch, o.rescueBranch)
	} else {
		b.WriteString("If you pushed a branch for this work, merge it into your current branch instead of switching HEAD; otherwise recreate your edits from your transcript.\n")
	}
	b.WriteString("Check what is already done before redoing anything, then continue the task.\n\n")
	return b.String()
}
