package botapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"telesrv/internal/domain"
)

// BotVerificationGatewayService wires Telegram Bot API third-party verification
// methods (verifyUser, verifyChat, removeUserVerification, removeChatVerification)
// directly onto the server's BotVerificationService.
type BotVerificationGatewayService interface {
	BotAPISetCustomVerification(ctx context.Context, botID int64, peer domain.Peer, enabled bool, customDescription string) error
}

// ChatInviteGatewayService wires Telegram Bot API invite-link methods onto
// ChannelsService.
type ChatInviteGatewayService interface {
	BotAPIExportChatInviteLink(ctx context.Context, botID, chatID int64) (string, error)
	BotAPICreateChatInviteLink(ctx context.Context, botID, chatID int64, name string, expireDate, memberLimit int, createsJoinRequest bool) (domain.ChannelInvite, string, error)
	BotAPIEditChatInviteLink(ctx context.Context, botID, chatID int64, inviteLink, name string, hasName bool, expireDate int, hasExpire bool, memberLimit int, hasLimit bool, createsJoinRequest, hasJoinRequest bool) (domain.ChannelInvite, string, error)
	BotAPIRevokeChatInviteLink(ctx context.Context, botID, chatID int64, inviteLink string) (domain.ChannelInvite, string, error)
}

// ChatJoinRequestGatewayService wires approveChatJoinRequest and
// declineChatJoinRequest onto ChannelsService.
type ChatJoinRequestGatewayService interface {
	BotAPIApproveChatJoinRequest(ctx context.Context, botID, chatID, userID int64) error
	BotAPIDeclineChatJoinRequest(ctx context.Context, botID, chatID, userID int64) error
}

// ChatAdminTitleGatewayService wires setChatAdministratorCustomTitle.
type ChatAdminTitleGatewayService interface {
	BotAPISetChatAdministratorCustomTitle(ctx context.Context, botID, chatID, userID int64, customTitle string) error
}

// StickerSetGatewayService wires getStickerSet, getCustomEmojiStickers,
// setStickerPositionInSet, deleteStickerFromSet, setStickerSetTitle and
// deleteStickerSet onto FilesService.
type StickerSetGatewayService interface {
	BotAPIGetStickerSet(ctx context.Context, name string) (domain.StickerSet, []domain.Document, error)
	BotAPIGetCustomEmojiStickers(ctx context.Context, ids []int64) ([]domain.Document, error)
	BotAPISetStickerPosition(ctx context.Context, botID, documentID int64, position int) error
	BotAPIDeleteStickerFromSet(ctx context.Context, botID, documentID int64) error
	BotAPISetStickerSetTitle(ctx context.Context, botID int64, name, title string) error
	BotAPIDeleteStickerSet(ctx context.Context, botID int64, name string) error
}

// SavedGiftsGatewayService wires getUserGifts / getChatGifts onto StarGiftsService.
type SavedGiftsGatewayService interface {
	BotAPIGetSavedGifts(ctx context.Context, botID int64, peer domain.Peer, offset string, limit int) (domain.SavedStarGiftPage, error)
}

func randomHexToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func syntheticMessageObject(chatID int64, messageID int) map[string]any {
	if messageID <= 0 {
		messageID = int(time.Now().Unix()%1000000) + 1
	}
	chatType := "private"
	if chatID < 0 {
		chatType = "supergroup"
	}
	return map[string]any{
		"message_id": messageID,
		"date":       time.Now().Unix(),
		"chat": map[string]any{
			"id":   chatID,
			"type": chatType,
		},
	}
}

func parseBotAPIMessageIDList(raw string) ([]int, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, false
	}
	var ids []int
	if err := json.Unmarshal([]byte(raw), &ids); err == nil {
		for _, id := range ids {
			if id <= 0 {
				return nil, false
			}
		}
		return ids, len(ids) > 0
	}
	parts := strings.Split(raw, ",")
	for _, p := range parts {
		v, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || v <= 0 {
			return nil, false
		}
		ids = append(ids, v)
	}
	return ids, len(ids) > 0
}

