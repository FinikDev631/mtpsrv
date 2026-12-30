package adminapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"telesrv/internal/app/adminalerts"
	"telesrv/internal/domain"
	"telesrv/internal/logbuf"
)

// CustomBadgeUploader stores an uploaded .svg or .tgs verification badge.
type CustomBadgeUploader interface {
	UploadCustomBadge(ctx context.Context, name, fileName string, raw []byte, textColor bool) (domain.Document, error)
}

// CustomBadgeRegistrar provisions an icon + auto-verifier bot for an uploaded badge.
type CustomBadgeRegistrar interface {
	RegisterCustomBadgeVerifier(ctx context.Context, docID int64, name, company, defaultDesc string) (int64, error)
}

// AdminAlertsDispatcher delivers operational alerts from 777000 to configured admins.
type AdminAlertsDispatcher interface {
	GetConfig() adminalerts.Config
	UpdateConfig(cfg adminalerts.Config) (adminalerts.Config, error)
	NotifySpamBlock(userID int64, active bool, level int, permanent bool, hours int, actor, reason string)
	NotifyBroadcast(preview string, recipientCount int)
	NotifyVerification(peerType string, peerID int64, description string)
	SendTestAlert(ctx context.Context) (int, error)
}

type uploadBadgeRequest struct {
	Name               string `json:"name"`
	CompanyName        string `json:"company_name"`
	DefaultDescription string `json:"default_description"`
	TextColor          *bool  `json:"text_color"`
	FileName           string `json:"file_name"`
	FileBase64         string `json:"file_base64"`
}

func (s *Server) handleUploadCustomBadge(w http.ResponseWriter, r *http.Request) {
	if s.badgeUploader == nil || s.badgeRegistrar == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "custom badge uploader is not configured"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	var req uploadBadgeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json: " + err.Error()})
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "badge name is required"})
		return
	}
	rawStr := strings.TrimSpace(req.FileBase64)
	if idx := strings.Index(rawStr, ","); idx >= 0 && strings.HasPrefix(rawStr, "data:") {
		rawStr = rawStr[idx+1:]
	}
	rawBytes, err := base64.StdEncoding.DecodeString(rawStr)
	if err != nil || len(rawBytes) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid base64 file payload"})
		return
	}
	textColor := true
	if req.TextColor != nil {
		textColor = *req.TextColor
	}

	doc, err := s.badgeUploader.UploadCustomBadge(r.Context(), req.Name, req.FileName, rawBytes, textColor)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	company := strings.TrimSpace(req.CompanyName)
	if company == "" {
		company = req.Name
	}
	desc := strings.TrimSpace(req.DefaultDescription)
	if desc == "" {
		desc = "Верифицировано организацией «" + company + "»."
	}
	botID, err := s.badgeRegistrar.RegisterCustomBadgeVerifier(r.Context(), doc.ID, req.Name, company, desc)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":              "completed",
		"document_id":         strconv.FormatInt(doc.ID, 10),
		"bot_id":              strconv.FormatInt(botID, 10),
		"name":                req.Name,
		"company_name":        company,
		"default_description": desc,
		"text_color":          textColor,
		"size":                doc.Size,
	})
}

func (s *Server) handleDeleteCustomBadge(w http.ResponseWriter, r *http.Request) {
	deleter, ok := s.badgeRegistrar.(interface {
		DeleteCustomBadgeVerifier(ctx context.Context, botID int64) error
	})
	if !ok || deleter == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "custom badge deletion is not configured"})
		return
	}
	var req struct {
		BotID string `json:"bot_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json: " + err.Error()})
		return
	}
	botID, err := strconv.ParseInt(strings.TrimSpace(req.BotID), 10, 64)
	if err != nil || botID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid bot_id"})
		return
	}
	if err := deleter.DeleteCustomBadgeVerifier(r.Context(), botID); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "deleted", "bot_id": strconv.FormatInt(botID, 10)})
}

func (s *Server) handleServerLogs(w http.ResponseWriter, r *http.Request) {
	since, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("since")), 10, 64)
	limit, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("limit")))
	entries, lastID := logbuf.Default.Entries(since, limit)
	writeJSON(w, http.StatusOK, map[string]any{
		"online":  true,
		"last_id": lastID,
		"entries": entries,
	})
}

func (s *Server) handleSendTestAlert(w http.ResponseWriter, r *http.Request) {
	if s.adminAlerts == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "admin alerts service is not configured"})
		return
	}
	count, err := s.adminAlerts.SendTestAlert(r.Context())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":     "sent",
		"recipients": count,
	})
}

func (s *Server) handleGetAlertsConfig(w http.ResponseWriter, r *http.Request) {
	if s.adminAlerts == nil {
		writeJSON(w, http.StatusOK, adminalerts.Config{})
		return
	}
	writeJSON(w, http.StatusOK, s.adminAlerts.GetConfig())
}

func (s *Server) handleUpdateAlertsConfig(w http.ResponseWriter, r *http.Request) {
	if s.adminAlerts == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "admin alerts service is not configured"})
		return
	}
	var cfg adminalerts.Config
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&cfg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json: " + err.Error()})
		return
	}
	saved, err := s.adminAlerts.UpdateConfig(cfg)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, saved)
}
