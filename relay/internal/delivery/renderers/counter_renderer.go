package renderers

import (
	"fmt"
	"html"
)

const (
	badgeCharWidth = 7
	badgePad       = 10
	badgeHeight    = 20
	badgeLabelFill = "#1d2027"
	badgeLabelText = "#e0c96e"
	badgeValueText = "#0d0e10"
	BadgeGood      = "#5fd13f"
	BadgeWarn      = "#d99c2e"
)

func textWidth(s string) int {
	return len([]rune(s))*badgeCharWidth + 2*badgePad
}

func Badge(label, value, fill string) []byte {
	lw, vw := textWidth(label), textWidth(value)
	w := lw + vw
	l, v := html.EscapeString(label), html.EscapeString(value)
	return fmt.Appendf(nil, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" role="img" aria-label="%s: %s">`+
		`<title>%s: %s</title>`+
		`<rect width="%d" height="%d" rx="3" fill="%s"/>`+
		`<rect x="%d" width="%d" height="%d" rx="3" fill="%s"/>`+
		`<rect x="%d" width="4" height="%d" fill="%s"/>`+
		`<g font-family="Verdana,DejaVu Sans,sans-serif" font-size="11" text-anchor="middle">`+
		`<text x="%d" y="14" fill="%s">%s</text>`+
		`<text x="%d" y="14" fill="%s">%s</text>`+
		`</g></svg>`,
		w, badgeHeight, l, v,
		l, v,
		w, badgeHeight, badgeLabelFill,
		lw, vw, badgeHeight, fill,
		lw, badgeHeight, fill,
		lw/2, badgeLabelText, l,
		lw+vw/2, badgeValueText, v)
}