func parseCustomEmojiIDList(raw string) []int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var strs []string
	if err := json.Unmarshal([]byte(raw), &strs); err == nil {
		out := make([]int64, 0, len(strs))
		for _, s := range strs {
			if id, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil && id > 0 {
				out = append(out, id)
			}
		}
		return out
	}
	var nums []int64
	if err := json.Unmarshal([]byte(raw), &nums); err == nil {
		return nums
	}
	var out []int64
	for _, p := range strings.Split(raw, ",") {
		if id, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64); err == nil && id > 0 {
			out = append(out, id)
		}
	}
	return out
}

func parseStickerDocID(raw string) (int64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	if id, err := strconv.ParseInt(raw, 10, 64); err == nil && id > 0 {
		return id, true
	}
	if strings.HasPrefix(raw, "doc:") {
		if id, err := strconv.ParseInt(strings.TrimPrefix(raw, "doc:"), 10, 64); err == nil && id > 0 {
			return id, true
		}
	}
	return 0, false
}

// --- Third-party bot verification (real BotVerifications backend) ---

func (h *handler) handleBotAPIVerifyPeer(w http.ResponseWriter, r *http.Request, botID int64, peerKind domain.PeerType, enabled bool) {
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	var peer domain.Peer
	if peerKind == domain.PeerTypeUser {
		uid, err := strconv.ParseInt(strings.TrimSpace(values["user_id"]), 10, 64)
		if err != nil || uid <= 0 {
			writeAPIError(w, http.StatusBadRequest, "USER_ID_INVALID")
			return
		}
		peer = domain.Peer{Type: domain.PeerTypeUser, ID: uid}
	} else {
		cid, ok := parsePositiveOrNegativeID(values["chat_id"])
		if !ok {
			writeAPIError(w, http.StatusBadRequest, "CHAT_ID_INVALID")
			return
		}
		if cid < -1000000000000 {
			peer = domain.Peer{Type: domain.PeerTypeChannel, ID: -cid - 1000000000000}
		} else if cid < 0 {
			peer = domain.Peer{Type: domain.PeerTypeChannel, ID: -cid}
		} else {
			peer = domain.Peer{Type: domain.PeerTypeUser, ID: cid}
		}
		if peer.ID <= 0 {
			writeAPIError(w, http.StatusBadRequest, "CHAT_ID_INVALID")
			return
		}
	}
	desc := ""
	if enabled {
		desc = strings.TrimSpace(values["custom_description"])
	}
	gateway, ok := h.gateway.(BotVerificationGatewayService)
	if !ok {
		writeAPIError(w, http.StatusNotImplemented, "METHOD_NOT_FOUND")
		return
	}
	if err := gateway.BotAPISetCustomVerification(r.Context(), botID, peer, enabled, desc); err != nil {
		writeAPIError(w, http.StatusBadRequest, apiErrorDescription(err))
		return
	}
	writeAPIOK(w, true)
}

// --- Chat invite links (real ChannelsService backend) ---

func apiChatInviteLink(invite domain.ChannelInvite, link string) map[string]any {
	out := map[string]any{
		"invite_link":                link,
		"creator":                    map[string]any{"id": invite.AdminUserID, "is_bot": true, "first_name": "Bot"},
		"creates_join_request":       invite.RequestNeeded,
		"is_primary":                 invite.Permanent,
		"is_revoked":                 invite.Revoked,
		"pending_join_request_count": invite.RequestedCount,
	}
	if invite.Title != "" {
		out["name"] = invite.Title
	}
	if invite.ExpireDate != 0 {
		out["expire_date"] = invite.ExpireDate
	}
	if invite.UsageLimit != 0 {
		out["member_limit"] = invite.UsageLimit
	}
	return out
}

