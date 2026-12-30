package bots

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"telesrv/internal/domain"
)

const (
	botFatherCallbackPrefix       = "bf:"
	botFatherCmdWithdraw          = "withdraw"
	botFatherStepWithdrawAmount   = "withdraw_amount"
	botFatherStepWithdrawConfirm  = "withdraw_confirm"
	botFatherDraftWithdrawAmount  = "withdraw_amount"
)

// botStarsWithdrawer lets BotFather inspect a bot's Stars revenue wallet and
// withdraw Stars straight into the bot owner's personal Stars balance.
type botStarsWithdrawer interface {
	BotStarsBalance(ctx context.Context, botUserID int64) (int64, error)
	WithdrawBotStarsToOwner(ctx context.Context, botUserID, ownerUserID, amount int64, invoiceKey string, date int) (botBalanceAfter int64, ownerBalanceAfter int64, err error)
}

// WithBotStarsWithdrawer injects the bot Stars wallet balance & withdrawal surface.
func WithBotStarsWithdrawer(w botStarsWithdrawer) Option {
	return func(s *Service) {
		s.botStars = w
	}
}

func (s *Service) botFatherLang(userID int64) string {
	if s == nil {
		return "en"
	}
	s.bfLangMu.RLock()
	lang := s.bfLangs[userID]
	s.bfLangMu.RUnlock()
	if lang == "" {
		return "en"
	}
	return lang
}

func (s *Service) setBotFatherLang(userID int64, lang string) {
	if s == nil || userID <= 0 {
		return
	}
	if lang != "en" {
		lang = "ru"
	}
	s.bfLangMu.Lock()
	if s.bfLangs == nil {
		s.bfLangs = make(map[int64]string)
	}
	s.bfLangs[userID] = lang
	s.bfLangMu.Unlock()
}

func (s *Service) botFatherStartReply(userID int64) botReply {
	lang := s.botFatherLang(userID)
	if lang == "ru" {
		return botReply{
			Text: "🤖 Добро пожаловать в BotFather (mtpsrv)!\n\n" +
				"Выберите язык интерфейса или нужное действие кнопками ниже:\n\n" +
				"/newbot — создать нового бота\n" +
				"/mybots — управление вашими ботами (удобное меню)\n" +
				"/withdraw — вывести ⭐ Звёзды с бота на ваш аккаунт\n" +
				"/token — получить токен Bot API\n" +
				"/setcommands — настроить команды бота\n" +
				"/help — полный список команд",
			ReplyMarkup: &domain.MessageReplyMarkup{
				Type: domain.MessageReplyMarkupInline,
				Inline: [][]domain.MarkupButton{
					{
						{Type: domain.MarkupButtonCallback, Text: "🇷🇺 Русский ✓", Data: []byte(botFatherCallbackPrefix + "lang:ru")},
						{Type: domain.MarkupButtonCallback, Text: "🇬🇧 English", Data: []byte(botFatherCallbackPrefix + "lang:en")},
					},
					{
						{Type: domain.MarkupButtonCallback, Text: "➕ Создать бота", Data: []byte(botFatherCallbackPrefix + "cmd:newbot")},
						{Type: domain.MarkupButtonCallback, Text: "🤖 Мои боты", Data: []byte(botFatherCallbackPrefix + "cmd:mybots")},
					},
					{
						{Type: domain.MarkupButtonCallback, Text: "⭐ Вывести звёзды", Data: []byte(botFatherCallbackPrefix + "cmd:withdraw")},
						{Type: domain.MarkupButtonCallback, Text: "📖 Все команды", Data: []byte(botFatherCallbackPrefix + "cmd:help")},
					},
				},
			},
		}
	}
	return botReply{
		Text: "🤖 Welcome to BotFather (mtpsrv)!\n" +
			"Выберите язык / Choose language:\n\n" +
			"/newbot — create a new bot\n" +
			"/mybots — manage your bots (inline menu)\n" +
			"/withdraw — withdraw ⭐ Stars from a bot\n" +
			"/token — get Bot API token\n" +
			"/help — full list of commands",
		ReplyMarkup: &domain.MessageReplyMarkup{
			Type: domain.MessageReplyMarkupInline,
			Inline: [][]domain.MarkupButton{
				{
					{Type: domain.MarkupButtonCallback, Text: "🇷🇺 Русский", Data: []byte(botFatherCallbackPrefix + "lang:ru")},
					{Type: domain.MarkupButtonCallback, Text: "🇬🇧 English ✓", Data: []byte(botFatherCallbackPrefix + "lang:en")},
				},
				{
					{Type: domain.MarkupButtonCallback, Text: "➕ New Bot", Data: []byte(botFatherCallbackPrefix + "cmd:newbot")},
					{Type: domain.MarkupButtonCallback, Text: "🤖 My Bots", Data: []byte(botFatherCallbackPrefix + "cmd:mybots")},
				},
				{
					{Type: domain.MarkupButtonCallback, Text: "⭐ Withdraw Stars", Data: []byte(botFatherCallbackPrefix + "cmd:withdraw")},
					{Type: domain.MarkupButtonCallback, Text: "📖 Help", Data: []byte(botFatherCallbackPrefix + "cmd:help")},
				},
			},
		},
	}
}

