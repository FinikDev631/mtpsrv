package files

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"

	"telesrv/internal/domain"
	"telesrv/internal/seed/badges"
)

// VerificationBadgesSeedStats reports the bundled Major/Hold custom emoji seed
// outcome.
type VerificationBadgesSeedStats struct {
	Imported int
	Skipped  int
}

// SeedVerificationBadges imports the bundled transparent Major and Hold
// verification badge custom emojis straight from the server binary. Like
// SeedFreezeEmoji, the import is idempotent: documents whose metadata and blob
// are already persisted are left untouched.
func (s *Service) SeedVerificationBadges(ctx context.Context) (VerificationBadgesSeedStats, error) {
	var stats VerificationBadgesSeedStats
	specs := badges.All()
	now := int(time.Now().Unix())

	docs := make([]domain.Document, 0, len(specs))
	docIDs := make([]int64, 0, len(specs))
	packs := make([]domain.StickerPack, 0, len(specs))
	anyImported := false

	for _, spec := range specs {
		body, err := badges.FS.ReadFile(spec.File)
		if err != nil {
			return stats, fmt.Errorf("read bundled badge %s: %w", spec.Key, err)
		}
		if len(body) == 0 || !validTGS(body) {
			return stats, fmt.Errorf("bundled badge %s is not a valid TGS animation", spec.Key)
		}
		locationKey := fmt.Sprintf("doc:%d", spec.DocumentID)
		docIDs = append(docIDs, spec.DocumentID)
		packs = append(packs, domain.StickerPack{
			Emoticon:    spec.Emoticon,
			DocumentIDs: []int64{spec.DocumentID},
		})

		h := sha256.New()
		h.Write(body)
		if spec.TextColor {
			h.Write([]byte{1})
		} else {
			h.Write([]byte{0})
		}
		sum := h.Sum(nil)
		wantRef := append([]byte(nil), sum[:16]...)

		if existing, found, err := s.media.GetDocument(ctx, spec.DocumentID); err != nil {
			return stats, err
		} else if found && existing.ID == spec.DocumentID && existing.IsCustomEmoji() &&
			documentIsTextColorEmoji(existing) == spec.TextColor &&
			existing.Size == int64(len(body)) && string(existing.FileReference) == string(wantRef) {
			if _, _, err := s.media.GetFileBlob(ctx, locationKey); err == nil {
				docs = append(docs, existing)
				stats.Skipped++
				continue
			}
		}

		attrs := []domain.DocumentAttribute{
			{Kind: domain.DocAttrImageSize, W: 512, H: 512},
			{
				Kind:                 domain.DocAttrCustomEmoji,
				Alt:                  spec.Emoticon,
				TextColor:            spec.TextColor,
				StickerSetID:         badges.SetID,
				StickerSetAccessHash: badges.SetAccessHash,
			},
			{Kind: domain.DocAttrFilename, FileName: spec.FileName},
		}
		doc := domain.Document{
			ID:            spec.DocumentID,
			AccessHash:    spec.AccessHash,
			FileReference: wantRef,
			Date:          now,
			MimeType:      "application/x-tgsticker",
			Size:          int64(len(body)),
			DCID:          s.dc,
			Attributes:    attrs,
		}

		objectKey, err := s.blobs.Put(ctx, body)
		if err != nil {
			return stats, fmt.Errorf("store badge blob %s: %w", spec.Key, err)
		}
		if err := s.media.PutFileBlob(ctx, domain.FileBlob{
			LocationKey: locationKey,
			Backend:     domain.MediaBackend(s.blobs.Name()),
			ObjectKey:   objectKey,
			Size:        int64(len(body)),
			MimeType:    "application/x-tgsticker",
		}); err != nil {
			return stats, fmt.Errorf("put badge file blob %s: %w", spec.Key, err)
		}
		s.prewarmSmallBlob(objectKey, body)

		if err := s.media.PutDocument(ctx, doc); err != nil {
			return stats, fmt.Errorf("put badge document %s: %w", spec.Key, err)
		}
		docs = append(docs, doc)
		stats.Imported++
		anyImported = true
	}

	if anyImported {
		set := domain.StickerSet{
			ID:          badges.SetID,
			AccessHash:  badges.SetAccessHash,
			ShortName:   badges.SetShortName,
			Title:       badges.SetTitle,
			Count:       len(docIDs),
			Hash:        77217722,
			Kind:        domain.StickerSetKindEmoji,
			Animated:    true,
			Emojis:      true,
			SortOrder:   100001,
			DocumentIDs: docIDs,
			Packs:       packs,
		}
		if err := s.media.PutStickerSet(ctx, set); err != nil {
			return stats, fmt.Errorf("put badges sticker set: %w", err)
		}
		s.stickerSetCache.put(set, docs)
	}
	return stats, nil
}
