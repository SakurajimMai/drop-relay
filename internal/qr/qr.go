package qr

import (
	"fmt"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

// EncodeSVG generates a crisp, scalable, self-contained SVG QR code string for text.
func EncodeSVG(text string, size int) (string, error) {
	if size <= 0 || size > 1024 {
		size = 240
	}
	q, err := qrcode.New(text, qrcode.Medium)
	if err != nil {
		return "", err
	}
	q.DisableBorder = false
	bitmap := q.Bitmap()
	n := len(bitmap)
	if n == 0 {
		return "", fmt.Errorf("empty qr bitmap")
	}

	var sb strings.Builder
	sb.Grow(n * n * 28)
	fmt.Fprintf(&sb, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%d" shape-rendering="crispEdges">`, n, n, size, size)
	fmt.Fprintf(&sb, `<rect width="%d" height="%d" rx="2" fill="#ffffff"/>`, n, n)
	sb.WriteString(`<path fill="#080c14" d="`)
	for y, row := range bitmap {
		for x, black := range row {
			if black {
				fmt.Fprintf(&sb, "M%d %dh1v1h-1z", x, y)
			}
		}
	}
	sb.WriteString(`"/></svg>`)
	return sb.String(), nil
}
