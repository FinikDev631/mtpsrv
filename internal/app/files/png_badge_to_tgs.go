package files

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math"
	"sort"
)

// isPNG reports whether raw starts with the 8-byte PNG signature.
func isPNG(raw []byte) bool {
	return len(raw) >= 8 &&
		raw[0] == 0x89 && raw[1] == 0x50 && raw[2] == 0x4E && raw[3] == 0x47 &&
		raw[4] == 0x0D && raw[5] == 0x0A && raw[6] == 0x1A && raw[7] == 0x0A
}

// convertPNGToTGS decodes a PNG image, automatically removes its background
// (preserving existing alpha or removing solid/near-solid background + matching
// interior cutouts), traces smooth vector contours (outer + holes), and encodes
// a valid 512x512 gzipped Telegram Lottie (.tgs) verification badge.
func convertPNGToTGS(raw []byte, name string, textColor bool) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode PNG: %w", err)
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 4 || h < 4 {
		return nil, fmt.Errorf("PNG image is too small (%dx%d)", w, h)
	}
	if w > 4096 || h > 4096 {
		return nil, fmt.Errorf("PNG image exceeds 4096x4096 limit")
	}

	// Flatten to non-premultiplied RGBA bytes for reliable color & alpha math.
	rgba := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			rgba.Set(x, y, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}

	fg, avgR, avgG, avgB := extractForegroundMask(rgba, w, h)

	// Compute tight bounding box of foreground.
	minX, minY := w, h
	maxX, maxY := -1, -1
	for y := 0; y < h; y++ {
		row := y * w
		for x := 0; x < w; x++ {
			if fg[row+x] {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < minX || maxY < minY {
		return nil, fmt.Errorf("could not detect any foreground shape after background removal")
	}

	// Resample foreground tightly into a padded 128x128 binary grid.
	const gridSize = 128
	const pad = 4
	const inner = gridSize - 2*pad
	bw := float64(maxX - minX + 1)
	bh := float64(maxY - minY + 1)
	span := math.Max(bw, bh)
	offX := (span - bw) / 2.0
	offY := (span - bh) / 2.0

	grid := make([]bool, gridSize*gridSize)
	for gy := pad; gy < gridSize-pad; gy++ {
		sy := float64(gy-pad+0.0)/float64(inner)*span - offY + float64(minY)
		iy := int(math.Round(sy))
		if iy < 0 || iy >= h {
			continue
		}
		for gx := pad; gx < gridSize-pad; gx++ {
			sx := float64(gx-pad+0.0)/float64(inner)*span - offX + float64(minX)
			ix := int(math.Round(sx))
			if ix < 0 || ix >= w {
				continue
			}
			grid[gy*gridSize+gx] = fg[iy*w+ix]
		}
	}

	// Trace all closed contours (outer silhouettes + inner transparent holes).
	loops := traceBinaryContours(grid, gridSize, gridSize)
	if len(loops) == 0 {
		return nil, fmt.Errorf("failed to trace vector contours from PNG")
	}

	// Smooth and simplify loops so the TGS stays sharp and compact (< 64 KB).
	var cleaned [][][2]float64
	for _, loop := range loops {
		if len(loop) < 4 {
			continue
		}
		if math.Abs(polygonArea(loop)) < 6.0 {
			continue
		}
		sm := chaikinClosed(loop, 2)
		simp := rdpClosed(sm, 0.55)
		if len(simp) >= 3 {
			cleaned = append(cleaned, simp)
		}
	}
	if len(cleaned) == 0 {
		return nil, fmt.Errorf("traced PNG contours were too small")
	}

	// Center & scale contours into 512x512 Lottie coordinate space (464px span).
	cMinX, cMaxX := math.Inf(1), math.Inf(-1)
	cMinY, cMaxY := math.Inf(1), math.Inf(-1)
	for _, poly := range cleaned {
		for _, pt := range poly {
			if pt[0] < cMinX {
				cMinX = pt[0]
			}
			if pt[0] > cMaxX {
				cMaxX = pt[0]
			}
			if pt[1] < cMinY {
				cMinY = pt[1]
			}
			if pt[1] > cMaxY {
				cMaxY = pt[1]
			}
		}
	}
	cx := (cMinX + cMaxX) / 2.0
	cy := (cMinY + cMaxY) / 2.0
	cSpan := math.Max(cMaxX-cMinX, cMaxY-cMinY)
	if cSpan <= 1e-6 {
		return nil, fmt.Errorf("PNG contour has zero span")
	}
	scale := 464.0 / cSpan

	items := make([]map[string]any, 0, len(cleaned)+2)
	for idx, poly := range cleaned {
		n := len(poly)
		verts := make([][2]float64, n)
		zeros := make([][2]float64, n)
		for k, pt := range poly {
			verts[k] = [2]float64{
				math.Round((pt[0]-cx)*scale*10) / 10,
				math.Round((pt[1]-cy)*scale*10) / 10,
			}
		}
		items = append(items, map[string]any{
			"ty": "sh",
			"d":  1,
			"ks": map[string]any{
				"a": 0,
				"k": map[string]any{"c": true, "v": verts, "i": zeros, "o": zeros},
			},
			"nm": fmt.Sprintf("Contour %d", idx+1),
		})
	}

	fillColor := []float64{0.1686, 0.5294, 0.9725, 1.0}
	if textColor {
		fillColor = []float64{1.0, 1.0, 1.0, 1.0}
	} else if avgR >= 0 {
		fillColor = []float64{
			math.Round(avgR/255.0*1000) / 1000,
			math.Round(avgG/255.0*1000) / 1000,
			math.Round(avgB/255.0*1000) / 1000,
			1.0,
		}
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

	lottie := map[string]any{
		"v":    "5.7.4",
		"fr":   60,
		"ip":   0,
		"op":   60,
		"w":    512,
		"h":    512,
		"nm":   sanitizeBadgeFileName(name),
		"ddd":  0,
		"tgs":  1,
		"assets": []any{},
		"layers": []any{
			map[string]any{
				"ddd": 0,
				"ind": 1,
				"ty":  4,
				"nm":  "Badge",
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
					map[string]any{
						"ty": "gr",
						"it": items,
						"nm": "BadgeGroup",
					},
				},
				"ip": 0,
				"op": 60,
				"st": 0,
				"bm": 0,
			},
		},
	}

	jsonBytes, err := json.Marshal(lottie)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	gz, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := gz.Write(jsonBytes); err != nil {
		_ = gz.Close()
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// extractForegroundMask automatically strips the background from rgba.
// If the image already has transparent borders, alpha is used directly.
// Otherwise, the dominant border color is detected and removed via border
// flood-fill plus high-contrast interior cutout detection.
func extractForegroundMask(rgba *image.NRGBA, w, h int) ([]bool, float64, float64, float64) {
	pix := rgba.Pix
	stride := rgba.Stride
	at := func(x, y int) (uint8, uint8, uint8, uint8) {
		i := y*stride + x*4
		return pix[i], pix[i+1], pix[i+2], pix[i+3]
	}

	// 1. Inspect perimeter pixels.
	var borderR, borderG, borderB []int
	borderTotal := 0
	borderTransparent := 0
	sampleBorder := func(x, y int) {
		r, g, b, a := at(x, y)
		borderTotal++
		if a < 180 {
			borderTransparent++
		} else {
			borderR = append(borderR, int(r))
			borderG = append(borderG, int(g))
			borderB = append(borderB, int(b))
		}
	}
	for x := 0; x < w; x++ {
		sampleBorder(x, 0)
		sampleBorder(x, h-1)
	}
	for y := 1; y < h-1; y++ {
		sampleBorder(0, y)
		sampleBorder(w-1, y)
	}

	fg := make([]bool, w*h)

	if borderTotal > 0 && float64(borderTransparent)/float64(borderTotal) >= 0.35 {
		// PNG already has a transparent background: keep pixels with alpha >= 128.
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				_, _, _, a := at(x, y)
				if a >= 128 {
					fg[y*w+x] = true
				}
			}
		}
	} else {
		// Opaque background: estimate median border color and flood-fill from edges.
		bgR := medianInt(borderR)
		bgG := medianInt(borderG)
		bgB := medianInt(borderB)
		const outerTolSq = 48 * 48
		const innerHoleTolSq = 34 * 34

		colorDistSq := func(r, g, b uint8) int {
			dr := int(r) - bgR
			dg := int(g) - bgG
			db := int(b) - bgB
			return dr*dr + dg*dg + db*db
		}

		visited := make([]bool, w*h)
		queue := make([]int, 0, (w+h)*2)
		enqueue := func(x, y int) {
			idx := y*w + x
			if visited[idx] {
				return
			}
			r, g, b, a := at(x, y)
			if a < 128 || colorDistSq(r, g, b) <= outerTolSq {
				visited[idx] = true
				queue = append(queue, idx)
			}
		}
		for x := 0; x < w; x++ {
			enqueue(x, 0)
			enqueue(x, h-1)
		}
		for y := 1; y < h-1; y++ {
			enqueue(0, y)
			enqueue(w-1, y)
		}
		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			cx := cur % w
			cy := cur / w
			if cx > 0 {
				enqueue(cx-1, cy)
			}
			if cx+1 < w {
				enqueue(cx+1, cy)
			}
			if cy > 0 {
				enqueue(cx, cy-1)
			}
			if cy+1 < h {
				enqueue(cx, cy+1)
			}
		}

		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				idx := y*w + x
				if visited[idx] {
					continue
				}
				r, g, b, a := at(x, y)
				// Also punch out interior cutouts that closely match the background color.
				if a < 128 || colorDistSq(r, g, b) <= innerHoleTolSq {
					continue
				}
				fg[idx] = true
			}
		}
	}

	// Compute average foreground color (for non-adaptive mode).
	var sumR, sumG, sumB float64
	var count float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if !fg[y*w+x] {
				continue
			}
			r, g, b, _ := at(x, y)
			sumR += float64(r)
			sumG += float64(g)
			sumB += float64(b)
			count++
		}
	}
	if count == 0 {
		return fg, -1, -1, -1
	}
	return fg, sumR / count, sumG / count, sumB / count
}

