package broadcast

import (
	"context"
	"fmt"
	"html"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"telesrv/internal/domain"
)

// BroadcastRichStore is the optional rich-media extension implemented by
// postgres.BroadcastStore.
type BroadcastRichStore interface {
	CreateBroadcastRich(
		ctx context.Context,
		message string,
		entities []domain.MessageEntity,
		media *domain.MessageMedia,
		replyMarkup *domain.MessageReplyMarkup,
		mode domain.BroadcastTargetMode,
		selectedUserIDs []int64,
		createdBy string,
	) (domain.Broadcast, error)
}

// CreateRich creates a broadcast with optional HTML rich formatting (bold,
// italic, underline, strikethrough, code, pre, spoiler, blockquote, links),
// optional attached photo media, and optional inline URL buttons.
func (s *Service) CreateRich(
	ctx context.Context,
	message string,
	parseMode string,
	media *domain.MessageMedia,
	replyMarkup *domain.MessageReplyMarkup,
	mode domain.BroadcastTargetMode,
	selectedUserIDs []int64,
	createdBy string,
) (domain.Broadcast, error) {
	if s == nil || s.store == nil {
		return domain.Broadcast{}, fmt.Errorf("broadcast store is not configured")
	}
	plain := message
	var explicit []domain.MessageEntity
	if strings.EqualFold(strings.TrimSpace(parseMode), "html") {
		plain, explicit = ParseBroadcastHTML(message)
	}
	plain = strings.TrimSpace(plain)
	if plain == "" && media != nil && !media.IsZero() {
		// Allow photo-only broadcast with empty caption.
	} else {
		var err error
		plain, selectedUserIDs, err = normalizeRequest(plain, mode, selectedUserIDs)
		if err != nil {
			return domain.Broadcast{}, err
		}
	}
	if plain == "" && (media == nil || media.IsZero()) {
		return domain.Broadcast{}, domain.ErrBroadcastMessageEmpty
	}
	if !utf8.ValidString(plain) || len(plain) > domain.MaxBroadcastMessageBytes {
		return domain.Broadcast{}, domain.ErrBroadcastMessageTooLong
	}
	if mode == domain.BroadcastTargetSelected {
		_, ids, err := normalizeRequest("x", mode, selectedUserIDs)
		if err != nil {
			return domain.Broadcast{}, err
		}
		selectedUserIDs = ids
	} else if mode == domain.BroadcastTargetAll {
		if len(selectedUserIDs) != 0 {
			return domain.Broadcast{}, domain.ErrBroadcastInvalid
		}
	} else {
		return domain.Broadcast{}, domain.ErrBroadcastInvalid
	}

	spans := make([]domain.MessageEntitySpan, 0, len(explicit))
	for _, e := range explicit {
		spans = append(spans, domain.MessageEntitySpan{Offset: e.Offset, Length: e.Length})
	}
	auto := domain.DetectAutomaticMessageEntities(plain, spans)
	entities := append(explicit, auto...)
	if richStore, ok := s.store.(BroadcastRichStore); ok {
		return richStore.CreateBroadcastRich(ctx, plain, entities, media, replyMarkup, mode, selectedUserIDs, strings.TrimSpace(createdBy))
	}
	return s.store.CreateBroadcast(ctx, plain, entities, mode, selectedUserIDs, strings.TrimSpace(createdBy))
}

type htmlFrame struct {
	tag    string
	typ    domain.MessageEntityType
	url    string
	offset int
}

// ParseBroadcastHTML parses Telegram-style HTML tags (<b>, <i>, <u>, <s>,
// <code>, <pre>, <tg-spoiler>, <blockquote>, <a href="...">) into plain text
// and exact UTF-16 code-unit MessageEntities.
func ParseBroadcastHTML(raw string) (string, []domain.MessageEntity) {
	var out strings.Builder
	var stack []htmlFrame
	var entities []domain.MessageEntity
	utf16Pos := 0

	appendText := func(s string) {
		if s == "" {
			return
		}
		unesc := html.UnescapeString(s)
		out.WriteString(unesc)
		for _, r := range unesc {
			utf16Pos += len(utf16.Encode([]rune{r}))
		}
	}

	i := 0
	for i < len(raw) {
		lt := strings.IndexByte(raw[i:], '<')
		if lt < 0 {
			appendText(raw[i:])
			break
		}
		if lt > 0 {
			appendText(raw[i : i+lt])
		}
		tagStart := i + lt
		gt := strings.IndexByte(raw[tagStart:], '>')
		if gt < 0 {
			appendText(raw[tagStart:])
			break
		}
		tagBody := strings.TrimSpace(raw[tagStart+1 : tagStart+gt])
		i = tagStart + gt + 1
		if tagBody == "" {
			continue
		}
		if strings.HasPrefix(tagBody, "/") {
			closeName := strings.ToLower(strings.TrimSpace(tagBody[1:]))
			for k := len(stack) - 1; k >= 0; k-- {
				if stack[k].tag == closeName {
					fr := stack[k]
					length := utf16Pos - fr.offset
					if length > 0 {
						entities = append(entities, domain.MessageEntity{
							Type:   fr.typ,
							Offset: fr.offset,
							Length: length,
							URL:    fr.url,
						})
					}
					stack = append(stack[:k], stack[k+1:]...)
					break
				}
			}
			continue
		}

		// Handle <br> / <br/>
		lower := strings.ToLower(tagBody)
		if lower == "br" || lower == "br/" || lower == "br /" {
			appendText("\n")
			continue
		}

		// Extract tag name & optional href
		spaceIdx := strings.IndexAny(tagBody, " \t\r\n")
		name := lower
		attrs := ""
		if spaceIdx >= 0 {
			name = strings.ToLower(tagBody[:spaceIdx])
			attrs = tagBody[spaceIdx+1:]
		}
		var entType domain.MessageEntityType
		var href string
		switch name {
		case "b", "strong":
			entType = domain.MessageEntityBold
		case "i", "em":
			entType = domain.MessageEntityItalic
		case "u", "ins":
			entType = domain.MessageEntityUnderline
		case "s", "strike", "del":
			entType = domain.MessageEntityStrike
		case "code":
			entType = domain.MessageEntityCode
		case "pre":
			entType = domain.MessageEntityPre
		case "tg-spoiler", "spoiler":
			entType = domain.MessageEntitySpoiler
		case "blockquote":
			entType = domain.MessageEntityBlockquote
		case "a":
			href = extractHrefAttr(attrs)
			if href == "" {
				continue
			}
			entType = domain.MessageEntityTextURL
		default:
			// Unknown tag — preserve literal text
			appendText("<" + tagBody + ">")
			continue
		}
		stack = append(stack, htmlFrame{
			tag:    name,
			typ:    entType,
			url:    href,
			offset: utf16Pos,
		})
	}
	return out.String(), entities
}

func extractHrefAttr(attrs string) string {
	lower := strings.ToLower(attrs)
	idx := strings.Index(lower, "href=")
	if idx < 0 {
		return ""
	}
	rest := strings.TrimSpace(attrs[idx+5:])
	if rest == "" {
		return ""
	}
	quote := rest[0]
	if quote == '"' || quote == '\'' {
		end := strings.IndexByte(rest[1:], quote)
		if end >= 0 {
			return strings.TrimSpace(html.UnescapeString(rest[1 : 1+end]))
		}
		return ""
	}
	end := strings.IndexAny(rest, " \t\r\n")
	if end >= 0 {
		rest = rest[:end]
	}
	return strings.TrimSpace(html.UnescapeString(rest))
}
