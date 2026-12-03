package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/vivaui/viva/gfx"
	"vivapad/internal/document"
)

var (
	hexOfferOpenID    = tree.ID(page, "hex-offer-open")
	hexOfferDismissID = tree.ID(page, "hex-offer-dismiss")
)

type hexOffer struct {
	path, reason string
}

// Only use the decoder's explanation, never the file bytes or the full error
// (which also includes the path). Bound the single-line reason by rune count.
func hexOfferReason(reason string) string {
	runes := make([]rune, 0, 120)
	for _, r := range reason {
		if !unicode.IsPrint(r) {
			continue
		}
		if len(runes) == 120 {
			runes[119] = '…'
			break
		}
		runes = append(runes, r)
	}
	return strings.TrimSpace(string(runes))
}

func (state *model) offerHexForDecodeError(err error) {
	var decodeErr *document.DecodeError
	if !errors.As(err, &decodeErr) {
		return
	}
	reason := ""
	if decodeErr.Err != nil {
		reason = hexOfferReason(decodeErr.Err.Error())
	}
	state.hexOffer = &hexOffer{path: decodeErr.Path, reason: reason}
	state.invalidator.Invalidate()
}

func (state *model) clearHexOfferPath(path string) {
	if state.hexOffer == nil {
		return
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return
	}
	if resolved, err := filepath.EvalSymlinks(absolute); err == nil {
		absolute = resolved
	}
	if watchKey(absolute) == watchKey(state.hexOffer.path) {
		state.hexOffer = nil
		state.invalidator.Invalidate()
	}
}

func (state *model) paintHexOfferBar(canvas *gfx.Canvas, bounds gfx.Rect) {
	offer, palette := state.hexOffer, state.palette()
	canvas.Border(bounds, 1, palette.border, palette.selectedRow)
	name := hexOfferReason(filepath.Base(offer.path))
	message := fmt.Sprintf(state.tr("Cannot open %s as text (%s)", "%s 无法按文本打开(%s)"), name, offer.reason)
	buttons := [...]struct {
		id    gfx.ID
		label string
		width float32
	}{
		{hexOfferOpenID, state.tr("Open in Hex View", "以 Hex 视图打开"), 122},
		{hexOfferDismissID, state.tr("Dismiss", "忽略"), 62},
	}
	x := bounds.X + bounds.Width - 5
	for index := len(buttons) - 1; index >= 0; index-- {
		button := buttons[index]
		x -= button.width
		if palette.m5Button(canvas, button.id, gfx.Rect{X: x, Y: bounds.Y + 3, Width: button.width, Height: bounds.Height - 6}, button.label, false) {
			if button.id == hexOfferOpenID {
				// loadHexPath clears the offer only after the source opens successfully.
				state.openHexViewPath(offer.path)
			} else {
				state.hexOffer = nil
				state.requestEditorCommandFocus()
			}
			state.invalidator.Invalidate()
		}
		x -= 5
	}
	label := gfx.Rect{X: bounds.X + 8, Y: bounds.Y, Width: max(0, x-bounds.X-8), Height: bounds.Height}
	smallLabel(canvas, canvas.FitLine(message, 11, gfx.WeightRegular, label.Width), label, palette.text, 11)
}