func medianInt(vals []int) int {
	if len(vals) == 0 {
		return 255
	}
	cp := append([]int(nil), vals...)
	sort.Ints(cp)
	return cp[len(cp)/2]
}

// traceBinaryContours extracts all closed boundary loops from a binary grid
// using directed pixel-edge tracing (exact for both outer shapes and holes).
func traceBinaryContours(grid []bool, w, h int) [][][2]float64 {
	type ptKey struct{ x, y int }
	type edge struct{ a, b ptKey }

	adj := make(map[ptKey][]ptKey)
	addEdge := func(x1, y1, x2, y2 int) {
		a := ptKey{x1, y1}
		b := ptKey{x2, y2}
		adj[a] = append(adj[a], b)
	}
	inside := func(x, y int) bool {
		if x < 0 || x >= w || y < 0 || y >= h {
			return false
		}
		return grid[y*w+x]
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if !inside(x, y) {
				continue
			}
			// Clockwise directed boundary edges around foreground pixels.
			if !inside(x, y-1) {
				addEdge(x, y, x+1, y)
			}
			if !inside(x+1, y) {
				addEdge(x+1, y, x+1, y+1)
			}
			if !inside(x, y+1) {
				addEdge(x+1, y+1, x, y+1)
			}
			if !inside(x-1, y) {
				addEdge(x, y+1, x, y)
			}
		}
	}

	used := make(map[edge]bool)
	var loops [][][2]float64

	// Deterministic traversal order.
	starts := make([]ptKey, 0, len(adj))
	for k := range adj {
		starts = append(starts, k)
	}
	sort.Slice(starts, func(i, j int) bool {
		if starts[i].y != starts[j].y {
			return starts[i].y < starts[j].y
		}
		return starts[i].x < starts[j].x
	})

	for _, start := range starts {
		for _, firstNext := range adj[start] {
			e0 := edge{start, firstNext}
			if used[e0] {
				continue
			}
			used[e0] = true
			pts := [][2]float64{{float64(start.x), float64(start.y)}}
			prev := start
			cur := firstNext
			for cur != start {
				pts = append(pts, [2]float64{float64(cur.x), float64(cur.y)})
				cands := adj[cur]
				chosen := ptKey{}
				found := false
				// Prefer turning right / straight to avoid crossing figure-8s.
				dx := cur.x - prev.x
				dy := cur.y - prev.y
				bestScore := -99
				for _, nxt := range cands {
					e := edge{cur, nxt}
					if used[e] {
						continue
					}
					ndx := nxt.x - cur.x
					ndy := nxt.y - cur.y
					cross := dx*ndy - dy*ndx
					dot := dx*ndx + dy*ndy
					score := 0
					if cross > 0 {
						score = 3 // right turn
					} else if dot > 0 {
						score = 2 // straight
					} else {
						score = 1 // left turn
					}
					if !found || score > bestScore {
						bestScore = score
						chosen = nxt
						found = true
					}
				}
				if !found {
					break
				}
				used[edge{cur, chosen}] = true
				prev = cur
				cur = chosen
				if len(pts) > w*h*4 {
					break
				}
			}
			if len(pts) >= 4 {
				loops = append(loops, removeCollinearClosed(pts))
			}
		}
	}
	return loops
}

