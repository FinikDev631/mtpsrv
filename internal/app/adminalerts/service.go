package adminalerts

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"telesrv/internal/domain"
)

// Sender delivers a system notice from 777000 (@mtpsrv) to a single user.
type Sender interface {
	SendSystemAlert(ctx context.Context, userID int64, text string)
}

// Config controls who receives 777000 admin alerts and which event categories
// are enabled. Persisted to data/admin_alerts.json and hot-reloaded in memory.
type Config struct {
	Enabled        bool    `json:"enabled"`
	RecipientIDs   []int64 `json:"recipient_ids"`
	OnStartup      bool    `json:"on_startup"`
	OnNewUser      bool    `json:"on_new_user"`
	OnSpamBlock    bool    `json:"on_spamblock"`
	OnServerError  bool    `json:"on_server_error"`
	OnBroadcast    bool    `json:"on_broadcast"`
	OnVerification bool    `json:"on_verification"`
}

// DefaultConfig returns sensible defaults with all operational alerts enabled.
func DefaultConfig(initialIDs []int64) Config {
	ids := sanitizeIDs(initialIDs)
	return Config{
		Enabled:        len(ids) > 0,
		RecipientIDs:   ids,
		OnStartup:      true,
		OnNewUser:      true,
		OnSpamBlock:    true,
		OnServerError:  true,
		OnBroadcast:    true,
		OnVerification: true,
	}
}

// Service delivers asynchronous operational alerts from 777000 (@mtpsrv) to
// configured admin Telegram user IDs.
type Service struct {
	sender     Sender
	configPath string
	queue      chan string

	mu          sync.RWMutex
	cfg         Config
	lastErrSent map[string]time.Time
}

// ParseUserIDs parses a comma- or whitespace-separated list of positive user IDs.
func ParseUserIDs(raw string) []int64 {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n'
	})
	out := make([]int64, 0, len(parts))
	for _, p := range parts {
		id, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64)
		if err != nil {
			continue
		}
		out = append(out, id)
	}
	return sanitizeIDs(out)
}