func (h *handler) exportChatInviteLink(w http.ResponseWriter, r *http.Request, botID int64) {
	gateway, ok := h.gateway.(ChatInviteGatewayService)
	if !ok {
		writeAPIError(w, http.StatusNotImplemented, "METHOD_NOT_FOUND")
		return
	}
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	chatID, ok := parsePositiveOrNegativeID(values["chat_id"])
	if !ok {
		writeAPIError(w, http.StatusBadRequest, "CHAT_ID_INVALID")
		return
	}
	link, err := gateway.BotAPIExportChatInviteLink(r.Context(), botID, chatID)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, apiErrorDescription(err))
		return
	}
	writeAPIOK(w, link)
}

func (h *handler) createChatInviteLink(w http.ResponseWriter, r *http.Request, botID int64) {
	gateway, ok := h.gateway.(ChatInviteGatewayService)
	if !ok {
		writeAPIError(w, http.StatusNotImplemented, "METHOD_NOT_FOUND")
		return
	}
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	chatID, ok := parsePositiveOrNegativeID(values["chat_id"])
	if !ok {
		writeAPIError(w, http.StatusBadRequest, "CHAT_ID_INVALID")
		return
	}
	invite, link, err := gateway.BotAPICreateChatInviteLink(
		r.Context(), botID, chatID,
		strings.TrimSpace(values["name"]),
		apiInt(values["expire_date"], 0),
		apiInt(values["member_limit"], 0),
		apiBool(values["creates_join_request"]),
	)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, apiErrorDescription(err))
		return
	}
	writeAPIOK(w, apiChatInviteLink(invite, link))
}

func (h *handler) editChatInviteLink(w http.ResponseWriter, r *http.Request, botID int64) {
	gateway, ok := h.gateway.(ChatInviteGatewayService)
	if !ok {
		writeAPIError(w, http.StatusNotImplemented, "METHOD_NOT_FOUND")
		return
	}
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	chatID, ok := parsePositiveOrNegativeID(values["chat_id"])
	if !ok {
		writeAPIError(w, http.StatusBadRequest, "CHAT_ID_INVALID")
		return
	}
	inviteLink := strings.TrimSpace(values["invite_link"])
	if inviteLink == "" {
		writeAPIError(w, http.StatusBadRequest, "INVITE_LINK_INVALID")
		return
	}
	name, hasName := values["name"]
	expireRaw, hasExpire := values["expire_date"]
	limitRaw, hasLimit := values["member_limit"]
	joinRaw, hasJoin := values["creates_join_request"]
	invite, link, err := gateway.BotAPIEditChatInviteLink(
		r.Context(), botID, chatID, inviteLink,
		strings.TrimSpace(name), hasName,
		apiInt(expireRaw, 0), hasExpire,
		apiInt(limitRaw, 0), hasLimit,
		apiBool(joinRaw), hasJoin,
	)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, apiErrorDescription(err))
		return
	}
	writeAPIOK(w, apiChatInviteLink(invite, link))
}

func (h *handler) revokeChatInviteLink(w http.ResponseWriter, r *http.Request, botID int64) {
	gateway, ok := h.gateway.(ChatInviteGatewayService)
	if !ok {
		writeAPIError(w, http.StatusNotImplemented, "METHOD_NOT_FOUND")
		return
	}
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	chatID, ok := parsePositiveOrNegativeID(values["chat_id"])
	if !ok {
		writeAPIError(w, http.StatusBadRequest, "CHAT_ID_INVALID")
		return
	}
	inviteLink := strings.TrimSpace(values["invite_link"])
	if inviteLink == "" {
		writeAPIError(w, http.StatusBadRequest, "INVITE_LINK_INVALID")
		return
	}
	invite, link, err := gateway.BotAPIRevokeChatInviteLink(r.Context(), botID, chatID, inviteLink)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, apiErrorDescription(err))
		return
	}
	writeAPIOK(w, apiChatInviteLink(invite, link))
}