func (s *Service) botFatherLocalizedHelp(userID int64) botReply {
	if s.botFatherLang(userID) == "en" {
		return botReply{Text: botFatherHelpText() + "\n\nStars & Language:\n/withdraw - withdraw Stars from your bot\n/start - switch language (RU/EN) & open quick menu"}
	}
	return botReply{
		Text: "Я помогу создать и настроить ваших ботов на mtpsrv.\n\n" +
			"Основные команды:\n" +
			"/start — меню и выбор языка (RU/EN)\n" +
			"/newbot — создать нового бота\n" +
			"/mybots — удобное меню управления ботами\n" +
			"/withdraw — вывести ⭐ Звёзды с баланса бота\n\n" +
			"Настройка бота:\n" +
			"/token — показать API-токен\n" +
			"/revoke — перевыпустить API-токен\n" +
			"/setname — изменить имя бота\n" +
			"/setdescription — изменить описание\n" +
			"/setabouttext — изменить блок «О боте»\n" +
			"/setcommands — задать список команд\n" +
			"/setinline — включить/отключить инлайн-режим\n" +
			"/setjoingroups — разрешить добавление в группы\n" +
			"/setprivacy — режим приватности в группах\n" +
			"/deletebot — удалить бота\n" +
			"/cancel — отменить текущее действие",
	}
}

func (s *Service) botFatherMyBotsInlineReply(ctx context.Context, userID int64) botReply {
	owned, err := s.ownedBots(ctx, userID)
	if err != nil {
		return internalReply()
	}
	ru := s.botFatherLang(userID) != "en"
	if len(owned) == 0 {
		if ru {
			return botReply{
				Text: "У вас пока нет ботов. Нажмите кнопку ниже или отправьте /newbot, чтобы создать первого.",
				ReplyMarkup: &domain.MessageReplyMarkup{
					Type: domain.MessageReplyMarkupInline,
					Inline: [][]domain.MarkupButton{
						{{Type: domain.MarkupButtonCallback, Text: "➕ Создать бота", Data: []byte(botFatherCallbackPrefix + "cmd:newbot")}},
					},
				},
			}
		}
		return botReply{
			Text: "You don't have any bots yet. Use /newbot to create one.",
			ReplyMarkup: &domain.MessageReplyMarkup{
				Type: domain.MessageReplyMarkupInline,
				Inline: [][]domain.MarkupButton{
					{{Type: domain.MarkupButtonCallback, Text: "➕ Create Bot", Data: []byte(botFatherCallbackPrefix + "cmd:newbot")}},
				},
			},
		}
	}
	var rows [][]domain.MarkupButton
	var row []domain.MarkupButton
	var names []string
	for _, b := range owned {
		label := "@" + b.user.Username
		if b.user.Username == "" {
			label = fmt.Sprintf("Bot #%d", b.user.ID)
		} else {
			names = append(names, label)
		}
		row = append(row, domain.MarkupButton{
			Type: domain.MarkupButtonCallback,
			Text: label,
			Data: []byte(fmt.Sprintf("%sbot:%d", botFatherCallbackPrefix, b.user.ID)),
		})
		if len(row) == 2 {
			rows = append(rows, row)
			row = nil
		}
	}
	if len(row) > 0 {
		rows = append(rows, row)
	}
	title := "Here are your bots:\n\n" + strings.Join(names, "\n") + "\n\nChoose a bot below:"
	if ru {
		title = "Ваши боты:\n\n" + strings.Join(names, "\n") + "\n\nВыберите бота кнопкой ниже:"
	}
	return botReply{
		Text: title,
		ReplyMarkup: &domain.MessageReplyMarkup{
			Type:   domain.MessageReplyMarkupInline,
			Inline: rows,
		},
	}
}

