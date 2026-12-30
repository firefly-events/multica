package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

func TestAutopilotToResponseIncludesPauseAttribution(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	pauserUUID := uuid.New()
	var pauserPG pgtype.UUID
	copy(pauserPG.Bytes[:], pauserUUID[:])
	pauserPG.Valid = true

	ap := db.Autopilot{
		Status:      "paused",
		PauseReason: pgtype.Text{String: "maintenance window", Valid: true},
		PausedBy:    pauserPG,
		PausedAt:    pgtype.Timestamptz{Time: now, Valid: true},
	}

	resp := autopilotToResponse(ap, nil)
	if resp.PauseReason == nil || *resp.PauseReason != "maintenance window" {
		t.Fatalf("pause_reason = %v, want %q", resp.PauseReason, "maintenance window")
	}
	if resp.PausedBy == nil || *resp.PausedBy != pauserUUID.String() {
		t.Fatalf("paused_by = %v, want %q", resp.PausedBy, pauserUUID.String())
	}
	if resp.PausedAt == nil || *resp.PausedAt == "" {
		t.Fatalf("paused_at = %v, want non-empty timestamp", resp.PausedAt)
	}
}

func TestUpdateAutopilotPauseRequiresReason(t *testing.T) {
	if testHandler == nil {
		t.Skip("database not available")
	}

	agentID := createHandlerTestAgent(t, "autopilot-pause-agent", nil)

	// Create an active autopilot.
	createBody, _ := json.Marshal(map[string]any{
		"title":          "pause-test-autopilot",
		"assignee_type":  "agent",
		"assignee_id":    agentID,
		"execution_mode": "run_only",
	})
	createReq := newRequest(http.MethodPost, "/api/autopilots", bytes.NewReader(createBody))
	createW := httptest.NewRecorder()
	testHandler.CreateAutopilot(createW, createReq)
	if createW.Code != http.StatusCreated {
		t.Fatalf("CreateAutopilot: expected 201, got %d: %s", createW.Code, createW.Body.String())
	}
	var created AutopilotResponse
	if err := json.NewDecoder(createW.Body).Decode(&created); err != nil {
		t.Fatalf("decode create: %v", err)
	}

	patch := func(payload map[string]any) *httptest.ResponseRecorder {
		t.Helper()
		b, _ := json.Marshal(payload)
		req := newRequest(http.MethodPatch, "/api/autopilots/"+created.ID, bytes.NewReader(b))
		req = withURLParam(req, "id", created.ID)
		w := httptest.NewRecorder()
		testHandler.UpdateAutopilot(w, req)
		return w
	}

	// Missing, empty, and whitespace-only pause_reason must be refused with 400.
	for _, tc := range []struct {
		name    string
		payload map[string]any
	}{
		{"missing reason", map[string]any{"status": "paused"}},
		{"empty reason", map[string]any{"status": "paused", "pause_reason": ""}},
		{"whitespace reason", map[string]any{"status": "paused", "pause_reason": "   \t\n "}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := patch(tc.payload)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
			}
		})
	}

	// Valid pause stores pause_reason, paused_by, and paused_at.
	w := patch(map[string]any{"status": "paused", "pause_reason": "  deploying intake  "})
	if w.Code != http.StatusOK {
		t.Fatalf("pause with reason: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	var paused AutopilotResponse
	if err := json.NewDecoder(w.Body).Decode(&paused); err != nil {
		t.Fatalf("decode pause: %v", err)
	}
	if paused.PauseReason == nil || *paused.PauseReason != "deploying intake" {
		t.Fatalf("pause_reason = %v, want %q", paused.PauseReason, "deploying intake")
	}
	if paused.PausedBy == nil || *paused.PausedBy != testUserID {
		t.Fatalf("paused_by = %v, want %q", paused.PausedBy, testUserID)
	}
	if paused.PausedAt == nil || *paused.PausedAt == "" {
		t.Fatal("paused_at missing after pause")
	}

	// GetAutopilot returns paused_by and paused_at.
	getReq := newRequest(http.MethodGet, "/api/autopilots/"+created.ID, nil)
	getReq = withURLParam(getReq, "id", created.ID)
	getW := httptest.NewRecorder()
	testHandler.GetAutopilot(getW, getReq)
	if getW.Code != http.StatusOK {
		t.Fatalf("GetAutopilot: expected 200, got %d: %s", getW.Code, getW.Body.String())
	}
	var detail struct {
		Autopilot AutopilotResponse `json:"autopilot"`
	}
	if err := json.NewDecoder(getW.Body).Decode(&detail); err != nil {
		t.Fatalf("decode get: %v", err)
	}
	if detail.Autopilot.PausedBy == nil || *detail.Autopilot.PausedBy != testUserID {
		t.Fatalf("get paused_by = %v, want %q", detail.Autopilot.PausedBy, testUserID)
	}
	if detail.Autopilot.PausedAt == nil || *detail.Autopilot.PausedAt == "" {
		t.Fatal("get paused_at missing")
	}

	// ListAutopilots returns paused_by and paused_at.
	listReq := newRequest(http.MethodGet, "/api/autopilots", nil)
	listW := httptest.NewRecorder()
	testHandler.ListAutopilots(listW, listReq)
	if listW.Code != http.StatusOK {
		t.Fatalf("ListAutopilots: expected 200, got %d: %s", listW.Code, listW.Body.String())
	}
	var listed struct {
		Autopilots []AutopilotResponse `json:"autopilots"`
	}
	if err := json.NewDecoder(listW.Body).Decode(&listed); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	found := false
	for _, item := range listed.Autopilots {
		if item.ID == created.ID {
			found = true
			if item.PausedBy == nil || *item.PausedBy != testUserID {
				t.Fatalf("list paused_by = %v, want %q", item.PausedBy, testUserID)
			}
			if item.PausedAt == nil || *item.PausedAt == "" {
				t.Fatal("list paused_at missing")
			}
		}
	}
	if !found {
		t.Fatalf("created autopilot %s not found in ListAutopilots", created.ID)
	}

	// Resume clears pause_reason, paused_by, and paused_at.
	resumeW := patch(map[string]any{"status": "active"})
	if resumeW.Code != http.StatusOK {
		t.Fatalf("resume: expected 200, got %d: %s", resumeW.Code, resumeW.Body.String())
	}
	var resumed AutopilotResponse
	if err := json.NewDecoder(resumeW.Body).Decode(&resumed); err != nil {
		t.Fatalf("decode resume: %v", err)
	}
	if resumed.PauseReason != nil || resumed.PausedBy != nil || resumed.PausedAt != nil {
		t.Fatalf("expected pause fields cleared on resume, got reason=%v by=%v at=%v",
			resumed.PauseReason, resumed.PausedBy, resumed.PausedAt)
	}
}
