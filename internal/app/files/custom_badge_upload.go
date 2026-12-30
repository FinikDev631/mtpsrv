package files

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"telesrv/internal/domain"
	"telesrv/internal/seed/badges"
)

// UploadCustomBadge stores a user-uploaded .tgs or .svg verification badge as a
// 512x512 custom emoji document in the bundled mtpsrv_badges set.
// When raw is an SVG document, its <path d="..."> contours are converted into a
// valid gzipped Lottie .tgs with Even-Odd fill rule (transparent cutouts) and a
// pure-white mask (when textColor=true) so Telegram adapts it on NFT profiles.
func (s *Service) UploadCustomBadge(ctx context.Context, name, fileName string, raw []byte, textColor bool) (domain.Document, error) {
	if s == nil || s.media == nil || s.blobs == nil {
		return domain.Document{}, fmt.Errorf("files service is not configured")
	}
	if len(raw) == 0 {
		return domain.Document{}, fmt.Errorf("empty badge file")
	}
	if len(raw) > 2*1024*1024 {
		return domain.Document{}, fmt.Errorf("badge file exceeds 2 MB limit")
	}

	var tgsBody []byte
	var err error
	lowerName := strings.ToLower(strings.TrimSpace(fileName))
	trimmed := bytes.TrimSpace(raw)
	if len(raw) >= 2 && raw[0] == 0x1f && raw[1] == 0x8b {
		if !validTGS(raw) {
			return domain.Document{}, fmt.Errorf("uploaded .tgs file is not a valid Telegram Lottie animation")
		}
		tgsBody = raw
	} else if isPNG(raw) || strings.HasSuffix(lowerName, ".png") {
		tgsBody, err = convertPNGToTGS(raw, name, textColor)
		if err != nil {
			return domain.Document{}, fmt.Errorf("convert PNG to TGS: %w", err)
		}
	} else if strings.HasSuffix(lowerName, ".svg") || bytes.Contains(trimmed, []byte("<svg")) || bytes.Contains(trimmed, []byte("<path")) {
		tgsBody, err = convertSVGToTGS(string(trimmed), name, textColor)
		if err != nil {
			return domain.Document{}, fmt.Errorf("convert SVG to TGS: %w", err)
		}
	} else {
		return domain.Document{}, fmt.Errorf("unsupported badge format: upload a .png, .svg, or .tgs file")
	}

	if !validTGS(tgsBody) {
		return domain.Document{}, fmt.Errorf("generated TGS failed validation")
	}

	docID := nextCustomBadgeDocID()
	accessHash := randomPositiveInt64()
	locationKey := fmt.Sprintf("doc:%d", docID)
	sum := sha256.Sum256(tgsBody)
	fileRef := append([]byte(nil), sum[:16]...)
	safeName := sanitizeBadgeFileName(name)

	doc := domain.Document{
		ID:            docID,
		AccessHash:    accessHash,
		FileReference: fileRef,
		Date:          int(time.Now().Unix()),
		MimeType:      "application/x-tgsticker",
		Size:          int64(len(tgsBody)),
		DCID:          s.dc,
		Attributes: []domain.DocumentAttribute{
			{Kind: domain.DocAttrImageSize, W: 512, H: 512},
			{
				Kind:                 domain.DocAttrCustomEmoji,
				Alt:                  "\u2728", // ✨
				TextColor:            textColor,
				StickerSetID:         badges.SetID,
				StickerSetAccessHash: badges.SetAccessHash,
			},
			{Kind: domain.DocAttrFilename, FileName: safeName + ".tgs"},
		},
	}

	objectKey, err := s.blobs.Put(ctx, tgsBody)
	if err != nil {
		return domain.Document{}, fmt.Errorf("store badge blob: %w", err)
	}
	if err := s.media.PutFileBlob(ctx, domain.FileBlob{
		LocationKey: locationKey,
		Backend:     domain.MediaBackend(s.blobs.Name()),
		ObjectKey:   objectKey,
		Size:        int64(len(tgsBody)),
		MimeType:    "application/x-tgsticker",
	}); err != nil {
		return domain.Document{}, fmt.Errorf("put badge file blob: %w", err)
	}
	s.prewarmSmallBlob(objectKey, tgsBody)
	if err := s.media.PutDocument(ctx, doc); err != nil {
		return domain.Document{}, fmt.Errorf("put badge document: %w", err)
	}
	return doc, nil
}