func sanitizeIDs(ids []int64) []int64 {
	seen := make(map[int64]bool, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 || domain.IsSystemUserID(id) || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// NewService creates a non-blocking admin alert dispatcher backed by
// data/admin_alerts.json (falling back to initialIDs from .env on first boot).
func NewService(sender Sender, initialIDs []int64) *Service {
	cfgPath := filepath.Join("data", "admin_alerts.json")
	cfg := DefaultConfig(initialIDs)
	if raw, err := os.ReadFile(cfgPath); err == nil && len(raw) > 0 {
		var saved Config
		if err := json.Unmarshal(raw, &saved); err == nil {
			saved.RecipientIDs = sanitizeIDs(saved.RecipientIDs)
			cfg = saved
		}
	}
	s := &Service{
		sender:      sender,
		configPath:  cfgPath,
		cfg:         cfg,
		queue:       make(chan string, 128),
		lastErrSent: make(map[string]time.Time),
	}
	if sender != nil {
		go s.worker()
	}
	return s
}

func (s *Service) GetConfig() Config {
	if s == nil {
		return Config{}
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := s.cfg
	cp.RecipientIDs = append([]int64(nil), s.cfg.RecipientIDs...)
	return cp
}

func (s *Service) UpdateConfig(next Config) (Config, error) {
	if s == nil {
		return Config{}, fmt.Errorf("admin alerts service is not configured")
	}
	next.RecipientIDs = sanitizeIDs(next.RecipientIDs)
	s.mu.Lock()
	s.cfg = next
	s.mu.Unlock()

	if s.configPath != "" {
		_ = os.MkdirAll(filepath.Dir(s.configPath), 0o755)
		raw, err := json.MarshalIndent(next, "", "  ")
		if err != nil {
			return next, err
		}
		if err := os.WriteFile(s.configPath, raw, 0o600); err != nil {
			return next, err
		}
	}
	return next, nil
}

func (s *Service) Enabled() bool {
	if s == nil || s.sender == nil {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.Enabled && len(s.cfg.RecipientIDs) > 0
}

func (s *Service) Recipients() []int64 {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]int64(nil), s.cfg.RecipientIDs...)
}

func (s *Service) worker() {
	for text := range s.queue {
		ids := s.Recipients()
		for _, uid := range ids {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			s.sender.SendSystemAlert(ctx, uid, text)
			cancel()
		}
	}
}

func (s *Service) enqueueIf(allowed bool, text string) {
	if !allowed || !s.Enabled() || strings.TrimSpace(text) == "" {
		return
	}
	select {
	case s.queue <- text:
	default:
	}
}

func (s *Service) NotifyStartup(listenAddr string) {
	cfg := s.GetConfig()
	s.enqueueIf(cfg.OnStartup, fmt.Sprintf("🚀 Сервер mtpsrv запущен\nАдрес MTProto: %s\nВремя: %s",
		listenAddr, time.Now().Format("02.01.2006 15:04:05")))
}

func (s *Service) NotifyNewUser(u domain.User) {
	cfg := s.GetConfig()
	if !cfg.OnNewUser {
		return
	}
	name := strings.TrimSpace(u.FirstName + " " + u.LastName)
	if name == "" {
		name = "Без имени"
	}
	uname := "—"
	if strings.TrimSpace(u.Username) != "" {
		uname = "@" + strings.TrimPrefix(strings.TrimSpace(u.Username), "@")
	}
	phone := strings.TrimSpace(u.Phone)
	if phone == "" {
		phone = "—"
	}
	s.enqueueIf(true, fmt.Sprintf("🆕 Новая регистрация на mtpsrv\nИмя: %s\nЮзернейм: %s\nТелефон: %s\nID: %d",
		name, uname, phone, u.ID))
}

func (s *Service) NotifySpamBlock(userID int64, active bool, level int, permanent bool, hours int, actor, reason string) {
	cfg := s.GetConfig()
	if !cfg.OnSpamBlock {
		return
	}
	if !active {
		s.enqueueIf(true, fmt.Sprintf("✅ Спам-блок снят\nПользователь ID: %d\nАдмин: %s", userID, fallbackDash(actor)))
		return
	}
	dur := fmt.Sprintf("%d ч.", hours)
	if permanent {
		dur = "навсегда"
	}
	s.enqueueIf(true, fmt.Sprintf("🚫 Выдан спам-блок (Уровень %d)\nПользователь ID: %d\nСрок: %s\nАдмин: %s\nПричина: %s",
		level, userID, dur, fallbackDash(actor), fallbackDash(reason)))
}

func (s *Service) NotifyBroadcast(preview string, recipientCount int) {
	cfg := s.GetConfig()
	if !cfg.OnBroadcast {
		return
	}
	p := strings.TrimSpace(preview)
	if len(p) > 160 {
		p = p[:160] + "…"
	}
	s.enqueueIf(true, fmt.Sprintf("📢 Запущена системная рассылка\nПолучателей: %d\nТекст: %s", recipientCount, fallbackDash(p)))
}

func (s *Service) NotifyVerification(peerType string, peerID int64, description string) {
	cfg := s.GetConfig()
	if !cfg.OnVerification {
		return
	}
	s.enqueueIf(true, fmt.Sprintf("✅ Выдана верификация\nЦель: %s #%d\nПодпись: %s", peerType, peerID, fallbackDash(description)))
}

func (s *Service) NotifyServerError(line string) {
	cfg := s.GetConfig()
	if !cfg.OnServerError || !s.Enabled() {
		return
	}
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return
	}
	key := trimmed
	if len(key) > 72 {
		key = key[:72]
	}
	now := time.Now()
	s.mu.Lock()
	if prev, ok := s.lastErrSent[key]; ok && now.Sub(prev) < 60*time.Second {
		s.mu.Unlock()
		return
	}
	s.lastErrSent[key] = now
	if len(s.lastErrSent) > 200 {
		for k, ts := range s.lastErrSent {
			if now.Sub(ts) > 5*time.Minute {
				delete(s.lastErrSent, k)
			}
		}
	}
	s.mu.Unlock()

	if len(trimmed) > 500 {
		trimmed = trimmed[:500] + "…"
	}
	s.enqueueIf(true, "🚨 Критическая ошибка mtpsrv\n"+trimmed)
}

func (s *Service) SendTestAlert(ctx context.Context) (int, error) {
	ids := s.Recipients()
	if s == nil || s.sender == nil || len(ids) == 0 {
		return 0, fmt.Errorf("не указаны получатели (ID аккаунтов Telegram) в настройках алертов")
	}
	msg := fmt.Sprintf("🔔 Тестовое уведомление mtpsrv\nАлерты от 777000 работают исправно (%s).",
		time.Now().Format("15:04:05"))
	for _, uid := range ids {
		s.sender.SendSystemAlert(ctx, uid, msg)
	}
	return len(ids), nil
}

func fallbackDash(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return "—"
	}
	return v
}