func removeCollinearClosed(pts [][2]float64) [][2]float64 {
	n := len(pts)
	if n < 3 {
		return pts
	}
	out := make([][2]float64, 0, n)
	for i := 0; i < n; i++ {
		p0 := pts[(i-1+n)%n]
		p1 := pts[i]
		p2 := pts[(i+1)%n]
		cross := (p1[0]-p0[0])*(p2[1]-p1[1]) - (p1[1]-p0[1])*(p2[0]-p1[0])
		if math.Abs(cross) > 1e-6 {
			out = append(out, p1)
		}
	}
	return out
}

func polygonArea(pts [][2]float64) float64 {
	n := len(pts)
	if n < 3 {
		return 0
	}
	sum := 0.0
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		sum += pts[i][0]*pts[j][1] - pts[j][0]*pts[i][1]
	}
	return sum * 0.5
}

func chaikinClosed(pts [][2]float64, iters int) [][2]float64 {
	cur := pts
	for it := 0; it < iters; it++ {
		n := len(cur)
		if n < 3 {
			break
		}
		next := make([][2]float64, 0, n*2)
		for i := 0; i < n; i++ {
			a := cur[i]
			b := cur[(i+1)%n]
			next = append(next,
				[2]float64{0.75*a[0] + 0.25*b[0], 0.75*a[1] + 0.25*b[1]},
				[2]float64{0.25*a[0] + 0.75*b[0], 0.25*a[1] + 0.75*b[1]},
			)
		}
		cur = next
	}
	return cur
}

