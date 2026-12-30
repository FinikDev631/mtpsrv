package rpc

import (
	"context"
	"errors"

	"telesrv/internal/domain"
)

// botapi_extended.go wires the extended Bot API gateway interfaces onto real
// mtpsrv services: third-party bot verification (verifyUser / verifyChat /
// removeUserVerification / removeChatVerification), chat invite links, join
// requests, administrator custom titles, sticker sets, and owned Star Gifts.

var (
	errBotAPIStickerSetUnsupported = errors.New("STICKERSET_INVALID")
	errBotAPIStickerSetNotFound    = errors.New("STICKERSET_INVALID")
	errBotAPIStickerNotFound       = errors.New("STICKER_INVALID")
)

func (r *Router) botAPIInviteLink(invite domain.ChannelInvite) string {
	return publicLinkWithBaseURL(r.cfg.PublicBaseURL, "+"+invite.Hash)
}

// BotAPISetCustomVerification powers verifyUser, verifyChat,
// removeUserVerification and removeChatVerification through BotVerifications.
func (r *Router) BotAPISetCustomVerification(ctx context.Context, botID int64, peer domain.Peer, enabled bool, customDescription string) error {
	if r == nil || r.deps.BotVerifications == nil || botID <= 0 {
		return errors.New("BOT_VERIFIER_FORBIDDEN")
	}
	req := domain.SetCustomVerificationRequest{
		VerifierBotID:     botID,
		Peer:              peer,
		Enabled:           enabled,
		CustomDescription: customDescription,
		CallerUserID:      botID,
	}
	if err := req.Validate(); err != nil {
		return setCustomVerificationErr(err)
	}
	_, err := r.deps.BotVerifications.SetCustomVerification(ctx, req)
	if err != nil {
		return setCustomVerificationErr(err)
	}
	return nil
}

// BotAPIExportChatInviteLink implements exportChatInviteLink.
func (r *Router) BotAPIExportChatInviteLink(ctx context.Context, botID, chatID int64) (string, error) {
	channelID, ok := botAPIRequireChannelPeer(chatID)
	if r == nil || r.deps.Channels == nil || botID == 0 || !ok {
		return "", errors.New("CHAT_ID_INVALID")
	}
	res, err := r.deps.Channels.ExportInvite(ctx, botID, domain.ExportChannelInviteRequest{
		UserID:                botID,
		ChannelID:             channelID,
		LegacyRevokePermanent: true,
		Date:                  int(r.clock.Now().Unix()),
	})
	if err != nil {
		return "", channelInviteErr(err)
	}
	return r.botAPIInviteLink(res.Invite), nil
}

// BotAPICreateChatInviteLink implements createChatInviteLink.
func (r *Router) BotAPICreateChatInviteLink(ctx context.Context, botID, chatID int64, name string, expireDate, memberLimit int, createsJoinRequest bool) (domain.ChannelInvite, string, error) {
	channelID, ok := botAPIRequireChannelPeer(chatID)
	if r == nil || r.deps.Channels == nil || botID == 0 || !ok {
		return domain.ChannelInvite{}, "", errors.New("CHAT_ID_INVALID")
	}
	res, err := r.deps.Channels.ExportInvite(ctx, botID, domain.ExportChannelInviteRequest{
		UserID:        botID,
		ChannelID:     channelID,
		Title:         name,
		RequestNeeded: createsJoinRequest,
		ExpireDate:    expireDate,
		UsageLimit:    memberLimit,
		Date:          int(r.clock.Now().Unix()),
	})
	if err != nil {
		return domain.ChannelInvite{}, "", channelInviteErr(err)
	}
	return res.Invite, r.botAPIInviteLink(res.Invite), nil
}