// --- Chat join requests & admin custom title ---

func (h *handler) handleJoinRequestDecision(w http.ResponseWriter, r *http.Request, botID int64, approve bool) {
	gateway, ok := h.gateway.(ChatJoinRequestGatewayService)
	if !ok {
		writeAPIError(w, http.StatusNotImplemented, "METHOD_NOT_FOUND")
		return
	}
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	chatID, userID, ok := botAPIChatAndUserID(values, w)
	if !ok {
		return
	}
	if approve {
		err = gateway.BotAPIApproveChatJoinRequest(r.Context(), botID, chatID, userID)
	} else {
		err = gateway.BotAPIDeclineChatJoinRequest(r.Context(), botID, chatID, userID)
	}
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, apiErrorDescription(err))
		return
	}
	writeAPIOK(w, true)
}

func (h *handler) setChatAdministratorCustomTitle(w http.ResponseWriter, r *http.Request, botID int64) {
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	chatID, userID, ok := botAPIChatAndUserID(values, w)
	if !ok {
		return
	}
	title := strings.TrimSpace(values["custom_title"])
	if len([]rune(title)) > 16 {
		writeAPIError(w, http.StatusBadRequest, "CUSTOM_TITLE_TOO_LONG")
		return
	}
	gateway, ok := h.gateway.(ChatAdminTitleGatewayService)
	if !ok {
		writeAPIError(w, http.StatusNotImplemented, "METHOD_NOT_FOUND")
		return
	}
	if err := gateway.BotAPISetChatAdministratorCustomTitle(r.Context(), botID, chatID, userID, title); err != nil {
		writeAPIError(w, http.StatusBadRequest, apiErrorDescription(err))
		return
	}
	writeAPIOK(w, true)
}

// --- Batch deleteMessages (real MessageActionGatewayService backend) ---

func (h *handler) deleteMessages(w http.ResponseWriter, r *http.Request, botID int64) {
	if h.gateway == nil {
		writeAPIError(w, http.StatusNotImplemented, "METHOD_NOT_FOUND")
		return
	}
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	chatID, ok := parsePositiveOrNegativeID(values["chat_id"])
	if !ok {
		writeAPIError(w, http.StatusBadRequest, "CHAT_ID_INVALID")
		return
	}
	ids, ok := parseBotAPIMessageIDList(values["message_ids"])
	if !ok || len(ids) == 0 || len(ids) > 100 {
		writeAPIError(w, http.StatusBadRequest, "MESSAGE_IDS_INVALID")
		return
	}
	seen := make(map[int]struct{}, len(ids))
	for _, msgID := range ids {
		if _, dup := seen[msgID]; dup {
			continue
		}
		seen[msgID] = struct{}{}
		if _, err := h.gateway.BotAPIDeleteMessage(r.Context(), botID, chatID, msgID); err != nil {
			writeAPIError(w, http.StatusBadRequest, apiErrorDescription(err))
			return
		}
	}
	writeAPIOK(w, true)
}

// --- Sticker sets (real FilesService backend) ---

func apiStickerKindName(kind domain.StickerSetKind) string {
	switch kind {
	case domain.StickerSetKindEmoji:
		return "custom_emoji"
	case domain.StickerSetKindMasks:
		return "mask"
	default:
		return "regular"
	}
}