func (s *Service) botFatherBotCardReply(ctx context.Context, userID, botID int64) botReply {
	owned, err := s.ownedBots(ctx, userID)
	if err != nil {
		return internalReply()
	}
	ru := s.botFatherLang(userID) != "en"
	var target *ownedBot
	for i := range owned {
		if owned[i].user.ID == botID {
			target = &owned[i]
			break
		}
	}
	if target == nil {
		if ru {
			return botReply{Text: "Бот не найден или не принадлежит вам."}
		}
		return botReply{Text: "Bot not found or does not belong to you."}
	}
	var stars int64
	if s.botStars != nil {
		stars, _ = s.botStars.BotStarsBalance(ctx, botID)
	}
	u := target.user
	if ru {
		text := fmt.Sprintf("🤖 Бот: %s (@%s)\nID: %d\n⭐ Баланс звёзд бота: %d ⭐\n\nВыберите действие:",
			u.FirstName, u.Username, u.ID, stars)
		return botReply{
			Text: text,
			ReplyMarkup: &domain.MessageReplyMarkup{
				Type: domain.MessageReplyMarkupInline,
				Inline: [][]domain.MarkupButton{
					{
						{Type: domain.MarkupButtonCallback, Text: "🔑 API Token", Data: []byte(fmt.Sprintf("%sact:token:%d", botFatherCallbackPrefix, botID))},
						{Type: domain.MarkupButtonCallback, Text: "⭐ Вывести звёзды", Data: []byte(fmt.Sprintf("%sact:withdraw:%d", botFatherCallbackPrefix, botID))},
					},
					{
						{Type: domain.MarkupButtonCallback, Text: "✏️ Имя", Data: []byte(fmt.Sprintf("%sact:setname:%d", botFatherCallbackPrefix, botID))},
						{Type: domain.MarkupButtonCallback, Text: "📝 Описание", Data: []byte(fmt.Sprintf("%sact:setdescription:%d", botFatherCallbackPrefix, botID))},
					},
					{
						{Type: domain.MarkupButtonCallback, Text: "📋 Команды", Data: []byte(fmt.Sprintf("%sact:setcommands:%d", botFatherCallbackPrefix, botID))},
						{Type: domain.MarkupButtonCallback, Text: "🔄 Сбросить токен", Data: []byte(fmt.Sprintf("%sact:revoke:%d", botFatherCallbackPrefix, botID))},
					},
					{
						{Type: domain.MarkupButtonCallback, Text: "🗑 Удалить бота", Data: []byte(fmt.Sprintf("%sact:deletebot:%d", botFatherCallbackPrefix, botID))},
						{Type: domain.MarkupButtonCallback, Text: "« К списку", Data: []byte(botFatherCallbackPrefix + "cmd:mybots")},
					},
				},
			},
		}
	}
	text := fmt.Sprintf("🤖 Bot: %s (@%s)\nID: %d\n⭐ Bot Stars Balance: %d ⭐\n\nWhat do you want to do?",
		u.FirstName, u.Username, u.ID, stars)
	return botReply{
		Text: text,
		ReplyMarkup: &domain.MessageReplyMarkup{
			Type: domain.MessageReplyMarkupInline,
			Inline: [][]domain.MarkupButton{
				{
					{Type: domain.MarkupButtonCallback, Text: "🔑 API Token", Data: []byte(fmt.Sprintf("%sact:token:%d", botFatherCallbackPrefix, botID))},
					{Type: domain.MarkupButtonCallback, Text: "⭐ Withdraw Stars", Data: []byte(fmt.Sprintf("%sact:withdraw:%d", botFatherCallbackPrefix, botID))},
				},
				{
					{Type: domain.MarkupButtonCallback, Text: "✏️ Edit Name", Data: []byte(fmt.Sprintf("%sact:setname:%d", botFatherCallbackPrefix, botID))},
					{Type: domain.MarkupButtonCallback, Text: "📝 Description", Data: []byte(fmt.Sprintf("%sact:setdescription:%d", botFatherCallbackPrefix, botID))},
				},
				{
					{Type: domain.MarkupButtonCallback, Text: "📋 Commands", Data: []byte(fmt.Sprintf("%sact:setcommands:%d", botFatherCallbackPrefix, botID))},
					{Type: domain.MarkupButtonCallback, Text: "🔄 Revoke Token", Data: []byte(fmt.Sprintf("%sact:revoke:%d", botFatherCallbackPrefix, botID))},
				},
				{
					{Type: domain.MarkupButtonCallback, Text: "🗑 Delete Bot", Data: []byte(fmt.Sprintf("%sact:deletebot:%d", botFatherCallbackPrefix, botID))},
					{Type: domain.MarkupButtonCallback, Text: "« Back to Bots", Data: []byte(botFatherCallbackPrefix + "cmd:mybots")},
				},
			},
		},
	}
}

