// Package badges bundles the transparent adaptive vector TGS verification icons
// (Major and Hold) straight into the server binary. Embedding the .tgs bodies
// guarantees that third-party verification marks always resolve through
// messages.getCustomEmojiDocuments on any deployment without manual uploads.
package badges

import "embed"

// FS holds the bundled transparent verification badge .tgs files.
//
//go:embed major.tgs hold.tgs
var FS embed.FS

// SetID and SetAccessHash identify the bundled custom emoji set that owns the
// Major and Hold verification badges.
const (
	SetID         int64 = 920000000000007700
	SetAccessHash int64 = 6940395206555971326
	SetShortName        = "mtpsrv_badges"
	SetTitle            = "Verification Badges"
)

// Stable document IDs for the bundled transparent verification icons.
const (
	MajorDocumentID int64 = 920000000000007721
	HoldDocumentID  int64 = 920000000000007722
)

// Spec describes one bundled transparent verification badge custom emoji.
type Spec struct {
	Key        string
	Name       string
	File       string
	FileName   string
	DocumentID int64
	AccessHash int64
	Emoticon   string
	TextColor  bool
}

// All returns the canonical list of bundled transparent verification badges.
// Both Major and Hold use TextColor: true with a pure-white vector mask so
// Telegram renders them in classic blue inside chats and transparently adapts
// them on NFT Collectible profiles.
func All() []Spec {
	return []Spec{
		{
			Key:        "major",
			Name:       "Major",
			File:       "major.tgs",
			FileName:   "major.tgs",
			DocumentID: MajorDocumentID,
			AccessHash: 1122334455667788,
			Emoticon:   "\U0001f451", // 👑
			TextColor:  true,
		},
		{
			Key:        "hold",
			Name:       "Hold",
			File:       "hold.tgs",
			FileName:   "hold.tgs",
			DocumentID: HoldDocumentID,
			AccessHash: 2233445566778899,
			Emoticon:   "\U0001f48e", // 💎
			TextColor:  true,
		},
	}
}
