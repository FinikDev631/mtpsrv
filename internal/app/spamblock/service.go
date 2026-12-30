package spamblock

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"telesrv/internal/domain"
)

// SpamBlock represents a Telegram-style spam restriction on a user account.
// Unlike full account freeze/ban, a spamblocked user can still log in, read all
// chats, reply to users who messaged them first, message mutual contacts, and
// talk to @SpamBot — but initiating DMs to non-contacts or posting in public
// groups returns 400 PEER_FLOOD.
type SpamBlock struct {
	UserID    int64      `json:"user_id"`
	Username  string     `json:"username,omitempty"`
	FirstName string     `json:"first_name,omitempty"`
	LastName  string     `json:"last_name,omitempty"`
	Phone     string     `json:"phone,omitempty"`
	Active    bool       `json:"active"`
	Level     int        `json:"level"` // 1 = Soft (strangers only), 2 = Standard (strangers + public groups), 3 = Strict (all except Saved & @SpamBot)
	Permanent bool       `json:"permanent"`
	UntilAt   *time.Time `json:"until_at,omitempty"`
	Reason    string     `json:"reason"`
	Actor     string     `json:"actor"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// EffectiveActive reports whether the restriction is currently enforced at now.
func (s SpamBlock) EffectiveActive(now time.Time) bool {
	if !s.Active {
		return false
	}
	if s.Permanent {
		return true
	}
	if s.UntilAt == nil {
		return false
	}
	return now.Before(*s.UntilAt)
}

// Service manages Telegram-style spamblocks backed by PostgreSQL.
type Service struct {
	pool *pgxpool.Pool
	now  func() time.Time
}

// NewService creates a SpamBlock service over pool.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, now: time.Now}
}

// EnsureSchema creates the user_spam_blocks table and ensures @SpamBot exists
// in the users table, plus relaxes account_rating CHECK constraints so negative
// Telegram rating levels can be stored.
func (s *Service) EnsureSchema(ctx context.Context) error {
	if s == nil || s.pool == nil {
		return nil
	}
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS user_spam_blocks (
			user_id    BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
			active     BOOLEAN NOT NULL DEFAULT true,
			level      INTEGER NOT NULL DEFAULT 2,
			permanent  BOOLEAN NOT NULL DEFAULT false,
			until_at   TIMESTAMPTZ,
			reason     TEXT NOT NULL DEFAULT '',
			actor      TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`ALTER TABLE user_spam_blocks ADD COLUMN IF NOT EXISTS level INTEGER NOT NULL DEFAULT 2`,
		`CREATE INDEX IF NOT EXISTS user_spam_blocks_active_idx ON user_spam_blocks (active, updated_at DESC)`,
		// Allow rich media & inline buttons on system 777000 broadcasts.
		`ALTER TABLE broadcasts ADD COLUMN IF NOT EXISTS media_json JSONB NOT NULL DEFAULT '{}'::jsonb`,
		`ALTER TABLE broadcasts ADD COLUMN IF NOT EXISTS reply_markup_json JSONB NOT NULL DEFAULT '{}'::jsonb`,
		// Ensure built-in @SpamBot (ID 178220800 — exact Telegram @SpamBot ID) exists.
		fmt.Sprintf(`INSERT INTO users (id, access_hash, first_name, last_name, username, phone, is_bot, verified, created_at, updated_at)
			VALUES (%d, %d, 'Spam Info Bot', '', 'spambot', '', true, true, NOW(), NOW())
			ON CONFLICT (id) DO UPDATE SET
				first_name = 'Spam Info Bot',
				username = 'spambot',
				is_bot = true,
				verified = true,
				updated_at = NOW()`, domain.SpamBotUserID, domain.SpamBotAccessHash),
		// Allow negative rating levels (-1, -2, ...) just like original Telegram.
		`ALTER TABLE account_rating DROP CONSTRAINT IF EXISTS account_rating_level_check`,
		`ALTER TABLE account_rating DROP CONSTRAINT IF EXISTS account_rating_current_level_stars_check`,
		`ALTER TABLE account_rating DROP CONSTRAINT IF EXISTS account_rating_next_level_stars_check`,
		`ALTER TABLE account_rating DROP CONSTRAINT IF EXISTS account_rating_check`,
		// Auto-seed built-in Major / Hold verifier bots so admin never has to bind or pick a verifier manually.
		`INSERT INTO users (id, access_hash, first_name, last_name, username, phone, is_bot, verified, created_at, updated_at) VALUES
			(1250000031, 7111000000000007701, 'Major Verification', '', 'majorverifybot', '', true, true, NOW(), NOW()),
			(1250000032, 7111000000000007702, 'Hold Verification', '', 'holdverifybot', '', true, true, NOW(), NOW())
		ON CONFLICT (id) DO NOTHING`,
		`INSERT INTO bots (bot_user_id, owner_user_id, token_secret, description, created_at, updated_at) VALUES
			(1250000031, 777000, 'mtpsrv_builtin_major_verifier_token_7701', 'Built-in Major badge verifier', NOW(), NOW()),
			(1250000032, 777000, 'mtpsrv_builtin_hold_verifier_token_7702', 'Built-in Hold badge verifier', NOW(), NOW())
		ON CONFLICT (bot_user_id) DO NOTHING`,
		`INSERT INTO verification_icons (document_id, owner_bot_id, name, active, created_at, updated_at) VALUES
			(920000000000007721, 0, 'Major', true, NOW(), NOW()),
			(920000000000007722, 0, 'Hold', true, NOW(), NOW())
		ON CONFLICT (document_id) DO UPDATE SET name = EXCLUDED.name, active = true, updated_at = NOW()`,
		`INSERT INTO bot_verifier_settings (bot_id, icon_document_id, company_name, default_description, can_modify_custom_description, enabled, granted_by, grant_reason, created_at, updated_at, version) VALUES
			(1250000031, 920000000000007721, 'Major', 'Верифицировано организацией «Major».', true, true, 'system', 'builtin mtpsrv badge', NOW(), NOW(), 1),
			(1250000032, 920000000000007722, 'Hold', 'Верифицировано организацией «Hold».', true, true, 'system', 'builtin mtpsrv badge', NOW(), NOW(), 1)
		ON CONFLICT (bot_id) DO UPDATE SET
			icon_document_id = EXCLUDED.icon_document_id,
			enabled = true,
			can_modify_custom_description = true,
			updated_at = NOW()`,
		// Migrate any already-granted built-in badges onto the 2 clean adaptive Major & Hold IDs and remove obsolete duplicate verifiers/icons.
		`UPDATE custom_verifications SET verifier_bot_id = 1250000031, icon_document_id = 920000000000007721, version = version + 1, updated_at = NOW() WHERE icon_document_id IN (920000000000007701, 920000000000007703, 920000000000007711, 920000000000007713, 920000000000007723)`,
		`UPDATE custom_verifications SET verifier_bot_id = 1250000032, icon_document_id = 920000000000007722, version = version + 1, updated_at = NOW() WHERE icon_document_id IN (920000000000007702, 920000000000007704, 920000000000007712, 920000000000007714)`,
		`DELETE FROM bot_verifier_settings WHERE bot_id IN (1250000033, 1250000034)`,
		`DELETE FROM verification_icons WHERE document_id IN (920000000000007701, 920000000000007702, 920000000000007703, 920000000000007704, 920000000000007711, 920000000000007712, 920000000000007713, 920000000000007714, 920000000000007723)`,
	}
	for _, stmt := range stmts {
		if _, err := s.pool.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("ensure mtpsrv schema: %w", err)
		}
	}
	return nil
}

// RegisterCustomBadgeVerifier inserts a newly uploaded verification icon and
// auto-provisions a dedicated enabled verifier bot for it so admins can grant
// custom uploaded badges in 1 click without manual bot binding.
func (s *Service) RegisterCustomBadgeVerifier(ctx context.Context, docID int64, name, company, defaultDesc string) (int64, error) {
	if s == nil || s.pool == nil {
		return 0, errors.New("database is not configured")
	}
	if docID <= 0 {
		return 0, errors.New("invalid document_id")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Custom Badge"
	}
	company = strings.TrimSpace(company)
	if company == "" {
		company = name
	}
	defaultDesc = strings.TrimSpace(defaultDesc)
	if defaultDesc == "" {
		defaultDesc = fmt.Sprintf("Верифицировано организацией «%s».", company)
	}

	var maxBotID int64
	if err := s.pool.QueryRow(ctx, `SELECT COALESCE(MAX(id), 1250000100) FROM users WHERE id BETWEEN 1250000100 AND 1250099999`).Scan(&maxBotID); err != nil {
		return 0, fmt.Errorf("allocate verifier bot id: %w", err)
	}
	botID := maxBotID + 1
	accessHash := int64(7111000000000000000) + botID
	username := fmt.Sprintf("badge_%d_bot", botID%1000000)
	token := fmt.Sprintf("mtpsrv_custom_badge_verifier_%d", botID)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO users (id, access_hash, first_name, last_name, username, phone, is_bot, verified, created_at, updated_at)
		VALUES ($1, $2, $3, '', $4, '', true, true, NOW(), NOW())
		ON CONFLICT (id) DO NOTHING`,
		botID, accessHash, company+" Verification", username); err != nil {
		return 0, fmt.Errorf("create verifier bot user: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO bots (bot_user_id, owner_user_id, token_secret, description, created_at, updated_at)
		VALUES ($1, 777000, $2, $3, NOW(), NOW())
		ON CONFLICT (bot_user_id) DO NOTHING`,
		botID, token, "Custom badge verifier: "+name); err != nil {
		return 0, fmt.Errorf("create verifier bot record: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO verification_icons (document_id, owner_bot_id, name, active, created_at, updated_at)
		VALUES ($1, 0, $2, true, NOW(), NOW())
		ON CONFLICT (document_id) DO UPDATE SET name = EXCLUDED.name, active = true, updated_at = NOW()`,
		docID, name); err != nil {
		return 0, fmt.Errorf("register verification icon: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO bot_verifier_settings (bot_id, icon_document_id, company_name, default_description, can_modify_custom_description, enabled, granted_by, grant_reason, created_at, updated_at, version)
		VALUES ($1, $2, $3, $4, true, true, 'admin', 'custom uploaded badge', NOW(), NOW(), 1)
		ON CONFLICT (bot_id) DO UPDATE SET
			icon_document_id = EXCLUDED.icon_document_id,
			company_name = EXCLUDED.company_name,
			default_description = EXCLUDED.default_description,
			enabled = true,
			can_modify_custom_description = true,
			updated_at = NOW()`,
		botID, docID, company, defaultDesc); err != nil {
		return 0, fmt.Errorf("register bot verifier settings: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return botID, nil
}

// DeleteCustomBadgeVerifier removes a user-uploaded custom badge verifier
// (1250000100..1250099999) along with its active marks and icon registration.
// Built-in Major/Hold verifiers are protected and cannot be deleted.
func (s *Service) DeleteCustomBadgeVerifier(ctx context.Context, botID int64) error {
	if s == nil || s.pool == nil {
		return errors.New("database is not configured")
	}
	if botID < 1250000100 || botID > 1250099999 {
		return errors.New("встроенные метки Major / Hold нельзя удалить")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var docID int64
	_ = tx.QueryRow(ctx, `SELECT icon_document_id FROM bot_verifier_settings WHERE bot_id = $1`, botID).Scan(&docID)

	if _, err := tx.Exec(ctx, `DELETE FROM custom_verifications WHERE bot_id = $1`, botID); err != nil {
		return fmt.Errorf("delete custom verifications: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM bot_verifier_settings WHERE bot_id = $1`, botID); err != nil {
		return fmt.Errorf("delete bot verifier settings: %w", err)
	}
	if docID > 0 {
		_, _ = tx.Exec(ctx, `DELETE FROM verification_icons WHERE document_id = $1`, docID)
	}
	_, _ = tx.Exec(ctx, `DELETE FROM bots WHERE bot_user_id = $1`, botID)
	_, _ = tx.Exec(ctx, `DELETE FROM users WHERE id = $1 AND is_bot = true`, botID)
	return tx.Commit(ctx)
}

// Get returns the stored SpamBlock state for userID. Expired temporary blocks
// are returned with Active=false.
func (s *Service) Get(ctx context.Context, userID int64) (SpamBlock, bool, error) {
	if s == nil || s.pool == nil || userID <= 0 {
		return SpamBlock{}, false, nil
	}
	var out SpamBlock
	var until pgtype.Timestamptz
	err := s.pool.QueryRow(ctx, `
		SELECT sb.user_id, COALESCE(u.username,''), COALESCE(u.first_name,''), COALESCE(u.last_name,''), COALESCE(u.phone,''),
		       sb.active, COALESCE(sb.level, 2), sb.permanent, sb.until_at, sb.reason, sb.actor, sb.created_at, sb.updated_at
		FROM user_spam_blocks sb
		LEFT JOIN users u ON u.id = sb.user_id
		WHERE sb.user_id = $1`, userID).Scan(
		&out.UserID, &out.Username, &out.FirstName, &out.LastName, &out.Phone,
		&out.Active, &out.Level, &out.Permanent, &until, &out.Reason, &out.Actor, &out.CreatedAt, &out.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return SpamBlock{}, false, nil
	}
	if err != nil {
		return SpamBlock{}, false, err
	}
	if until.Valid {
		t := until.Time.UTC()
		out.UntilAt = &t
	}
	now := s.now().UTC()
	if !out.EffectiveActive(now) {
		out.Active = false
	}
	return out, true, nil
}

// IsSpamBlocked implements rpc.SpamBlockService.
func (s *Service) IsSpamBlocked(ctx context.Context, userID int64) (bool, error) {
	lvl, err := s.SpamBlockLevel(ctx, userID)
	return lvl > 0, err
}

// SpamBlockLevel returns 0 if unrestricted, or 1/2/3 for an active spamblock.
func (s *Service) SpamBlockLevel(ctx context.Context, userID int64) (int, error) {
	sb, found, err := s.Get(ctx, userID)
	if err != nil || !found {
		return 0, err
	}
	if !sb.EffectiveActive(s.now().UTC()) {
		return 0, nil
	}
	if sb.Level < 1 || sb.Level > 3 {
		return 2, nil
	}
	return sb.Level, nil
}

// Set applies or lifts a Telegram-style spamblock (level 1, 2, or 3) on userID.
func (s *Service) Set(ctx context.Context, userID int64, active bool, level int, permanent bool, until *time.Time, reason, actor string) (SpamBlock, error) {
	if s == nil || s.pool == nil {
		return SpamBlock{}, fmt.Errorf("spamblock service is not configured")
	}
	if userID <= 0 || domain.IsSystemUserID(userID) {
		return SpamBlock{}, fmt.Errorf("invalid target user_id %d", userID)
	}
	if level < 1 || level > 3 {
		level = 2
	}
	reason = strings.TrimSpace(reason)
	actor = strings.TrimSpace(actor)
	if actor == "" {
		actor = "admin"
	}
	now := s.now().UTC()
	var untilArg any
	if active && !permanent {
		if until == nil || !until.After(now) {
			t := now.Add(24 * time.Hour)
			until = &t
		}
		untilArg = until.UTC()
	}
	if !active {
		permanent = false
		untilArg = nil
	}
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO user_spam_blocks (user_id, active, level, permanent, until_at, reason, actor, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
		ON CONFLICT (user_id) DO UPDATE SET
			active = EXCLUDED.active,
			level = EXCLUDED.level,
			permanent = EXCLUDED.permanent,
			until_at = EXCLUDED.until_at,
			reason = EXCLUDED.reason,
			actor = EXCLUDED.actor,
			updated_at = EXCLUDED.updated_at`,
		userID, active, level, permanent, untilArg, reason, actor, now,
	); err != nil {
		return SpamBlock{}, fmt.Errorf("set spamblock: %w", err)
	}
	sb, _, err := s.Get(ctx, userID)
	return sb, err
}

// ListActive returns all currently effective spamblocks, newest first.
func (s *Service) ListActive(ctx context.Context, limit int) ([]SpamBlock, error) {
	if s == nil || s.pool == nil {
		return nil, nil
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT sb.user_id, COALESCE(u.username,''), COALESCE(u.first_name,''), COALESCE(u.last_name,''), COALESCE(u.phone,''),
		       sb.active, COALESCE(sb.level, 2), sb.permanent, sb.until_at, sb.reason, sb.actor, sb.created_at, sb.updated_at
		FROM user_spam_blocks sb
		LEFT JOIN users u ON u.id = sb.user_id
		WHERE sb.active = true AND (sb.permanent = true OR sb.until_at > NOW())
		ORDER BY sb.updated_at DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SpamBlock, 0, 16)
	for rows.Next() {
		var item SpamBlock
		var until pgtype.Timestamptz
		if err := rows.Scan(
			&item.UserID, &item.Username, &item.FirstName, &item.LastName, &item.Phone,
			&item.Active, &item.Level, &item.Permanent, &until, &item.Reason, &item.Actor, &item.CreatedAt, &item.UpdatedAt,
		); err != nil {
			return nil, err
		}
		if until.Valid {
			t := until.Time.UTC()
			item.UntilAt = &t
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