func (s *Service) startBotWithdrawAmount(ctx context.Context, userID, botID int64, username string) botReply {
	ru := s.botFatherLang(userID) != "en"
	if s.botStars == nil {
		if ru {
			return botReply{Text: "Вывод звёзд с ботов временно недоступен на сервере."}
		}
		return botReply{Text: "Bot Stars withdrawal is not configured on this server."}
	}
	balance, err := s.botStars.BotStarsBalance(ctx, botID)
	if err != nil {
		return internalReply()
	}
	if balance <= 0 {
		s.clearState(ctx, userID)
		if ru {
			return botReply{Text: fmt.Sprintf("На балансе бота @%s сейчас 0 ⭐ — выводить нечего.", username)}
		}
		return botReply{Text: fmt.Sprintf("@%s currently has 0 ⭐ available to withdraw.", username)}
	}
	if err := s.bots.UpsertBotChatState(ctx, domain.BotChatState{
		BotUserID: domain.BotFatherUserID,
		UserID:    userID,
		Command:   botFatherCmdWithdraw,
		Step:      botFatherStepWithdrawAmount,
		Draft: map[string]string{
			botFatherDraftBotID:       strconv.FormatInt(botID, 10),
			botFatherDraftBotUsername: username,
		},
	}); err != nil {
		return internalReply()
	}

	q25 := max(int64(1), balance/4)
	q50 := max(int64(1), balance/2)
	var quickRow []domain.MarkupButton
	if balance >= 4 {
		quickRow = append(quickRow,
			domain.MarkupButton{Type: domain.MarkupButtonCallback, Text: fmt.Sprintf("25%% (%d ⭐)", q25), Data: []byte(fmt.Sprintf("%swd:%d:%d", botFatherCallbackPrefix, botID, q25))},
			domain.MarkupButton{Type: domain.MarkupButtonCallback, Text: fmt.Sprintf("50%% (%d ⭐)", q50), Data: []byte(fmt.Sprintf("%swd:%d:%d", botFatherCallbackPrefix, botID, q50))},
		)
	}
	allLabel := fmt.Sprintf("Всё (%d ⭐)", balance)
	cancelLabel := "❌ Отмена"
	prompt := fmt.Sprintf("⭐ Вывод звёзд с бота @%s\nДоступно на балансе бота: %d ⭐\n\nВведите точное количество звёзд (числом) или нажмите быструю кнопку ниже:", username, balance)
	if !ru {
		allLabel = fmt.Sprintf("All (%d ⭐)", balance)
		cancelLabel = "❌ Cancel"
		prompt = fmt.Sprintf("⭐ Withdraw Stars from @%s\nAvailable bot balance: %d ⭐\n\nSend the exact amount of Stars to withdraw or tap a button below:", username, balance)
	}
	rows := [][]domain.MarkupButton{}
	if len(quickRow) > 0 {
		rows = append(rows, quickRow)
	}
	rows = append(rows, []domain.MarkupButton{
		{Type: domain.MarkupButtonCallback, Text: allLabel, Data: []byte(fmt.Sprintf("%swd:%d:%d", botFatherCallbackPrefix, botID, balance))},
		{Type: domain.MarkupButtonCallback, Text: cancelLabel, Data: []byte(botFatherCallbackPrefix + "wdcancel")},
	})
	return botReply{
		Text: prompt,
		ReplyMarkup: &domain.MessageReplyMarkup{
			Type:   domain.MessageReplyMarkupInline,
			Inline: rows,
		},
	}
}

func (s *Service) handleWithdrawAmountInput(ctx context.Context, state domain.BotChatState, text string) botReply {
	ru := s.botFatherLang(state.UserID) != "en"
	botID, _ := strconv.ParseInt(state.Draft[botFatherDraftBotID], 10, 64)
	username := state.Draft[botFatherDraftBotUsername]
	amount, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
	if err != nil || amount <= 0 {
		if ru {
			return botReply{Text: "Введите положительное целое число звёзд (например, 100), или /cancel."}
		}
		return botReply{Text: "Please send a positive integer amount of Stars (e.g. 100), or /cancel."}
	}
	return s.promptWithdrawConfirm(ctx, state.UserID, botID, username, amount)
}

