package adminalerts

import (
	"context"
	"fmt"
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

// Service delivers asynchronous operational alerts from 777000 (@mtpsrv) to
// configured admin Telegram user IDs (TELESRV_ADMIN_ALERT_USER_IDS).
type Service struct {
	sender   Sender
	adminIDs []int64
	queue    chan string

	mu          sync.Mutex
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
	seen := make(map[int64]bool, len(parts))
	out := make([]int64, 0, len(parts))
	for _, p := range parts {
		id, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64)
		if err != nil || id <= 0 || domain.IsSystemUserID(id) || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// NewService creates a non-blocking admin alert dispatcher. If sender is nil or
// adminIDs is empty, all Notify* methods are safe no-ops.
func NewService(sender Sender, adminIDs []int64) *Service {
	s := &Service{
		sender:      sender,
		adminIDs:    append([]int64(nil), adminIDs...),
		queue:       make(chan string, 128),
		lastErrSent: make(map[string]time.Time),
	}
	if sender != nil && len(s.adminIDs) > 0 {
		go s.worker()
	}
	return s
}

func (s *Service) Enabled() bool {
	return s != nil && s.sender != nil && len(s.adminIDs) > 0
}

func (s *Service) Recipients() []int64 {
	if s == nil {
		return nil
	}
	return append([]int64(nil), s.adminIDs...)
}

func (s *Service) worker() {
	for text := range s.queue {
		for _, uid := range s.adminIDs {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			s.sender.SendSystemAlert(ctx, uid, text)
			cancel()
		}
	}
}

func (s *Service) enqueue(text string) {
	if !s.Enabled() || strings.TrimSpace(text) == "" {
		return
	}
	select {
	case s.queue <- text:
	default:
		// Drop when queue is saturated so alerts never block hot paths.
	}
}

func (s *Service) NotifyStartup(listenAddr string) {
	s.enqueue(fmt.Sprintf("🚀 Сервер mtpsrv запущен\nАдрес MTProto: %s\nВремя: %s",
		listenAddr, time.Now().Format("02.01.2006 15:04:05")))
}

func (s *Service) NotifyNewUser(u domain.User) {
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
	s.enqueue(fmt.Sprintf("🆕 Новая регистрация на mtpsrv\nИмя: %s\nЮзернейм: %s\nТелефон: %s\nID: %d",
		name, uname, phone, u.ID))
}

func (s *Service) NotifySpamBlock(userID int64, active bool, level int, permanent bool, hours int, actor, reason string) {
	if !active {
		s.enqueue(fmt.Sprintf("✅ Спам-блок снят\nПользователь ID: %d\nАдмин: %s", userID, fallbackDash(actor)))
		return
	}
	dur := fmt.Sprintf("%d ч.", hours)
	if permanent {
		dur = "навсегда"
	}
	s.enqueue(fmt.Sprintf("🚫 Выдан спам-блок (Уровень %d)\nПользователь ID: %d\nСрок: %s\nАдмин: %s\nПричина: %s",
		level, userID, dur, fallbackDash(actor), fallbackDash(reason)))
}

func (s *Service) NotifyServerError(line string) {
	if !s.Enabled() {
		return
	}
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return
	}
	// Rate-limit identical error prefixes to once per 60 seconds.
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
	s.enqueue("🚨 Критическая ошибка mtpsrv\n" + trimmed)
}

func (s *Service) SendTestAlert(ctx context.Context) (int, error) {
	if !s.Enabled() {
		return 0, fmt.Errorf("TELESRV_ADMIN_ALERT_USER_IDS не задан в .env")
	}
	msg := fmt.Sprintf("🔔 Тестовое уведомление mtpsrv\nАлерты от 777000 работают исправно (%s).",
		time.Now().Format("15:04:05"))
	for _, uid := range s.adminIDs {
		s.sender.SendSystemAlert(ctx, uid, msg)
	}
	return len(s.adminIDs), nil
}

func fallbackDash(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return "—"
	}
	return v
}
