package server

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"sync"
)

var (
	ogImageOnce   sync.Once
	ogImagePNG    []byte
	icon180Once   sync.Once
	icon180PNG    []byte
	icon512Once   sync.Once
	icon512PNG    []byte
)

// Minimal crisp 5x7 bitmap glyphs for pure-Go CGO_ENABLED=0 OpenGraph social card typography.
var bitmapGlyphs5x7 = map[rune][7]uint8{
	'A': {0x0E, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'B': {0x1E, 0x11, 0x11, 0x1E, 0x11, 0x11, 0x1E},
	'C': {0x0E, 0x11, 0x10, 0x10, 0x10, 0x11, 0x0E},
	'D': {0x1C, 0x12, 0x11, 0x11, 0x11, 0x12, 0x1C},
	'E': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x1F},
	'F': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x10},
	'G': {0x0E, 0x11, 0x10, 0x17, 0x11, 0x11, 0x0F},
	'H': {0x11, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'I': {0x0E, 0x04, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'J': {0x07, 0x02, 0x02, 0x02, 0x12, 0x12, 0x0C},
	'K': {0x11, 0x12, 0x14, 0x18, 0x14, 0x12, 0x11},
	'L': {0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x1F},
	'M': {0x11, 0x1B, 0x15, 0x15, 0x11, 0x11, 0x11},
	'N': {0x11, 0x19, 0x15, 0x13, 0x11, 0x11, 0x11},
	'O': {0x0E, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'P': {0x1E, 0x11, 0x11, 0x1E, 0x10, 0x10, 0x10},
	'Q': {0x0E, 0x11, 0x11, 0x11, 0x15, 0x12, 0x0D},
	'R': {0x1E, 0x11, 0x11, 0x1E, 0x14, 0x12, 0x11},
	'S': {0x0F, 0x10, 0x10, 0x0E, 0x01, 0x01, 0x1E},
	'T': {0x1F, 0x04, 0x04, 0x04, 0x04, 0x04, 0x04},
	'U': {0x11, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'V': {0x11, 0x11, 0x11, 0x11, 0x11, 0x0A, 0x04},
	'W': {0x11, 0x11, 0x11, 0x15, 0x15, 0x1B, 0x11},
	'X': {0x11, 0x11, 0x0A, 0x04, 0x0A, 0x11, 0x11},
	'Y': {0x11, 0x11, 0x0A, 0x04, 0x04, 0x04, 0x04},
	'Z': {0x1F, 0x01, 0x02, 0x04, 0x08, 0x10, 0x1F},
	'0': {0x0E, 0x11, 0x13, 0x15, 0x19, 0x11, 0x0E},
	'1': {0x04, 0x0C, 0x04, 0x04, 0x04, 0x04, 0x0E},
	'2': {0x0E, 0x11, 0x01, 0x06, 0x08, 0x10, 0x1F},
	'3': {0x1E, 0x01, 0x01, 0x0E, 0x01, 0x01, 0x1E},
	'4': {0x02, 0x06, 0x0A, 0x12, 0x1F, 0x02, 0x02},
	'5': {0x1F, 0x10, 0x1E, 0x01, 0x01, 0x11, 0x0E},
	'6': {0x06, 0x08, 0x10, 0x1E, 0x11, 0x11, 0x0E},
	'7': {0x1F, 0x01, 0x02, 0x04, 0x08, 0x08, 0x08},
	'8': {0x0E, 0x11, 0x11, 0x0E, 0x11, 0x11, 0x0E},
	'9': {0x0E, 0x11, 0x11, 0x0F, 0x01, 0x02, 0x0C},
	'-': {0x00, 0x00, 0x00, 0x1F, 0x00, 0x00, 0x00},
	'/': {0x01, 0x02, 0x02, 0x04, 0x08, 0x08, 0x10},
	'.': {0x00, 0x00, 0x00, 0x00, 0x00, 0x0C, 0x0C},
	':': {0x00, 0x0C, 0x0C, 0x00, 0x0C, 0x0C, 0x00},
	'+': {0x00, 0x04, 0x04, 0x1F, 0x04, 0x04, 0x00},
	' ': {0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
}

func clampU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

func blendPixel(img *image.RGBA, x, y int, c color.RGBA) {
	if x < 0 || y < 0 || x >= img.Bounds().Dx() || y >= img.Bounds().Dy() || c.A == 0 {
		return
	}
	off := img.PixOffset(x, y)
	if c.A == 255 {
		img.Pix[off+0] = c.R
		img.Pix[off+1] = c.G
		img.Pix[off+2] = c.B
		img.Pix[off+3] = 255
		return
	}
	a := float64(c.A) / 255.0
	inv := 1.0 - a
	img.Pix[off+0] = clampU8(float64(c.R)*a + float64(img.Pix[off+0])*inv)
	img.Pix[off+1] = clampU8(float64(c.G)*a + float64(img.Pix[off+1])*inv)
	img.Pix[off+2] = clampU8(float64(c.B)*a + float64(img.Pix[off+2])*inv)
	img.Pix[off+3] = 255
}

func fillRoundedRect(img *image.RGBA, x0, y0, w, h, r int, fill color.RGBA, border color.RGBA, borderWidth int) {
	x1 := x0 + w - 1
	y1 := y0 + h - 1
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			dx := 0.0
			if x < x0+r {
				dx = float64(x0 + r - x)
			} else if x > x1-r {
				dx = float64(x - (x1 - r))
			}
			dy := 0.0
			if y < y0+r {
				dy = float64(y0 + r - y)
			} else if y > y1-r {
				dy = float64(y - (y1 - r))
			}
			dist := math.Hypot(dx, dy)
			if dist > float64(r)+0.6 {
				continue
			}
			alphaScale := 1.0
			if dist > float64(r)-0.6 {
				alphaScale = math.Max(0, float64(r)+0.6-dist) / 1.2
			}
			c := fill
			if borderWidth > 0 && border.A > 0 {
				inBorderCorner := dist >= float64(r-borderWidth)-0.4
				inBorderEdge := x < x0+borderWidth || x > x1-borderWidth || y < y0+borderWidth || y > y1-borderWidth
				if (dx > 0 || dy > 0) && inBorderCorner || (dx == 0 && dy == 0 && inBorderEdge) {
					c = border
				}
			}
			c.A = clampU8(float64(c.A) * alphaScale)
			blendPixel(img, x, y, c)
		}
	}
}

func drawBitmapText(img *image.RGBA, text string, startX, startY, scale, letterSpacing int, col color.RGBA) int {
	upper := []rune(text)
	curX := startX
	for _, ch := range upper {
		if ch >= 'a' && ch <= 'z' {
			ch = ch - 'a' + 'A'
		}
		glyph, ok := bitmapGlyphs5x7[ch]
		if !ok {
			curX += 4*scale + letterSpacing
			continue
		}
		for row := 0; row < 7; row++ {
			bits := glyph[row]
			for colIdx := 0; colIdx < 5; colIdx++ {
				if (bits>>(4-colIdx))&1 == 1 {
					for sy := 0; sy < scale; sy++ {
						for sx := 0; sx < scale; sx++ {
							blendPixel(img, curX+colIdx*scale+sx, startY+row*scale+sy, col)
						}
					}
				}
			}
		}
		curX += 5*scale + letterSpacing
	}
	return curX - startX
}

func measureBitmapText(text string, scale, letterSpacing int) int {
	runes := []rune(text)
	if len(runes) == 0 {
		return 0
	}
	return len(runes)*(5*scale+letterSpacing) - letterSpacing
}

func renderBrandMark(img *image.RGBA, cx, cy, boxSize int) {
	half := boxSize / 2
	r := boxSize / 4
	fillRoundedRect(
		img,
		cx-half, cy-half, boxSize, boxSize, r,
		color.RGBA{R: 14, G: 116, B: 204, A: 245},
		color.RGBA{R: 125, G: 211, B: 252, A: 220},
		maxInt(2, boxSize/28),
	)
	// Inner microchip core + 8 pins
	core := int(float64(boxSize) * 0.40)
	coreHalf := core / 2
	pinThick := maxInt(2, boxSize/18)
	pinLen := maxInt(4, boxSize/9)
	white := color.RGBA{R: 255, G: 255, B: 255, A: 250}
	cyan := color.RGBA{R: 186, G: 230, B: 253, A: 240}

	fillRoundedRect(img, cx-coreHalf, cy-coreHalf, core, core, maxInt(4, core/5), color.RGBA{R: 8, G: 47, B: 73, A: 235}, white, pinThick)
	innerDot := maxInt(4, core/3)
	fillRoundedRect(img, cx-innerDot/2, cy-innerDot/2, innerDot, innerDot, maxInt(2, innerDot/4), cyan, color.RGBA{}, 0)

	offsets := []int{-core / 4, core / 4}
	for _, off := range offsets {
		// Top & bottom pins
		fillRoundedRect(img, cx+off-pinThick/2, cy-coreHalf-pinLen, pinThick, pinLen, 1, white, color.RGBA{}, 0)
		fillRoundedRect(img, cx+off-pinThick/2, cy+coreHalf, pinThick, pinLen, 1, white, color.RGBA{}, 0)
		// Left & right pins
		fillRoundedRect(img, cx-coreHalf-pinLen, cy+off-pinThick/2, pinLen, pinThick, 1, white, color.RGBA{}, 0)
		fillRoundedRect(img, cx+coreHalf, cy+off-pinThick/2, pinLen, pinThick, 1, white, color.RGBA{}, 0)
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func generateOGCardPNG() []byte {
	const W, H = 1200, 630
	img := image.NewRGBA(image.Rect(0, 0, W, H))

	// Deep slate-navy background with dual cyan/royal-blue radial spotlights & subtle 40px tech grid
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			fx := float64(x) / float64(W)
			fy := float64(y) / float64(H)

			d1 := math.Hypot(fx-0.16, fy-0.22)
			g1 := math.Max(0, 1.0-d1*1.75)
			d2 := math.Hypot(fx-0.84, fy-0.78)
			g2 := math.Max(0, 1.0-d2*1.65)

			r := 8.0 + 18.0*g1 + 10.0*g2
			g := 13.0 + 62.0*g1 + 92.0*g2
			b := 26.0 + 138.0*g1 + 142.0*g2

			if x%40 == 0 || y%40 == 0 {
				r += 5
				g += 9
				b += 16
			}
			off := img.PixOffset(x, y)
			img.Pix[off+0] = clampU8(r)
			img.Pix[off+1] = clampU8(g)
			img.Pix[off+2] = clampU8(b)
			img.Pix[off+3] = 255
		}
	}

	// Main glassmorphic hero frame
	fillRoundedRect(
		img,
		56, 52, W-112, H-104, 28,
		color.RGBA{R: 13, G: 21, B: 38, A: 215},
		color.RGBA{R: 56, G: 189, B: 248, A: 110},
		2,
	)

	// Top accent bar inside card
	topTag := "ZERO-LOGIN RELAY"
	topTagW := measureBitmapText(topTag, 2, 3)
	fillRoundedRect(
		img,
		104, 96, topTagW+38, 34, 17,
		color.RGBA{R: 3, G: 105, B: 161, A: 95},
		color.RGBA{R: 56, G: 189, B: 248, A: 160},
		1,
	)
	drawBitmapText(img, topTag, 123, 106, 2, 3, color.RGBA{R: 125, G: 211, B: 252, A: 255})

	// Brand icon + "DROPRELAY" headline
	renderBrandMark(img, 160, 232, 112)
	drawBitmapText(img, "DROP", 242, 198, 10, 11, color.RGBA{R: 248, G: 250, B: 252, A: 255})
	dropW := measureBitmapText("DROP", 10, 11)
	drawBitmapText(img, "RELAY", 242+dropW+14, 198, 10, 11, color.RGBA{R: 56, G: 189, B: 248, A: 255})

	// Subtitle lines (comfortably within 104..1096 safe content box)
	drawBitmapText(
		img,
		"2GB RESUMABLE RELAY / WEBRTC P2P / BURN-AFTER-READ",
		104, 338, 3, 3,
		color.RGBA{R: 203, G: 213, B: 225, A: 255},
	)
	drawBitmapText(
		img,
		"4-DIGIT PIN + QR SHARE + 8 LANGUAGES + AI MCP SERVER",
		104, 382, 3, 3,
		color.RGBA{R: 148, G: 163, B: 184, A: 245},
	)

	// 4 bottom capability badges
	pills := []struct {
		label  string
		fill   color.RGBA
		border color.RGBA
		text   color.RGBA
	}{
		{"/PAN 2GB CHUNKED", color.RGBA{R: 14, G: 116, B: 144, A: 75}, color.RGBA{R: 56, G: 189, B: 248, A: 175}, color.RGBA{R: 186, G: 230, B: 253, A: 255}},
		{"/P2P ZERO-DISK LAN", color.RGBA{R: 4, G: 120, B: 87, A: 75}, color.RGBA{R: 52, G: 211, B: 153, A: 175}, color.RGBA{R: 167, G: 243, B: 208, A: 255}},
		{"/TXT BURN-ON-READ", color.RGBA{R: 180, G: 83, B: 9, A: 75}, color.RGBA{R: 251, G: 191, B: 36, A: 170}, color.RGBA{R: 253, G: 230, B: 138, A: 255}},
		{"/MCP AI AGENT HUB", color.RGBA{R: 67, G: 56, B: 202, A: 75}, color.RGBA{R: 129, G: 140, B: 248, A: 175}, color.RGBA{R: 199, G: 210, B: 254, A: 255}},
	}

	px := 104
	for _, p := range pills {
		tw := measureBitmapText(p.label, 2, 3)
		pw := tw + 28
		fillRoundedRect(img, px, 468, pw, 52, 14, p.fill, p.border, 2)
		drawBitmapText(img, p.label, px+14, 487, 2, 3, p.text)
		px += pw + 14
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func generateAppIconPNG(size int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			off := img.PixOffset(x, y)
			img.Pix[off+0] = 10
			img.Pix[off+1] = 15
			img.Pix[off+2] = 28
			img.Pix[off+3] = 255
		}
	}
	renderBrandMark(img, size/2, size/2, int(float64(size)*0.82))
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func (s *Server) handleOGImagePNG(w http.ResponseWriter, r *http.Request) {
	ogImageOnce.Do(func() {
		ogImagePNG = generateOGCardPNG()
	})
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(ogImagePNG)
	}
}

func (s *Server) handleAppleTouchIconPNG(w http.ResponseWriter, r *http.Request) {
	icon180Once.Do(func() {
		icon180PNG = generateAppIconPNG(180)
	})
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(icon180PNG)
	}
}

func (s *Server) handleIcon512PNG(w http.ResponseWriter, r *http.Request) {
	icon512Once.Do(func() {
		icon512PNG = generateAppIconPNG(512)
	})
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(icon512PNG)
	}
}
