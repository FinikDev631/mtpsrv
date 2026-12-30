package bots

import (
	"context"
	"fmt"
	"strings"
	"time"

	"telesrv/internal/app/spamblock"
	"telesrv/internal/domain"
)

const spamBotCallbackPrefix = "sb:"

type spamBlockReader interface {
	Get(ctx context.Context, userID int64) (spamblock.SpamBlock, bool, error)
}

// WithSpamBlockService wires the Telegram-style @SpamBot status provider.
func WithSpamBlockService(sb spamBlockReader) Option {
	return func(s *Service) {
		s.spamBlock = sb
	}
}

// SendSystemAlert sends an operational alert message from 777000 (@mtpsrv)
// directly to a target admin user with real-time client delivery.
func (s *Service) SendSystemAlert(ctx context.Context, userID int64, text string) {
	if s == nil || userID <= 0 || strings.TrimSpace(text) == "" {
		return
	}
	s.sendServiceBotReply(ctx, domain.OfficialSystemUserID, userID, botReply{Text: text})
}

func (s *Service) respondAsSpamBot(userID int64, body string) {
	mu := s.serviceBotReplyLock(domain.SpamBotUserID, userID)
	mu.Lock()
	defer mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	reply := s.buildSpamBotReply(ctx, userID, body)
	s.sendServiceBotReply(ctx, domain.SpamBotUserID, userID, reply)
}

func (s *Service) onSpamBotCallback(ctx context.Context, query domain.BotCallbackQuery) (domain.BotCallbackAnswer, bool, error) {
	raw := string(query.Data)
	if !strings.HasPrefix(raw, spamBotCallbackPrefix) {
		return domain.BotCallbackAnswer{}, true, nil
	}
	action := strings.TrimPrefix(raw, spamBotCallbackPrefix)
	go func() {
		mu := s.serviceBotReplyLock(domain.SpamBotUserID, query.UserID)
		mu.Lock()
		defer mu.Unlock()
		c, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		reply := s.buildSpamBotReply(c, query.UserID, action)
		s.sendServiceBotReply(c, domain.SpamBotUserID, query.UserID, reply)
	}()
	return domain.BotCallbackAnswer{Message: "Обновлено"}, true, nil
}

func (s *Service) buildSpamBotReply(ctx context.Context, userID int64, input string) botReply {
	ru := s.botFatherLang(userID) != "en"
	if strings.TrimSpace(input) == "details" {
		if ru {
			return botReply{
				Text: "ℹ️ Как работает спам-блок в mtpsrv:\n\n" +
					"• Пока действует ограничение, аккаунт не может первым писать незнакомым пользователям (не взаимным контактам) и отправлять сообщения в публичные группы/каналы.\n" +
					"• Вы всегда можете отвечать тем, кто написал Вам первым, общаться со взаимными контактами и писать в Избранное.\n" +
					"• Временный спам-блок снимается автоматически по истечении срока, либо досрочно администратором.",
			}
		}
		return botReply{
			Text: "ℹ️ How SpamBlock works on mtpsrv:\n\n" +
				"• While restricted, you cannot initiate chats with non-contacts or post in public groups you do not administer.\n" +
				"• You can still reply to people who message you first, chat with mutual contacts, and use Saved Messages.\n" +
				"• Temporary restrictions expire automatically or can be lifted by an administrator.",
		}
	}

	var sb spamblock.SpamBlock
	var found bool
	if s.spamBlock != nil {
		sb, found, _ = s.spamBlock.Get(ctx, userID)
	}
	now := s.now().UTC()
	active := found && sb.EffectiveActive(now)

	var text string
	if !active {
		if ru {
			text = "✅ Здравствуйте! Ваш аккаунт свободен от каких-либо ограничений.\n\nВы можете свободно писать любым пользователям и общаться в публичных группах."
		} else {
			text = "✅ Good news, no limits are currently applied to your account. You're free as a bird!"
		}
	} else {
		lvl := sb.Level
		if lvl < 1 || lvl > 3 {
			lvl = 2
		}
		lvlLabelRu := map[int]string{
			1: "Уровень 1 (Мягкий — запрещены первые сообщения незнакомцам)",
			2: "Уровень 2 (Стандартный — запрещены незнакомцы и публичные группы)",
			3: "Уровень 3 (Строгий — запрещены все чаты и группы, кроме Избранного и @SpamBot)",
		}[lvl]
		lvlLabelEn := map[int]string{
			1: "Level 1 (Soft — non-contact DMs blocked)",
			2: "Level 2 (Standard — non-contact DMs & public groups blocked)",
			3: "Level 3 (Strict — all chats & groups blocked except Saved Messages & @SpamBot)",
		}[lvl]
		reasonLine := ""
		if sb.Reason != "" {
			if ru {
				reasonLine = fmt.Sprintf("\nПричина: %s", sb.Reason)
			} else {
				reasonLine = fmt.Sprintf("\nReason: %s", sb.Reason)
			}
		}
		if sb.Permanent {
			if ru {
				text = fmt.Sprintf("⚠️ На Ваш аккаунт наложено бессрочное ограничение (вечный спам-блок).\nСтепень: %s%s", lvlLabelRu, reasonLine)
			} else {
				text = fmt.Sprintf("⚠️ Your account has a permanent SpamBlock.\nTier: %s%s", lvlLabelEn, reasonLine)
			}
		} else {
			untilStr := ""
			if sb.UntilAt != nil {
				untilStr = sb.UntilAt.UTC().Format("02.01.2006 15:04 UTC")
			}
			if ru {
				text = fmt.Sprintf("⚠️ Ваш аккаунт временно ограничен до %s.\nСтепень: %s%s", untilStr, lvlLabelRu, reasonLine)
			} else {
				text = fmt.Sprintf("⚠️ Your account is temporarily limited until %s.\nTier: %s%s", untilStr, lvlLabelEn, reasonLine)
			}
		}
	}

	btnRefresh := "🔄 Проверить статус"
	btnDetails := "ℹ️ Подробнее"
	if !ru {
		btnRefresh = "🔄 Check status"
		btnDetails = "ℹ️ More details"
	}
	return botReply{
		Text: text,
		ReplyMarkup: &domain.MessageReplyMarkup{
			Type: domain.MessageReplyMarkupInline,
			Inline: [][]domain.MarkupButton{
				{
					{Type: domain.MarkupButtonCallback, Text: btnRefresh, Data: []byte(spamBotCallbackPrefix + "refresh")},
					{Type: domain.MarkupButtonCallback, Text: btnDetails, Data: []byte(spamBotCallbackPrefix + "details")},
				},
			},
		},
	}
}