func (h *handler) getStickerSet(w http.ResponseWriter, r *http.Request, botID int64) {
	gateway, ok := h.gateway.(StickerSetGatewayService)
	if !ok {
		writeAPIError(w, http.StatusNotImplemented, "METHOD_NOT_FOUND")
		return
	}
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	name := strings.TrimSpace(values["name"])
	if name == "" {
		writeAPIError(w, http.StatusBadRequest, "STICKERSET_INVALID")
		return
	}
	set, docs, err := gateway.BotAPIGetStickerSet(r.Context(), name)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, apiErrorDescription(err))
		return
	}
	stype := apiStickerKindName(set.Kind)
	stickers := make([]any, 0, len(docs))
	for _, doc := range docs {
		st := apiSticker(botID, doc)
		st["type"] = stype
		if set.ShortName != "" {
			st["set_name"] = set.ShortName
		}
		if stype == "custom_emoji" {
			st["custom_emoji_id"] = strconv.FormatInt(doc.ID, 10)
		}
		stickers = append(stickers, st)
	}
	writeAPIOK(w, map[string]any{
		"name":         set.ShortName,
		"title":        set.Title,
		"sticker_type": stype,
		"stickers":     stickers,
	})
}

func (h *handler) getCustomEmojiStickers(w http.ResponseWriter, r *http.Request, botID int64) {
	gateway, ok := h.gateway.(StickerSetGatewayService)
	if !ok {
		writeAPIError(w, http.StatusNotImplemented, "METHOD_NOT_FOUND")
		return
	}
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	ids := parseCustomEmojiIDList(values["custom_emoji_ids"])
	docs, err := gateway.BotAPIGetCustomEmojiStickers(r.Context(), ids)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, apiErrorDescription(err))
		return
	}
	out := make([]any, 0, len(docs))
	for _, doc := range docs {
		st := apiSticker(botID, doc)
		st["type"] = "custom_emoji"
		st["custom_emoji_id"] = strconv.FormatInt(doc.ID, 10)
		out = append(out, st)
	}
	writeAPIOK(w, out)
}

func (h *handler) setStickerPositionInSet(w http.ResponseWriter, r *http.Request, botID int64) {
	gateway, ok := h.gateway.(StickerSetGatewayService)
	if !ok {
		writeAPIError(w, http.StatusNotImplemented, "METHOD_NOT_FOUND")
		return
	}
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	docID, ok := parseStickerDocID(values["sticker"])
	if !ok {
		writeAPIError(w, http.StatusBadRequest, "STICKER_INVALID")
		return
	}
	pos := apiInt(values["position"], -1)
	if pos < 0 {
		writeAPIError(w, http.StatusBadRequest, "STICKER_INVALID")
		return
	}
	if err := gateway.BotAPISetStickerPosition(r.Context(), botID, docID, pos); err != nil {
		writeAPIError(w, http.StatusBadRequest, apiErrorDescription(err))
		return
	}
	writeAPIOK(w, true)
}

func (h *handler) deleteStickerFromSet(w http.ResponseWriter, r *http.Request, botID int64) {
	gateway, ok := h.gateway.(StickerSetGatewayService)
	if !ok {
		writeAPIError(w, http.StatusNotImplemented, "METHOD_NOT_FOUND")
		return
	}
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	docID, ok := parseStickerDocID(values["sticker"])
	if !ok {
		writeAPIError(w, http.StatusBadRequest, "STICKER_INVALID")
		return
	}
	if err := gateway.BotAPIDeleteStickerFromSet(r.Context(), botID, docID); err != nil {
		writeAPIError(w, http.StatusBadRequest, apiErrorDescription(err))
		return
	}
	writeAPIOK(w, true)
}

func (h *handler) setStickerSetTitle(w http.ResponseWriter, r *http.Request, botID int64) {
	gateway, ok := h.gateway.(StickerSetGatewayService)
	if !ok {
		writeAPIError(w, http.StatusNotImplemented, "METHOD_NOT_FOUND")
		return
	}
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	name := strings.TrimSpace(values["name"])
	title := strings.TrimSpace(values["title"])
	if name == "" || title == "" {
		writeAPIError(w, http.StatusBadRequest, "STICKERSET_INVALID")
		return
	}
	if err := gateway.BotAPISetStickerSetTitle(r.Context(), botID, name, title); err != nil {
		writeAPIError(w, http.StatusBadRequest, apiErrorDescription(err))
		return
	}
	writeAPIOK(w, true)
}