func (s *Service) promptWithdrawConfirm(ctx context.Context, userID, botID int64, username string, amount int64) botReply {
	ru := s.botFatherLang(userID) != "en"
	if s.botStars == nil {
		return botReply{Text: "Bot Stars withdrawal is unavailable."}
	}
	balance, err := s.botStars.BotStarsBalance(ctx, botID)
	if err != nil {
		return internalReply()
	}
	if amount > balance {
		if ru {
			return botReply{Text: fmt.Sprintf("Недостаточно звёзд на балансе @%s (доступно: %d ⭐). Введите меньшую сумму или /cancel.", username, balance)}
		}
		return botReply{Text: fmt.Sprintf("Insufficient balance on @%s (available: %d ⭐). Enter a smaller amount or /cancel.", username, balance)}
	}
	if err := s.bots.UpsertBotChatState(ctx, domain.BotChatState{
		BotUserID: domain.BotFatherUserID,
		UserID:    userID,
		Command:   botFatherCmdWithdraw,
		Step:      botFatherStepWithdrawConfirm,
		Draft: map[string]string{
			botFatherDraftBotID:          strconv.FormatInt(botID, 10),
			botFatherDraftBotUsername:    username,
			botFatherDraftWithdrawAmount: strconv.FormatInt(amount, 10),
		},
	}); err != nil {
		return internalReply()
	}
	if ru {
		return botReply{
			Text: fmt.Sprintf("⚡ Подтверждение вывода\n\nБот: @%s\nСумма вывода: %d ⭐\nОстанется у бота: %d ⭐\nПолучатель: ваш личный баланс\n\nНажмите кнопку подтверждения ниже (или отправьте «Да»):",
				username, amount, balance-amount),
			ReplyMarkup: &domain.MessageReplyMarkup{
				Type: domain.MessageReplyMarkupInline,
				Inline: [][]domain.MarkupButton{
					{
						{Type: domain.MarkupButtonCallback, Text: fmt.Sprintf("✅ Подтвердить вывод %d ⭐", amount), Data: []byte(fmt.Sprintf("%swdok:%d:%d", botFatherCallbackPrefix, botID, amount))},
					},
					{
						{Type: domain.MarkupButtonCallback, Text: "❌ Отмена", Data: []byte(botFatherCallbackPrefix + "wdcancel")},
					},
				},
			},
		}
	}
	return botReply{
		Text: fmt.Sprintf("⚡ Confirm Withdrawal\n\nBot: @%s\nAmount: %d ⭐\nRemaining on bot: %d ⭐\nDestination: your personal Stars balance\n\nTap Confirm below (or reply 'Yes'):",
			username, amount, balance-amount),
		ReplyMarkup: &domain.MessageReplyMarkup{
			Type: domain.MessageReplyMarkupInline,
			Inline: [][]domain.MarkupButton{
				{
					{Type: domain.MarkupButtonCallback, Text: fmt.Sprintf("✅ Confirm %d ⭐ Withdrawal", amount), Data: []byte(fmt.Sprintf("%swdok:%d:%d", botFatherCallbackPrefix, botID, amount))},
				},
				{
					{Type: domain.MarkupButtonCallback, Text: "❌ Cancel", Data: []byte(botFatherCallbackPrefix + "wdcancel")},
				},
			},
		},
	}
}

func (s *Service) executeBotWithdraw(ctx context.Context, userID, botID int64, username string, amount int64) botReply {
	ru := s.botFatherLang(userID) != "en"
	defer s.clearState(ctx, userID)
	if s.botStars == nil {
		return botReply{Text: "Bot Stars withdrawal is unavailable."}
	}
	owns, err := s.OwnsBot(ctx, userID, botID)
	if err != nil || !owns {
		if ru {
			return botReply{Text: "Вы не являетесь владельцем этого бота."}
		}
		return botReply{Text: "You do not own this bot."}
	}
	invoiceKey := fmt.Sprintf("bf-withdraw:%d:%d:%d:%d", botID, userID, amount, s.now().UnixNano())
	botAfter, ownerAfter, err := s.botStars.WithdrawBotStarsToOwner(ctx, botID, userID, amount, invoiceKey, int(s.now().Unix()))
	if err != nil {
		if errors.Is(err, domain.ErrStarsInsufficient) {
			if ru {
				return botReply{Text: "Недостаточно звёзд на балансе бота."}
			}
			return botReply{Text: "Insufficient Stars balance on the bot."}
		}
		return internalReply()
	}
	if ru {
		return botReply{
			Text: fmt.Sprintf("✅ Успешно выведено %d ⭐ с бота @%s!\n\n• Остаток у бота: %d ⭐\n• Ваш личный баланс: %d ⭐",
				amount, username, botAfter, ownerAfter),
		}
	}
	return botReply{
		Text: fmt.Sprintf("✅ Successfully withdrew %d ⭐ from @%s!\n\n• Bot balance: %d ⭐\n• Your personal balance: %d ⭐",
			amount, username, botAfter, ownerAfter),
	}
}