// BotAPIEditChatInviteLink implements editChatInviteLink.
func (r *Router) BotAPIEditChatInviteLink(ctx context.Context, botID, chatID int64, inviteLink, name string, hasName bool, expireDate int, hasExpire bool, memberLimit int, hasLimit bool, createsJoinRequest, hasJoinRequest bool) (domain.ChannelInvite, string, error) {
	channelID, ok := botAPIRequireChannelPeer(chatID)
	if r == nil || r.deps.Channels == nil || botID == 0 || !ok {
		return domain.ChannelInvite{}, "", errors.New("CHAT_ID_INVALID")
	}
	hash, err := channelInviteHashFromLink(inviteLink)
	if err != nil {
		return domain.ChannelInvite{}, "", err
	}
	res, err := r.deps.Channels.EditExportedInvite(ctx, botID, domain.EditChannelInviteRequest{
		UserID:           botID,
		ChannelID:        channelID,
		Hash:             hash,
		HasTitle:         hasName,
		Title:            name,
		HasExpireDate:    hasExpire,
		ExpireDate:       expireDate,
		HasUsageLimit:    hasLimit,
		UsageLimit:       memberLimit,
		HasRequestNeeded: hasJoinRequest,
		RequestNeeded:    createsJoinRequest,
		Date:             int(r.clock.Now().Unix()),
	})
	if err != nil {
		return domain.ChannelInvite{}, "", channelInviteErr(err)
	}
	return res.Invite, r.botAPIInviteLink(res.Invite), nil
}

// BotAPIRevokeChatInviteLink implements revokeChatInviteLink.
func (r *Router) BotAPIRevokeChatInviteLink(ctx context.Context, botID, chatID int64, inviteLink string) (domain.ChannelInvite, string, error) {
	channelID, ok := botAPIRequireChannelPeer(chatID)
	if r == nil || r.deps.Channels == nil || botID == 0 || !ok {
		return domain.ChannelInvite{}, "", errors.New("CHAT_ID_INVALID")
	}
	hash, err := channelInviteHashFromLink(inviteLink)
	if err != nil {
		return domain.ChannelInvite{}, "", err
	}
	res, err := r.deps.Channels.EditExportedInvite(ctx, botID, domain.EditChannelInviteRequest{
		UserID:    botID,
		ChannelID: channelID,
		Hash:      hash,
		Revoked:   true,
		Date:      int(r.clock.Now().Unix()),
	})
	if err != nil {
		return domain.ChannelInvite{}, "", channelInviteErr(err)
	}
	return res.Invite, r.botAPIInviteLink(res.Invite), nil
}

// BotAPIApproveChatJoinRequest implements approveChatJoinRequest.
func (r *Router) BotAPIApproveChatJoinRequest(ctx context.Context, botID, chatID, userID int64) error {
	channelID, ok := botAPIRequireChannelPeer(chatID)
	if r == nil || r.deps.Channels == nil || botID == 0 || !ok {
		return errors.New("CHAT_ID_INVALID")
	}
	_, err := r.deps.Channels.HideChatJoinRequest(ctx, botID, domain.HideChannelJoinRequestRequest{
		UserID:       botID,
		ChannelID:    channelID,
		TargetUserID: userID,
		Approved:     true,
		Date:         int(r.clock.Now().Unix()),
	})
	return botAPIChatError(err)
}

// BotAPIDeclineChatJoinRequest implements declineChatJoinRequest.
func (r *Router) BotAPIDeclineChatJoinRequest(ctx context.Context, botID, chatID, userID int64) error {
	channelID, ok := botAPIRequireChannelPeer(chatID)
	if r == nil || r.deps.Channels == nil || botID == 0 || !ok {
		return errors.New("CHAT_ID_INVALID")
	}
	_, err := r.deps.Channels.HideChatJoinRequest(ctx, botID, domain.HideChannelJoinRequestRequest{
		UserID:       botID,
		ChannelID:    channelID,
		TargetUserID: userID,
		Approved:     false,
		Date:         int(r.clock.Now().Unix()),
	})
	return botAPIChatError(err)
}

// BotAPISetChatAdministratorCustomTitle updates an administrator's custom rank.
func (r *Router) BotAPISetChatAdministratorCustomTitle(ctx context.Context, botID, chatID, userID int64, customTitle string) error {
	channelID, ok := botAPIRequireChannelPeer(chatID)
	if r == nil || r.deps.Channels == nil || botID == 0 || !ok {
		return errors.New("CHAT_ID_INVALID")
	}
	member, err := r.deps.Channels.GetParticipant(ctx, botID, channelID, userID)
	if err != nil {
		return botAPIChatError(err)
	}
	_, err = r.deps.Channels.EditAdmin(ctx, botID, domain.EditChannelAdminRequest{
		UserID:      botID,
		ChannelID:   channelID,
		MemberID:    userID,
		AdminRights: member.AdminRights,
		RankSet:     true,
		Rank:        customTitle,
		Date:        int(r.clock.Now().Unix()),
	})
	return botAPIChatError(err)
}