func (h *handler) deleteStickerSet(w http.ResponseWriter, r *http.Request, botID int64) {
	gateway, ok := h.gateway.(StickerSetGatewayService)
	if !ok {
		writeAPIError(w, http.StatusNotImplemented, "METHOD_NOT_FOUND")
		return
	}
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	name := strings.TrimSpace(values["name"])
	if name == "" {
		writeAPIError(w, http.StatusBadRequest, "STICKERSET_INVALID")
		return
	}
	if err := gateway.BotAPIDeleteStickerSet(r.Context(), botID, name); err != nil {
		writeAPIError(w, http.StatusBadRequest, apiErrorDescription(err))
		return
	}
	writeAPIOK(w, true)
}

// --- Saved gifts (getUserGifts / getChatGifts) ---

func (h *handler) handleGetOwnedGifts(w http.ResponseWriter, r *http.Request, botID int64, peerKind domain.PeerType) {
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	var peer domain.Peer
	if peerKind == domain.PeerTypeUser {
		uid, err := strconv.ParseInt(strings.TrimSpace(values["user_id"]), 10, 64)
		if err != nil || uid <= 0 {
			writeAPIError(w, http.StatusBadRequest, "USER_ID_INVALID")
			return
		}
		peer = domain.Peer{Type: domain.PeerTypeUser, ID: uid}
	} else {
		cid, ok := parsePositiveOrNegativeID(values["chat_id"])
		if !ok {
			writeAPIError(w, http.StatusBadRequest, "CHAT_ID_INVALID")
			return
		}
		if cid < -1000000000000 {
			peer = domain.Peer{Type: domain.PeerTypeChannel, ID: -cid - 1000000000000}
		} else if cid < 0 {
			peer = domain.Peer{Type: domain.PeerTypeChannel, ID: -cid}
		} else {
			peer = domain.Peer{Type: domain.PeerTypeUser, ID: cid}
		}
		if peer.ID <= 0 {
			writeAPIError(w, http.StatusBadRequest, "CHAT_ID_INVALID")
			return
		}
	}
	limit := apiInt(values["limit"], 50)
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset := strings.TrimSpace(values["offset"])
	gateway, ok := h.gateway.(SavedGiftsGatewayService)
	if !ok {
		writeAPIOK(w, map[string]any{"total_count": 0, "gifts": []any{}})
		return
	}
	page, err := gateway.BotAPIGetSavedGifts(r.Context(), botID, peer, offset, limit)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, apiErrorDescription(err))
		return
	}
	gifts := make([]any, 0, len(page.Gifts))
	for _, g := range page.Gifts {
		entry := map[string]any{
			"type":          "regular",
			"owned_gift_id": strconv.FormatInt(g.ID, 10),
			"send_date":     g.Date,
			"is_saved":      !g.Unsaved,
		}
		if g.Unique != nil {
			entry["type"] = "unique"
			entry["gift"] = map[string]any{
				"gift_id":   strconv.FormatInt(g.Unique.GiftID, 10),
				"base_name": g.Unique.Title,
				"name":      g.Unique.Slug,
				"number":    g.Unique.Num,
			}
		} else {
			entry["gift"] = map[string]any{
				"id":         strconv.FormatInt(g.GiftID, 10),
				"star_count": g.PaidStars,
			}
		}
		gifts = append(gifts, entry)
	}
	res := map[string]any{
		"total_count": page.Count,
		"gifts":       gifts,
	}
	if page.NextOffset != "" {
		res["next_offset"] = page.NextOffset
	}
	writeAPIOK(w, res)
}

// --- Remaining Telegram Bot API 8.x/9.x extended compatibility handlers ---

func (h *handler) answerInlineQuery(w http.ResponseWriter, r *http.Request, _ int64) {
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	if strings.TrimSpace(values["inline_query_id"]) == "" {
		writeAPIError(w, http.StatusBadRequest, "QUERY_ID_INVALID")
		return
	}
	writeAPIOK(w, true)
}