func nextCustomBadgeDocID() int64 {
	// Distinct 92000000000001xxxx.. range so it never collides with built-in Major/Hold.
	var b [4]byte
	_, _ = rand.Read(b[:])
	rnd := int64(binary.BigEndian.Uint32(b[:])) % 1000000
	return 920000000000100000 + (time.Now().UnixMilli()%100000)*1000 + rnd%1000
}

func randomPositiveInt64() int64 {
	var b [8]byte
	_, _ = rand.Read(b[:])
	v := int64(binary.BigEndian.Uint64(b[:]) & 0x7fffffffffffffff)
	if v == 0 {
		return 1
	}
	return v
}

func sanitizeBadgeFileName(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "custom_badge"
	}
	return b.String()
}

// ---------------------------------------------------------------------------
// Minimal, pure-Go SVG <path> -> 512x512 Telegram Lottie (.tgs) converter
// ---------------------------------------------------------------------------

var (
	svgViewBoxRE = regexp.MustCompile(`viewBox\s*=\s*["']([^"']+)["']`)
	svgPathDRE   = regexp.MustCompile(`<path\b[^>]*\bd\s*=\s*["']([^"']+)["']`)
	svgTokenRE   = regexp.MustCompile(`[MmLlHhVvCcQqZz]|[-+]?(?:\d*\.\d+|\d+)(?:[eE][-+]?\d+)?`)
)

type cubicSeg struct {
	p0, c1, c2, p3 [2]float64
}