func (s *Service) onBotFatherCallback(ctx context.Context, query domain.BotCallbackQuery) (domain.BotCallbackAnswer, bool, error) {
	raw := string(query.Data)
	if !strings.HasPrefix(raw, botFatherCallbackPrefix) {
		return domain.BotCallbackAnswer{}, true, nil
	}
	payload := strings.TrimPrefix(raw, botFatherCallbackPrefix)
	userID := query.UserID

	go func() {
		mu := s.serviceBotReplyLock(domain.BotFatherUserID, userID)
		mu.Lock()
		defer mu.Unlock()
		c, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()

		var reply botReply
		switch {
		case strings.HasPrefix(payload, "lang:"):
			lang := strings.TrimPrefix(payload, "lang:")
			s.setBotFatherLang(userID, lang)
			reply = s.botFatherStartReply(userID)
		case strings.HasPrefix(payload, "cmd:"):
			cmd := strings.TrimPrefix(payload, "cmd:")
			reply = s.handleBotFatherCommand(c, userID, cmd)
		case strings.HasPrefix(payload, "bot:"):
			botID, _ := strconv.ParseInt(strings.TrimPrefix(payload, "bot:"), 10, 64)
			reply = s.botFatherBotCardReply(c, userID, botID)
		case strings.HasPrefix(payload, "act:"):
			parts := strings.Split(strings.TrimPrefix(payload, "act:"), ":")
			if len(parts) == 2 {
				act := parts[0]
				botID, _ := strconv.ParseInt(parts[1], 10, 64)
				owned, _ := s.ownedBots(c, userID)
				var chosen *ownedBot
				for i := range owned {
					if owned[i].user.ID == botID {
						chosen = &owned[i]
						break
					}
				}
				if chosen != nil {
					if act == botFatherCmdWithdraw {
						reply = s.startBotWithdrawAmount(c, userID, botID, chosen.user.Username)
					} else {
						state := domain.BotChatState{
							BotUserID: domain.BotFatherUserID,
							UserID:    userID,
							Command:   act,
							Step:      botFatherStepChoose,
						}
						reply = s.handleChooseBot(c, state, "@"+chosen.user.Username)
					}
				}
			}
		case strings.HasPrefix(payload, "wd:"):
			parts := strings.Split(strings.TrimPrefix(payload, "wd:"), ":")
			if len(parts) == 2 {
				botID, _ := strconv.ParseInt(parts[0], 10, 64)
				amount, _ := strconv.ParseInt(parts[1], 10, 64)
				owned, _ := s.ownedBots(c, userID)
				username := strconv.FormatInt(botID, 10)
				for _, b := range owned {
					if b.user.ID == botID && b.user.Username != "" {
						username = b.user.Username
						break
					}
				}
				reply = s.promptWithdrawConfirm(c, userID, botID, username, amount)
			}
		case strings.HasPrefix(payload, "wdok:"):
			parts := strings.Split(strings.TrimPrefix(payload, "wdok:"), ":")
			if len(parts) == 2 {
				botID, _ := strconv.ParseInt(parts[0], 10, 64)
				amount, _ := strconv.ParseInt(parts[1], 10, 64)
				owned, _ := s.ownedBots(c, userID)
				username := strconv.FormatInt(botID, 10)
				for _, b := range owned {
					if b.user.ID == botID && b.user.Username != "" {
						username = b.user.Username
						break
					}
				}
				reply = s.executeBotWithdraw(c, userID, botID, username, amount)
			}
		case payload == "wdcancel":
			s.clearState(c, userID)
			if s.botFatherLang(userID) == "en" {
				reply = botReply{Text: "Withdrawal cancelled."}
			} else {
				reply = botReply{Text: "Вывод звёзд отменён."}
			}
		}
		if reply.Text != "" {
			s.sendServiceBotReply(c, domain.BotFatherUserID, userID, reply)
		}
	}()

	return domain.BotCallbackAnswer{}, true, nil
}