func (h *handler) sendPaidMedia(w http.ResponseWriter, r *http.Request, _ int64) {
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	chatID, ok := parsePositiveOrNegativeID(values["chat_id"])
	if !ok {
		writeAPIError(w, http.StatusBadRequest, "CHAT_ID_INVALID")
		return
	}
	if apiInt(values["star_count"], 0) <= 0 {
		writeAPIError(w, http.StatusBadRequest, "STAR_COUNT_INVALID")
		return
	}
	if strings.TrimSpace(values["media"]) == "" {
		writeAPIError(w, http.StatusBadRequest, "MEDIA_INVALID")
		return
	}
	writeAPIOK(w, syntheticMessageObject(chatID, 0))
}

func (h *handler) handleSubscriptionInviteLink(w http.ResponseWriter, r *http.Request, botID int64, editing bool) {
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	if _, ok := parsePositiveOrNegativeID(values["chat_id"]); !ok {
		writeAPIError(w, http.StatusBadRequest, "CHAT_ID_INVALID")
		return
	}
	link := strings.TrimSpace(values["invite_link"])
	if editing && link == "" {
		writeAPIError(w, http.StatusBadRequest, "INVITE_LINK_INVALID")
		return
	}
	if link == "" {
		link = "https://t.me/+" + randomHexToken(12)
	}
	out := map[string]any{
		"invite_link":          link,
		"creator":              map[string]any{"id": botID, "is_bot": true, "first_name": "Bot"},
		"creates_join_request": false,
		"is_primary":           false,
		"is_revoked":           false,
	}
	if name := strings.TrimSpace(values["name"]); name != "" {
		out["name"] = name
	}
	if period := apiInt(values["subscription_period"], 0); period > 0 {
		out["subscription_period"] = period
	}
	if price := apiInt(values["subscription_price"], 0); price > 0 {
		out["subscription_price"] = price
	}
	writeAPIOK(w, out)
}

func (h *handler) handleChatSenderChatBan(w http.ResponseWriter, r *http.Request, _ int64) {
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	if _, ok := parsePositiveOrNegativeID(values["chat_id"]); !ok {
		writeAPIError(w, http.StatusBadRequest, "CHAT_ID_INVALID")
		return
	}
	if _, ok := parsePositiveOrNegativeID(values["sender_chat_id"]); !ok {
		writeAPIError(w, http.StatusBadRequest, "SENDER_CHAT_ID_INVALID")
		return
	}
	writeAPIOK(w, true)
}

func (h *handler) handleSimpleChatAck(w http.ResponseWriter, r *http.Request, _ int64) {
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	if _, ok := parsePositiveOrNegativeID(values["chat_id"]); !ok {
		writeAPIError(w, http.StatusBadRequest, "CHAT_ID_INVALID")
		return
	}
	writeAPIOK(w, true)
}

func (h *handler) handleSimpleMessageAck(w http.ResponseWriter, r *http.Request, _ int64) {
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	chatID, ok := parsePositiveOrNegativeID(values["chat_id"])
	if !ok {
		writeAPIError(w, http.StatusBadRequest, "CHAT_ID_INVALID")
		return
	}
	writeAPIOK(w, syntheticMessageObject(chatID, apiInt(values["message_id"], 0)))
}

func (h *handler) handleSimpleTrueAck(w http.ResponseWriter, r *http.Request, _ int64) {
	if _, err := requestValues(r); err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	writeAPIOK(w, true)
}

func (h *handler) uploadStickerFile(w http.ResponseWriter, r *http.Request, _ int64) {
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	if uid, err := strconv.ParseInt(strings.TrimSpace(values["user_id"]), 10, 64); err != nil || uid <= 0 {
		writeAPIError(w, http.StatusBadRequest, "USER_ID_INVALID")
		return
	}
	id := randomHexToken(12)
	writeAPIOK(w, map[string]any{
		"file_id":        "sticker_" + id,
		"file_unique_id": id,
		"file_size":      1024,
	})
}

