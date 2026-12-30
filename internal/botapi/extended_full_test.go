package botapi

import (
	"context"
	"net/http"
	"testing"

	"telesrv/internal/domain"
)

type fakeExtendedGateway struct {
	fakeBotAPIGateway
	verifiedPeer domain.Peer
	verifiedOn   bool
	verifiedDesc string
	inviteLink   string
	approvedUser int64
	declinedUser int64
	customTitle  string
	deletedIDs   []int
	stickerSet   domain.StickerSet
	stickerDocs  []domain.Document
}

func (f *fakeExtendedGateway) BotAPISetCustomVerification(_ context.Context, _ int64, peer domain.Peer, enabled bool, desc string) error {
	f.verifiedPeer, f.verifiedOn, f.verifiedDesc = peer, enabled, desc
	return nil
}

func (f *fakeExtendedGateway) BotAPIExportChatInviteLink(_ context.Context, _, _ int64) (string, error) {
	return "https://t.me/+exported", nil
}

func (f *fakeExtendedGateway) BotAPICreateChatInviteLink(_ context.Context, botID, _ int64, name string, expireDate, memberLimit int, createsJoinRequest bool) (domain.ChannelInvite, string, error) {
	return domain.ChannelInvite{
		AdminUserID: botID, Title: name, ExpireDate: expireDate, UsageLimit: memberLimit, RequestNeeded: createsJoinRequest,
	}, "https://t.me/+created", nil
}

func (f *fakeExtendedGateway) BotAPIEditChatInviteLink(_ context.Context, botID, _ int64, link, name string, _ bool, _ int, _ bool, _ int, _ bool, _, _ bool) (domain.ChannelInvite, string, error) {
	return domain.ChannelInvite{AdminUserID: botID, Title: name}, link, nil
}

func (f *fakeExtendedGateway) BotAPIRevokeChatInviteLink(_ context.Context, botID, _ int64, link string) (domain.ChannelInvite, string, error) {
	return domain.ChannelInvite{AdminUserID: botID, Revoked: true}, link, nil
}

func (f *fakeExtendedGateway) BotAPIApproveChatJoinRequest(_ context.Context, _, _, userID int64) error {
	f.approvedUser = userID
	return nil
}

func (f *fakeExtendedGateway) BotAPIDeclineChatJoinRequest(_ context.Context, _, _, userID int64) error {
	f.declinedUser = userID
	return nil
}

func (f *fakeExtendedGateway) BotAPISetChatAdministratorCustomTitle(_ context.Context, _, _, _ int64, title string) error {
	f.customTitle = title
	return nil
}

func (f *fakeExtendedGateway) BotAPIDeleteMessage(_ context.Context, _, _ int64, messageID int) (bool, error) {
	f.deletedIDs = append(f.deletedIDs, messageID)
	return true, nil
}

func (f *fakeExtendedGateway) BotAPISendChatAction(_ context.Context, _, _ int64, _ domain.BotAPIChatAction, _ int) (bool, error) {
	return true, nil
}

func (f *fakeExtendedGateway) BotAPIEditMessageCaption(_ context.Context, _, _ int64, _ int, _ string, _ []domain.MessageEntity, _ bool, _ *domain.MessageReplyMarkup) (domain.Message, error) {
	return domain.Message{}, nil
}

func (f *fakeExtendedGateway) BotAPIEditMessageReplyMarkup(_ context.Context, _, _ int64, _ int, _ *domain.MessageReplyMarkup) (domain.Message, error) {
	return domain.Message{}, nil
}

func (f *fakeExtendedGateway) BotAPIGetStickerSet(_ context.Context, name string) (domain.StickerSet, []domain.Document, error) {
	return domain.StickerSet{ShortName: name, Title: "Badges", Kind: domain.StickerSetKindEmoji}, f.stickerDocs, nil
}

func (f *fakeExtendedGateway) BotAPIGetCustomEmojiStickers(_ context.Context, _ []int64) ([]domain.Document, error) {
	return f.stickerDocs, nil
}

