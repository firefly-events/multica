package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func newTestAutopilotUpdateCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "update"}
	cmd.Flags().String("server-url", "", "")
	cmd.Flags().String("token", "", "")
	cmd.Flags().String("workspace-id", "", "")
	cmd.Flags().String("title", "", "")
	cmd.Flags().String("description", "", "")
	cmd.Flags().String("agent", "", "")
	cmd.Flags().String("squad", "", "")
	cmd.Flags().String("squad-id", "", "")
	cmd.Flags().String("project", "", "")
	cmd.Flags().String("status", "", "")
	cmd.Flags().String("pause-reason", "", "")
	cmd.Flags().String("mode", "", "")
	cmd.Flags().String("issue-title-template", "", "")
	cmd.Flags().StringArray("subscriber", nil, "")
	cmd.Flags().Bool("clear-subscribers", false, "")
	cmd.Flags().String("output", "json", "")
	return cmd
}

func TestAutopilotUpdatePauseRequiresReason(t *testing.T) {
	const apID = "11111111-1111-1111-1111-111111111111"
	var gotBody map[string]any
	patchCalls := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPatch && r.URL.Path == "/api/autopilots/"+apID {
			patchCalls++
			_ = json.NewDecoder(r.Body).Decode(&gotBody)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":           apID,
				"title":        "demo",
				"status":       "paused",
				"pause_reason": gotBody["pause_reason"],
				"paused_by":    "22222222-2222-2222-2222-222222222222",
				"paused_at":    "2026-12-30T12:00:00Z",
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	// Refuses missing --pause-reason.
	cmd := newTestAutopilotUpdateCmd()
	_ = cmd.Flags().Set("server-url", srv.URL)
	_ = cmd.Flags().Set("token", "tok")
	_ = cmd.Flags().Set("workspace-id", "ws-1")
	_ = cmd.Flags().Set("status", "paused")
	if err := runAutopilotUpdate(cmd, []string{apID}); err == nil || !strings.Contains(err.Error(), "--pause-reason") {
		t.Fatalf("expected --pause-reason error, got %v", err)
	}
	if patchCalls != 0 {
		t.Fatalf("expected 0 PATCH calls when reason missing, got %d", patchCalls)
	}

	// Refuses whitespace-only --pause-reason.
	cmd2 := newTestAutopilotUpdateCmd()
	_ = cmd2.Flags().Set("server-url", srv.URL)
	_ = cmd2.Flags().Set("token", "tok")
	_ = cmd2.Flags().Set("workspace-id", "ws-1")
	_ = cmd2.Flags().Set("status", "paused")
	_ = cmd2.Flags().Set("pause-reason", "   ")
	if err := runAutopilotUpdate(cmd2, []string{apID}); err == nil || !strings.Contains(err.Error(), "--pause-reason") {
		t.Fatalf("expected --pause-reason error for whitespace, got %v", err)
	}
	if patchCalls != 0 {
		t.Fatalf("expected 0 PATCH calls when reason blank, got %d", patchCalls)
	}

	// Accepts non-empty --pause-reason and sends trimmed value.
	cmd3 := newTestAutopilotUpdateCmd()
	_ = cmd3.Flags().Set("server-url", srv.URL)
	_ = cmd3.Flags().Set("token", "tok")
	_ = cmd3.Flags().Set("workspace-id", "ws-1")
	_ = cmd3.Flags().Set("status", "paused")
	_ = cmd3.Flags().Set("pause-reason", "  maintenance  ")
	if err := runAutopilotUpdate(cmd3, []string{apID}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if patchCalls != 1 {
		t.Fatalf("expected 1 PATCH call, got %d", patchCalls)
	}
	if gotBody["pause_reason"] != "maintenance" {
		t.Fatalf("pause_reason = %v, want %q", gotBody["pause_reason"], "maintenance")
	}
}
