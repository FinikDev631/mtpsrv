package files

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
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

func TestUploadCustomBadgeFromPNGWithAutoBgRemoval(t *testing.T) {
	ctx := context.Background()
	media := newFakeMediaStore()
	blobs, err := NewLocalFS(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(media, blobs, 2)

	// Build a 128x128 opaque PNG: white background, purple ring (outer circle + white inner cutout).
	img := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	purple := color.NRGBA{R: 120, G: 70, B: 230, A: 255}
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			dx, dy := x-64, y-64
			d2 := dx*dx + dy*dy
			if d2 <= 42*42 && d2 >= 18*18 {
				img.SetNRGBA(x, y, purple)
			} else {
				img.SetNRGBA(x, y, white)
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}

	doc, err := svc.UploadCustomBadge(ctx, "Ring", "ring.png", buf.Bytes(), true)
	if err != nil {
		t.Fatalf("UploadCustomBadge(png): %v", err)
	}
	if doc.ID <= 0 || doc.MimeType != "application/x-tgsticker" || !doc.IsCustomEmoji() {
		t.Fatalf("unexpected png badge doc: %+v", doc)
	}
	if doc.Size <= 0 || doc.Size > 64*1024 {
		t.Fatalf("unexpected generated TGS size: %d bytes", doc.Size)
	}
}
