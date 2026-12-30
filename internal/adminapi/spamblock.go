package adminapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"telesrv/internal/app/spamblock"
)

type SpamBlockAdmin interface {
	Get(ctx context.Context, userID int64) (spamblock.SpamBlock, bool, error)
	Set(ctx context.Context, userID int64, active bool, level int, permanent bool, until *time.Time, reason, actor string) (spamblock.SpamBlock, error)
	ListActive(ctx context.Context, limit int) ([]spamblock.SpamBlock, error)
}

type setSpamBlockRequest struct {
	UserID    int64      `json:"user_id"`
	Active    bool       `json:"active"`
	Level     int        `json:"level"`
	Permanent bool       `json:"permanent"`
	Hours     int        `json:"hours"`
	UntilAt   *time.Time `json:"until_at"`
	Reason    string     `json:"reason"`
	Actor     string     `json:"actor"`
}

func (s *Server) handleListSpamBlocks(w http.ResponseWriter, r *http.Request) {
	if s.spamBlock == nil {
		writeJSON(w, http.StatusOK, map[string]any{"rows": []spamblock.SpamBlock{}})
		return
	}
	limit := 100
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	rows, err := s.spamBlock.ListActive(r.Context(), limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if rows == nil {
		rows = []spamblock.SpamBlock{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows})
}

func (s *Server) handleGetSpamBlock(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("id")), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid user_id")
		return
	}
	if s.spamBlock == nil {
		writeJSON(w, http.StatusOK, map[string]any{"found": false, "spamblock": nil})
		return
	}
	sb, found, err := s.spamBlock.Get(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"found": found, "spamblock": sb})
}

func (s *Server) handleSetSpamBlock(w http.ResponseWriter, r *http.Request) {
	if s.spamBlock == nil {
		writeError(w, http.StatusServiceUnavailable, "spamblock service is not configured")
		return
	}
	var req setSpamBlockRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json: "+err.Error())
		return
	}
	if req.UserID <= 0 {
		writeError(w, http.StatusBadRequest, "invalid user_id")
		return
	}
	until := req.UntilAt
	if req.Active && !req.Permanent && until == nil {
		hours := req.Hours
		if hours <= 0 {
			hours = 24
		}
		t := time.Now().UTC().Add(time.Duration(hours) * time.Hour)
		until = &t
	}
	sb, err := s.spamBlock.Set(r.Context(), req.UserID, req.Active, req.Level, req.Permanent, until, req.Reason, req.Actor)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.adminAlerts != nil {
		s.adminAlerts.NotifySpamBlock(req.UserID, req.Active, sb.Level, req.Permanent, req.Hours, req.Actor, req.Reason)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "applied",
		"message":   "spamblock updated",
		"spamblock": sb,
	})
}