func rdpClosed(pts [][2]float64, eps float64) [][2]float64 {
	n := len(pts)
	if n <= 4 {
		return pts
	}
	// Split closed loop at the two farthest points, simplify each half.
	bestIdx := n / 2
	bestD := -1.0
	for i := 1; i < n; i++ {
		dx := pts[i][0] - pts[0][0]
		dy := pts[i][1] - pts[0][1]
		if d := dx*dx + dy*dy; d > bestD {
			bestD = d
			bestIdx = i
		}
	}
	half1 := rdpOpen(pts[:bestIdx+1], eps)
	half2In := make([][2]float64, 0, n-bestIdx+1)
	half2In = append(half2In, pts[bestIdx:]...)
	half2In = append(half2In, pts[0])
	half2 := rdpOpen(half2In, eps)
	out := make([][2]float64, 0, len(half1)+len(half2))
	out = append(out, half1[:len(half1)-1]...)
	out = append(out, half2[:len(half2)-1]...)
	return out
}

func rdpOpen(pts [][2]float64, eps float64) [][2]float64 {
	n := len(pts)
	if n <= 2 {
		return pts
	}
	a, b := pts[0], pts[n-1]
	maxDist := -1.0
	idx := 0
	for i := 1; i < n-1; i++ {
		if d := pointSegDist(pts[i], a, b); d > maxDist {
			maxDist = d
			idx = i
		}
	}
	if maxDist > eps {
		left := rdpOpen(pts[:idx+1], eps)
		right := rdpOpen(pts[idx:], eps)
		out := make([][2]float64, 0, len(left)+len(right)-1)
		out = append(out, left[:len(left)-1]...)
		out = append(out, right...)
		return out
	}
	return [][2]float64{a, b}
}

func pointSegDist(p, a, b [2]float64) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	lenSq := dx*dx + dy*dy
	if lenSq <= 1e-12 {
		return math.Hypot(p[0]-a[0], p[1]-a[1])
	}
	t := ((p[0]-a[0])*dx + (p[1]-a[1])*dy) / lenSq
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return math.Hypot(p[0]-(a[0]+t*dx), p[1]-(a[1]+t*dy))
}
