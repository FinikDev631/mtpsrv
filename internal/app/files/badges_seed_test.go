package files

import (
	"context"
	"fmt"
	"testing"

	"telesrv/internal/domain"
	"telesrv/internal/seed/badges"
)

func TestSeedVerificationBadgesImportsAndIsIdempotent(t *testing.T) {
	ctx := context.Background()
	media := newFakeMediaStore()
	blobs, err := NewLocalFS(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(media, blobs, 2)

	stats, err := svc.SeedVerificationBadges(ctx)
	if err != nil {
		t.Fatalf("first SeedVerificationBadges: %v", err)
	}
	wantCount := len(badges.All())
	if stats.Imported != wantCount || stats.Skipped != 0 {
		t.Fatalf("first stats = %+v, want Imported=%d Skipped=0", stats, wantCount)
	}

	for _, spec := range badges.All() {
		doc, found, err := media.GetDocument(ctx, spec.DocumentID)
		if err != nil || !found {
			t.Fatalf("document %s (%d): found=%v err=%v", spec.Key, spec.DocumentID, found, err)
		}
		if !doc.IsCustomEmoji() {
			t.Fatalf("document %s is not marked as custom emoji", spec.Key)
		}
		if doc.MimeType != "application/x-tgsticker" {
			t.Fatalf("document %s mime=%q, want application/x-tgsticker", spec.Key, doc.MimeType)
		}
		var sawTextColor, sawImageSize bool
		for _, attr := range doc.Attributes {
			if attr.Kind == domain.DocAttrCustomEmoji {
				sawTextColor = attr.TextColor
			}
			if attr.Kind == domain.DocAttrImageSize && attr.W == 512 && attr.H == 512 {
				sawImageSize = true
			}
		}
		if sawTextColor != spec.TextColor {
			t.Fatalf("document %s TextColor=%v, want %v", spec.Key, sawTextColor, spec.TextColor)
		}
		if !sawImageSize {
			t.Fatalf("document %s missing 512x512 image size attribute", spec.Key)
		}
		if _, _, err := media.GetFileBlob(ctx, fmt.Sprintf("doc:%d", spec.DocumentID)); err != nil {
			t.Fatalf("blob for %s missing: %v", spec.Key, err)
		}
	}

	second, err := svc.SeedVerificationBadges(ctx)
	if err != nil {
		t.Fatalf("second SeedVerificationBadges: %v", err)
	}
	if second.Imported != 0 || second.Skipped != wantCount {
		t.Fatalf("second stats = %+v, want Imported=0 Skipped=%d", second, wantCount)
	}
}