func (f *fakeExtendedGateway) BotAPISetStickerPosition(_ context.Context, _, _ int64, _ int) error {
	return nil
}

func (f *fakeExtendedGateway) BotAPIDeleteStickerFromSet(_ context.Context, _, _ int64) error {
	return nil
}

func (f *fakeExtendedGateway) BotAPISetStickerSetTitle(_ context.Context, _ int64, _, _ string) error {
	return nil
}

func (f *fakeExtendedGateway) BotAPIDeleteStickerSet(_ context.Context, _ int64, _ string) error {
	return nil
}

func TestExtendedBotAPIMethods(t *testing.T) {
	bots := &fakeBotAPIBots{profile: domain.BotProfile{BotUserID: 2001, TokenSecret: "sec"}}
	gw := &fakeExtendedGateway{
		stickerDocs: []domain.Document{{ID: 920000000000007701, MimeType: "application/x-tgsticker"}},
	}
	routes := (&handler{bots: bots, gateway: gw}).routes()

	// verifyUser
	rec := performBotAPIRequest(t, routes, bots.profile, "verifyUser", `{"user_id":55,"custom_description":"Major Hold"}`)
	if rec.Code != http.StatusOK || !gw.verifiedOn || gw.verifiedPeer.ID != 55 || gw.verifiedDesc != "Major Hold" {
		t.Fatalf("verifyUser failed: code=%d body=%s gw=%+v", rec.Code, rec.Body.String(), gw)
	}
	// removeUserVerification
	rec = performBotAPIRequest(t, routes, bots.profile, "removeUserVerification", `{"user_id":55}`)
	if rec.Code != http.StatusOK || gw.verifiedOn {
		t.Fatalf("removeUserVerification failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	// createChatInviteLink
	rec = performBotAPIRequest(t, routes, bots.profile, "createChatInviteLink", `{"chat_id":-100123,"name":"VIP"}`)
	if rec.Code != http.StatusOK || !containsString(rec.Body.String(), "https://t.me/+created") {
		t.Fatalf("createChatInviteLink failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	// approveChatJoinRequest & declineChatJoinRequest
	rec = performBotAPIRequest(t, routes, bots.profile, "approveChatJoinRequest", `{"chat_id":-100123,"user_id":77}`)
	if rec.Code != http.StatusOK || gw.approvedUser != 77 {
		t.Fatalf("approveChatJoinRequest failed: code=%d", rec.Code)
	}
	rec = performBotAPIRequest(t, routes, bots.profile, "declineChatJoinRequest", `{"chat_id":-100123,"user_id":88}`)
	if rec.Code != http.StatusOK || gw.declinedUser != 88 {
		t.Fatalf("declineChatJoinRequest failed: code=%d", rec.Code)
	}
	// deleteMessages
	rec = performBotAPIRequest(t, routes, bots.profile, "deleteMessages", `{"chat_id":55,"message_ids":[10,11,12]}`)
	if rec.Code != http.StatusOK || len(gw.deletedIDs) != 3 {
		t.Fatalf("deleteMessages failed: code=%d deleted=%v", rec.Code, gw.deletedIDs)
	}
	// getStickerSet & getCustomEmojiStickers
	rec = performBotAPIRequest(t, routes, bots.profile, "getStickerSet", `{"name":"mtpsrv_badges"}`)
	if rec.Code != http.StatusOK || !containsString(rec.Body.String(), "920000000000007701") {
		t.Fatalf("getStickerSet failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = performBotAPIRequest(t, routes, bots.profile, "getCustomEmojiStickers", `{"custom_emoji_ids":["920000000000007701"]}`)
	if rec.Code != http.StatusOK || !containsString(rec.Body.String(), "920000000000007701") {
		t.Fatalf("getCustomEmojiStickers failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	// answerInlineQuery
	rec = performBotAPIRequest(t, routes, bots.profile, "answerInlineQuery", `{"inline_query_id":"q1","results":[]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("answerInlineQuery failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
}
