package files

import (
	"context"
	"testing"

	"telesrv/internal/domain"
)

func TestUploadCustomBadgeFromSVG(t *testing.T) {
	ctx := context.Background()
	media := newFakeMediaStore()
	blobs, err := NewLocalFS(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(media, blobs, 2)

	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M12 2 L22 12 L12 22 L2 12 Z M12 7 L17 12 L12 17 L7 12 Z"/></svg>`
	doc, err := svc.UploadCustomBadge(ctx, "VIP", "vip.svg", []byte(svg), true)
	if err != nil {
		t.Fatalf("UploadCustomBadge(svg): %v", err)
	}
	if doc.ID <= 0 || doc.MimeType != "application/x-tgsticker" || !doc.IsCustomEmoji() {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	var gotTextColor bool
	for _, attr := range doc.Attributes {
		if attr.Kind == domain.DocAttrCustomEmoji {
			gotTextColor = attr.TextColor
		}
	}
	if !gotTextColor {
		t.Fatalf("expected TextColor=true on adaptive custom badge")
	}
}