// BotAPIGetStickerSet resolves a sticker set by short name.
func (r *Router) BotAPIGetStickerSet(ctx context.Context, name string) (domain.StickerSet, []domain.Document, error) {
	if r == nil || r.deps.Files == nil {
		return domain.StickerSet{}, nil, errBotAPIStickerSetUnsupported
	}
	set, docs, found, err := r.deps.Files.ResolveStickerSet(ctx, domain.StickerSetRef{
		Kind:      domain.StickerSetRefByShortName,
		ShortName: name,
	})
	if err != nil {
		return domain.StickerSet{}, nil, err
	}
	if !found {
		return domain.StickerSet{}, nil, errBotAPIStickerSetNotFound
	}
	return set, docs, nil
}

// BotAPIGetCustomEmojiStickers resolves custom-emoji documents by id.
func (r *Router) BotAPIGetCustomEmojiStickers(ctx context.Context, ids []int64) ([]domain.Document, error) {
	if r == nil || r.deps.Files == nil {
		return nil, errBotAPIStickerSetUnsupported
	}
	if len(ids) == 0 {
		return nil, nil
	}
	return r.deps.Files.GetDocuments(ctx, ids)
}

func (r *Router) botAPIStickerAccessHash(ctx context.Context, documentID int64) (int64, error) {
	docs, err := r.deps.Files.GetDocuments(ctx, []int64{documentID})
	if err != nil {
		return 0, err
	}
	for _, doc := range docs {
		if doc.ID == documentID {
			return doc.AccessHash, nil
		}
	}
	return 0, errBotAPIStickerNotFound
}

// BotAPISetStickerPosition moves a sticker inside its set.
func (r *Router) BotAPISetStickerPosition(ctx context.Context, botID, documentID int64, position int) error {
	if r == nil || r.deps.Files == nil {
		return errBotAPIStickerSetUnsupported
	}
	accessHash, err := r.botAPIStickerAccessHash(ctx, documentID)
	if err != nil {
		return err
	}
	_, _, err = r.deps.Files.ChangeStickerPosition(ctx, botID, documentID, accessHash, position)
	return err
}

// BotAPIDeleteStickerFromSet removes a sticker from its set.
func (r *Router) BotAPIDeleteStickerFromSet(ctx context.Context, botID, documentID int64) error {
	if r == nil || r.deps.Files == nil {
		return errBotAPIStickerSetUnsupported
	}
	accessHash, err := r.botAPIStickerAccessHash(ctx, documentID)
	if err != nil {
		return err
	}
	_, _, err = r.deps.Files.RemoveStickerFromSet(ctx, botID, documentID, accessHash)
	return err
}

// BotAPISetStickerSetTitle renames a bot-owned sticker set.
func (r *Router) BotAPISetStickerSetTitle(ctx context.Context, botID int64, name, title string) error {
	if r == nil || r.deps.Files == nil {
		return errBotAPIStickerSetUnsupported
	}
	_, _, err := r.deps.Files.RenameStickerSet(ctx, botID, domain.StickerSetRef{
		Kind:      domain.StickerSetRefByShortName,
		ShortName: name,
	}, title)
	return err
}

// BotAPIDeleteStickerSet deletes a bot-owned sticker set.
func (r *Router) BotAPIDeleteStickerSet(ctx context.Context, botID int64, name string) error {
	if r == nil || r.deps.Files == nil {
		return errBotAPIStickerSetUnsupported
	}
	_, err := r.deps.Files.DeleteStickerSet(ctx, botID, domain.StickerSetRef{
		Kind:      domain.StickerSetRefByShortName,
		ShortName: name,
	})
	return err
}

// BotAPIGetSavedGifts lists saved Star Gifts for a user or channel peer.
func (r *Router) BotAPIGetSavedGifts(ctx context.Context, _ int64, peer domain.Peer, offset string, limit int) (domain.SavedStarGiftPage, error) {
	if r == nil || r.deps.Gifts == nil {
		return domain.SavedStarGiftPage{}, nil
	}
	return r.deps.Gifts.ListSaved(ctx, peer, true, offset, limit)
}