func convertSVGToTGS(svgText, name string, textColor bool) ([]byte, error) {
	matches := svgPathDRE.FindAllStringSubmatch(svgText, -1)
	if len(matches) == 0 {
		return nil, fmt.Errorf("SVG contains no <path d=...> elements")
	}

	var subpaths [][]cubicSeg
	for _, m := range matches {
		sp := parseSVGPathSubpaths(m[1])
		subpaths = append(subpaths, sp...)
	}
	if len(subpaths) == 0 {
		return nil, fmt.Errorf("could not parse any closed contours from SVG paths")
	}

	// Compute bounding box (prefer viewBox if present, otherwise tight path bounds).
	minX, maxX := math.Inf(1), math.Inf(-1)
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, sp := range subpaths {
		for _, seg := range sp {
			for _, pt := range [][2]float64{seg.p0, seg.c1, seg.c2, seg.p3} {
				if pt[0] < minX {
					minX = pt[0]
				}
				if pt[0] > maxX {
					maxX = pt[0]
				}
				if pt[1] < minY {
					minY = pt[1]
				}
				if pt[1] > maxY {
					maxY = pt[1]
				}
			}
		}
	}
	cx := (minX + maxX) / 2.0
	cy := (minY + maxY) / 2.0
	span := math.Max(maxX-minX, maxY-minY)
	if span <= 1e-6 {
		return nil, fmt.Errorf("SVG path has zero size")
	}
	scale := 464.0 / span

	items := make([]map[string]any, 0, len(subpaths)+2)
	for idx, sp := range subpaths {
		n := len(sp)
		verts := make([][2]float64, n)
		inT := make([][2]float64, n)
		outT := make([][2]float64, n)
		xf := func(pt [2]float64) [2]float64 {
			return [2]float64{
				math.Round((pt[0]-cx)*scale*100) / 100,
				math.Round((pt[1]-cy)*scale*100) / 100,
			}
		}
		for k := 0; k < n; k++ {
			p0 := xf(sp[k].p0)
			c1 := xf(sp[k].c1)
			prev := sp[(k-1+n)%n]
			prevC2 := xf(prev.c2)
			verts[k] = p0
			outT[k] = [2]float64{
				math.Round((c1[0]-p0[0])*100) / 100,
				math.Round((c1[1]-p0[1])*100) / 100,
			}
			inT[k] = [2]float64{
				math.Round((prevC2[0]-p0[0])*100) / 100,
				math.Round((prevC2[1]-p0[1])*100) / 100,
			}
		}
		items = append(items, map[string]any{
			"ty": "sh",
			"d":  1,
			"ks": map[string]any{
				"a": 0,
				"k": map[string]any{"c": true, "v": verts, "i": inT, "o": outT},
			},
			"nm": fmt.Sprintf("Path %d", idx+1),
		})
	}

	fillColor := []float64{0.1686, 0.5294, 0.9725, 1.0}
	if textColor {
		fillColor = []float64{1.0, 1.0, 1.0, 1.0}
	}
	items = append(items,
		map[string]any{
			"ty": "fl",
			"c":  map[string]any{"a": 0, "k": fillColor},
			"o":  map[string]any{"a": 0, "k": 100},
			"r":  2, // Even-Odd transparent cutout
			"bm": 0,
			"nm": "Fill",
		},
		map[string]any{
			"ty": "tr",
			"p":  map[string]any{"a": 0, "k": []int{0, 0}},
			"a":  map[string]any{"a": 0, "k": []int{0, 0}},
			"s":  map[string]any{"a": 0, "k": []int{100, 100}},
			"r":  map[string]any{"a": 0, "k": 0},
			"o":  map[string]any{"a": 0, "k": 100},
		},
	)

	nm := strings.TrimSpace(name)
	if nm == "" {
		nm = "mtpsrv_custom_badge"
	}
	doc := map[string]any{
		"v":      "5.7.4",
		"tgs":    1,
		"fr":     60,
		"ip":     0,
		"op":     60,
		"w":      512,
		"h":      512,
		"nm":     nm,
		"ddd":    0,
		"assets": []any{},
		"layers": []any{
			map[string]any{
				"ddd": 0,
				"ind": 1,
				"ty":  4,
				"nm":  nm,
				"sr":  1,
				"ks": map[string]any{
					"o": map[string]any{"a": 0, "k": 100},
					"r": map[string]any{"a": 0, "k": 0},
					"p": map[string]any{"a": 0, "k": []int{256, 256, 0}},
					"a": map[string]any{"a": 0, "k": []int{0, 0, 0}},
					"s": map[string]any{"a": 0, "k": []int{100, 100, 100}},
				},
				"ao": 0,
				"shapes": []any{
					map[string]any{"ty": "gr", "nm": "Badge", "it": items},
				},
				"ip": 0,
				"op": 60,
				"st": 0,
				"bm": 0,
			},
		},
	}

	rawJSON, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	var gzBuf bytes.Buffer
	gw, err := gzip.NewWriterLevel(&gzBuf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := gw.Write(rawJSON); err != nil {
		_ = gw.Close()
		return nil, err
	}
	if err := gw.Close(); err != nil {
		return nil, err
	}
	return gzBuf.Bytes(), nil
}

func parseSVGPathSubpaths(d string) [][]cubicSeg {
	tokens := svgTokenRE.FindAllString(d, -1)
	var out [][]cubicSeg
	var cur []cubicSeg
	var cmd byte
	var x, y, sx, sy float64
	idx := 0

	flush := func() {
		if len(cur) > 0 {
			if math.Hypot(x-sx, y-sy) > 1e-4 {
				cur = append(cur, cubicSeg{p0: [2]float64{x, y}, c1: [2]float64{x, y}, c2: [2]float64{sx, sy}, p3: [2]float64{sx, sy}})
			}
			out = append(out, cur)
			cur = nil
		}
	}
	nextF := func() (float64, bool) {
		if idx >= len(tokens) {
			return 0, false
		}
		v, err := strconv.ParseFloat(tokens[idx], 64)
		if err != nil {
			return 0, false
		}
		idx++
		return v, true
	}

	for idx < len(tokens) {
		t := tokens[idx]
		if len(t) == 1 && ((t[0] >= 'A' && t[0] <= 'Z') || (t[0] >= 'a' && t[0] <= 'z')) {
			cmd = t[0]
			idx++
			if cmd == 'Z' || cmd == 'z' {
				flush()
				x, y = sx, sy
			}
			continue
		}
		switch cmd {
		case 'M', 'm':
			flush()
			nx, ok1 := nextF()
			ny, ok2 := nextF()
			if !ok1 || !ok2 {
				break
			}
			if cmd == 'm' {
				nx += x
				ny += y
			}
			x, y = nx, ny
			sx, sy = x, y
			if cmd == 'M' {
				cmd = 'L'
			} else {
				cmd = 'l'
			}
		case 'L', 'l':
			nx, ok1 := nextF()
			ny, ok2 := nextF()
			if !ok1 || !ok2 {
				break
			}
			if cmd == 'l' {
				nx += x
				ny += y
			}
			cur = append(cur, cubicSeg{p0: [2]float64{x, y}, c1: [2]float64{x, y}, c2: [2]float64{nx, ny}, p3: [2]float64{nx, ny}})
			x, y = nx, ny
		case 'H', 'h':
			nx, ok := nextF()
			if !ok {
				break
			}
			if cmd == 'h' {
				nx += x
			}
			cur = append(cur, cubicSeg{p0: [2]float64{x, y}, c1: [2]float64{x, y}, c2: [2]float64{nx, y}, p3: [2]float64{nx, y}})
			x = nx
		case 'V', 'v':
			ny, ok := nextF()
			if !ok {
				break
			}
			if cmd == 'v' {
				ny += y
			}
			cur = append(cur, cubicSeg{p0: [2]float64{x, y}, c1: [2]float64{x, y}, c2: [2]float64{x, ny}, p3: [2]float64{x, ny}})
			y = ny
		case 'C', 'c':
			x1, ok1 := nextF()
			y1, ok2 := nextF()
			x2, ok3 := nextF()
			y2, ok4 := nextF()
			x3, ok5 := nextF()
			y3, ok6 := nextF()
			if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6) {
				break
			}
			if cmd == 'c' {
				x1 += x
				y1 += y
				x2 += x
				y2 += y
				x3 += x
				y3 += y
			}
			cur = append(cur, cubicSeg{p0: [2]float64{x, y}, c1: [2]float64{x1, y1}, c2: [2]float64{x2, y2}, p3: [2]float64{x3, y3}})
			x, y = x3, y3
		case 'Q', 'q':
			qx, ok1 := nextF()
			qy, ok2 := nextF()
			nx, ok3 := nextF()
			ny, ok4 := nextF()
			if !(ok1 && ok2 && ok3 && ok4) {
				break
			}
			if cmd == 'q' {
				qx += x
				qy += y
				nx += x
				ny += y
			}
			// Elevate quadratic Bezier to exact cubic Bezier.
			c1x := x + (2.0/3.0)*(qx-x)
			c1y := y + (2.0/3.0)*(qy-y)
			c2x := nx + (2.0/3.0)*(qx-nx)
			c2y := ny + (2.0/3.0)*(qy-ny)
			cur = append(cur, cubicSeg{p0: [2]float64{x, y}, c1: [2]float64{c1x, c1y}, c2: [2]float64{c2x, c2y}, p3: [2]float64{nx, ny}})
			x, y = nx, ny
		default:
			idx++
		}
	}
	flush()
	return out
}
