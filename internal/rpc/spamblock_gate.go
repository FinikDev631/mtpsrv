package rpc

import (
	"context"

	"github.com/iamxvbaba/td/tgerr"

	"telesrv/internal/domain"
)

// checkSpamBlockSend enforces 3-level Telegram SpamBlock rules on outgoing
// messages and media:
//   - Saved Messages (self), system accounts (777000, @SpamBot, @BotFather, ...)
//     are ALWAYS allowed so restricted users can check @SpamBot.
//   - Level 1 (Soft): blocks initiating DMs to non-contacts only (400 PEER_FLOOD);
//     mutual contacts and public groups remain allowed.
//   - Level 2 (Standard Telegram): blocks DMs to non-contacts AND posting in
//     channels/groups where sender is not creator/admin (400 PEER_FLOOD).
//   - Level 3 (Strict): blocks ALL outgoing messages/media to any user or group
//     except Saved Messages and system bots like @SpamBot (400 PEER_FLOOD).
func (r *Router) checkSpamBlockSend(ctx context.Context, senderID int64, peer domain.Peer) error {
	if r == nil || r.deps.SpamBlock == nil || senderID <= 0 {
		return nil
	}
	if domain.IsSystemUserID(senderID) {
		return nil
	}
	level := 0
	if lvlChecker, ok := r.deps.SpamBlock.(interface {
		SpamBlockLevel(ctx context.Context, userID int64) (int, error)
	}); ok {
		var err error
		level, err = lvlChecker.SpamBlockLevel(ctx, senderID)
		if err != nil || level <= 0 {
			return nil
		}
	} else {
		blocked, err := r.deps.SpamBlock.IsSpamBlocked(ctx, senderID)
		if err != nil || !blocked {
			return nil
		}
		level = 2
	}

	switch peer.Type {
	case domain.PeerTypeUser:
		if peer.ID == senderID || domain.IsSystemUserID(peer.ID) {
			return nil
		}
		// Level 3 blocks every peer except Saved Messages & system bots (@SpamBot).
		if level >= 3 {
			return tgerr.New(400, "PEER_FLOOD")
		}
		// Levels 1 & 2 allow bots and mutual contacts.
		if r.deps.Users != nil {
			if target, found, uerr := r.deps.Users.ByID(ctx, senderID, peer.ID); uerr == nil && found && target.Bot {
				return nil
			}
		}
		if r.deps.Contacts != nil {
			if list, _, cerr := r.deps.Contacts.GetContacts(ctx, senderID, 0); cerr == nil {
				for _, c := range list.Contacts {
					if c.User.ID == peer.ID && c.Mutual {
						return nil
					}
				}
			}
		}
		return tgerr.New(400, "PEER_FLOOD")
	case domain.PeerTypeChannel:
		// Level 1 (Soft) allows writing in groups/channels.
		if level <= 1 {
			return nil
		}
		// Level 3 blocks even groups/channels where sender is admin.
		if level >= 3 {
			return tgerr.New(400, "PEER_FLOOD")
		}
		if r.deps.Channels != nil {
			if view, cerr := r.deps.Channels.ResolveChannel(ctx, senderID, peer.ID); cerr == nil {
				if view.Self.Role == domain.ChannelRoleCreator || view.Self.Role == domain.ChannelRoleAdmin {
					return nil
				}
			}
		}
		return tgerr.New(400, "PEER_FLOOD")
	default:
		return nil
	}
}
