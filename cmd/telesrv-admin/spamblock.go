package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
)

func (s *server) handleListSpamBlocksAPI(w http.ResponseWriter, r *http.Request) {
	url := s.cfg.AdminAPIURL + "/v1/accounts/spamblock/list"
	if limit := strings.TrimSpace(r.URL.Query().Get("limit")); limit != "" {
		url += "?limit=" + limit
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, url, nil)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	req.Header.Set("Authorization", "Bearer "+s.cfg.AdminAPIToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, err.Error())
		return
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(raw)
}

func (s *server) handleGetAccountSpamBlockAPI(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("id")), 10, 64)
	if err != nil || id <= 0 {
		writeAPIError(w, http.StatusBadRequest, "invalid user id")
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, s.cfg.AdminAPIURL+"/v1/accounts/"+strconv.FormatInt(id, 10)+"/spamblock", nil)
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	req.Header.Set("Authorization", "Bearer "+s.cfg.AdminAPIToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, err.Error())
		return
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(raw)
}

type setSpamBlockAPIRequest struct {
	UserID    int64  `json:"user_id"`
	Active    bool   `json:"active"`
	Level     int    `json:"level"`
	Permanent bool   `json:"permanent"`
	Hours     int    `json:"hours"`
	Reason    string `json:"reason"`
}

func (s *server) handleSetSpamBlockAPI(w http.ResponseWriter, r *http.Request) {
	var body setSpamBlockAPIRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid json: "+err.Error())
		return
	}
	if body.UserID <= 0 {
		writeAPIError(w, http.StatusBadRequest, "invalid user_id")
		return
	}
	meta := s.commandMetaFromAPI(r, "", body.Reason, true, "set-spamblock")
	actor := meta.Actor
	if strings.TrimSpace(actor) == "" {
		actor = "admin"
	}
	payload := map[string]any{
		"user_id":   body.UserID,
		"active":    body.Active,
		"level":     body.Level,
		"permanent": body.Permanent,
		"hours":     body.Hours,
		"reason":    strings.TrimSpace(body.Reason),
		"actor":     actor,
	}
	rawBody, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, s.cfg.AdminAPIURL+"/v1/accounts/spamblock/set", bytes.NewReader(rawBody))
	if err != nil {
		writeAPIError(w, http.StatusInternalServerError, err.Error())
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.cfg.AdminAPIToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		writeAPIError(w, http.StatusBadGateway, err.Error())
		return
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(out)
}