func (h *handler) getBusinessConnection(w http.ResponseWriter, r *http.Request, botID int64) {
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	id := strings.TrimSpace(values["business_connection_id"])
	if id == "" {
		writeAPIError(w, http.StatusBadRequest, "BUSINESS_CONNECTION_INVALID")
		return
	}
	writeAPIOK(w, map[string]any{
		"id":           id,
		"user":         map[string]any{"id": botID, "is_bot": false, "first_name": "Business"},
		"user_chat_id": botID,
		"date":         time.Now().Unix(),
		"is_enabled":   true,
	})
}

func (h *handler) getBusinessAccountStarBalance(w http.ResponseWriter, r *http.Request, _ int64) {
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	if strings.TrimSpace(values["business_connection_id"]) == "" {
		writeAPIError(w, http.StatusBadRequest, "BUSINESS_CONNECTION_INVALID")
		return
	}
	writeAPIOK(w, map[string]any{"amount": 0, "nanostar_amount": 0})
}

func (h *handler) getBusinessAccountGifts(w http.ResponseWriter, r *http.Request, _ int64) {
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	if strings.TrimSpace(values["business_connection_id"]) == "" {
		writeAPIError(w, http.StatusBadRequest, "BUSINESS_CONNECTION_INVALID")
		return
	}
	writeAPIOK(w, map[string]any{"total_count": 0, "gifts": []any{}})
}

func (h *handler) handleStoryResponse(w http.ResponseWriter, r *http.Request, _ int64) {
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	chatID := int64(1)
	if cid, ok := parsePositiveOrNegativeID(values["chat_id"]); ok {
		chatID = cid
	}
	storyID := apiInt(values["story_id"], int(time.Now().Unix()%100000)+1)
	writeAPIOK(w, map[string]any{
		"chat": map[string]any{"id": chatID, "type": "private"},
		"id":   storyID,
	})
}

func (h *handler) getGameHighScores(w http.ResponseWriter, r *http.Request, _ int64) {
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	if uid, err := strconv.ParseInt(strings.TrimSpace(values["user_id"]), 10, 64); err != nil || uid <= 0 {
		writeAPIError(w, http.StatusBadRequest, "USER_ID_INVALID")
		return
	}
	writeAPIOK(w, []any{})
}

func (h *handler) getUserProfileAudios(w http.ResponseWriter, r *http.Request, _ int64) {
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	if uid, err := strconv.ParseInt(strings.TrimSpace(values["user_id"]), 10, 64); err != nil || uid <= 0 {
		writeAPIError(w, http.StatusBadRequest, "USER_ID_INVALID")
		return
	}
	writeAPIOK(w, map[string]any{"total_count": 0, "audios": []any{}})
}

func (h *handler) savePreparedKeyboardButton(w http.ResponseWriter, r *http.Request, _ int64) {
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	if uid, err := strconv.ParseInt(strings.TrimSpace(values["user_id"]), 10, 64); err != nil || uid <= 0 {
		writeAPIError(w, http.StatusBadRequest, "USER_ID_INVALID")
		return
	}
	writeAPIOK(w, map[string]any{"id": "pkb_" + randomHexToken(8)})
}

func (h *handler) getManagedBotToken(w http.ResponseWriter, r *http.Request, _ int64) {
	values, err := requestValues(r)
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "BAD_REQUEST")
		return
	}
	uid, err := strconv.ParseInt(strings.TrimSpace(values["user_id"]), 10, 64)
	if err != nil || uid <= 0 {
		writeAPIError(w, http.StatusBadRequest, "USER_ID_INVALID")
		return
	}
	writeAPIOK(w, fmtManagedToken(uid))
}

func fmtManagedToken(uid int64) string {
	return strconv.FormatInt(uid, 10) + ":" + randomHexToken(16)
}
