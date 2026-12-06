package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"vivapad/internal/document"
	"vivapad/internal/logfilter"
)

const (
	exportLogRuleSetCommand = "Export Log Filter Rule Set..."
	importLogRuleSetCommand = "Import Log Filter Rule Set..."
)

var (
	timelineModeToggleID = tree.ID(page, "docmap-timeline-toggle")
	timelineBucketScope  = tree.Sub(page, tree.Name("timeline-bucket"))
	ruleSetPillScope     = tree.Sub(page, tree.Name("log-ruleset-pill"))
	ruleSetSaveID        = tree.ID(page, "log-ruleset-save")
	ruleSetImportID      = tree.ID(page, "log-ruleset-import")
	ruleSetExportID      = tree.ID(page, "log-ruleset-export")
)

type logTimelineCacheEntry struct {
	rev      uint64
	size     int64
	timeline logfilter.Timeline
}

func (state *model) logTimelineFor(doc *document.Document) (logfilter.Timeline, bool) {
	if doc == nil {
		return logfilter.Timeline{}, false
	}
	if state.logTimelineCache == nil {
		state.logTimelineCache = make(map[*document.Document]logTimelineCacheEntry)
	}
	if lf := doc.LargeFile(); lf != nil {
		prog := lf.Progress()
		if cached, ok := state.logTimelineCache[doc]; ok && cached.rev == prog.Revision && cached.size == prog.Size {
			return cached.timeline, true
		}
		tl := logfilter.BuildTimelineReaderAt(lf, prog.Size, 48)
		state.logTimelineCache[doc] = logTimelineCacheEntry{rev: prog.Revision, size: prog.Size, timeline: tl}
		return tl, true
	}
	if doc.Editor == nil {
		return logfilter.Timeline{}, false
	}
	rev := doc.Editor.TrackEdits()
	if cached, ok := state.logTimelineCache[doc]; ok && cached.rev == rev {
		return cached.timeline, true
	}
	val := state.cachedDocText(doc)
	tl := logfilter.BuildTimelineString(val, 48)
	state.logTimelineCache[doc] = logTimelineCacheEntry{rev: rev, size: int64(len(val)), timeline: tl}
	return tl, true
}

// paintLogTimeline renders a severity-colored density histogram inside the Document Map panel
// for log files. Clicking any bucket jumps to its timestamp/line offset in the editor.
func (state *model) paintLogTimeline(canvas *gfx.Canvas, bounds gfx.Rect, doc *document.Document) {
	palette := state.palette()
	tl, ok := state.logTimelineFor(doc)
	if !ok {
		return
	}

	// Format & time span header inside content region.
	metaY := bounds.Y + 4
	formatText := tl.FormatName
	if tl.Sampled {
		formatText += state.tr(" · sampled", " · 采样")
	}
	canvas.Label(canvas.FitLine(formatText, 9.5, gfx.WeightMedium, bounds.Width-12),
		gfx.Rect{X: bounds.X + 6, Y: metaY, Width: bounds.Width - 12, Height: 14},
		gfx.TextStyle{Size: 9.5, Weight: gfx.WeightMedium, Color: palette.muted})
	metaY += 14
	if tl.HasTime {
		span := fmt.Sprintf("%s → %s", tl.MinTime.Format("15:04:05"), tl.MaxTime.Format("15:04:05"))
		canvas.Label(canvas.FitLine(span, 9, gfx.WeightRegular, bounds.Width-12),
			gfx.Rect{X: bounds.X + 6, Y: metaY, Width: bounds.Width - 12, Height: 13},
			gfx.TextStyle{Size: 9, Mono: true, Color: palette.muted})
		metaY += 14
	}
	// Severity legend dots
	legendY := metaY
	errCol := gfx.RGB24(0xef4444)
	warnCol := gfx.RGB24(0xf59e0b)
	infoCol := gfx.RGB24(0x3b82f6)
	dbgCol := gfx.RGB24(0x64748b)
	lx := bounds.X + 6
	for _, item := range []struct {
		lbl string
		col gfx.Color
	}{{"E", errCol}, {"W", warnCol}, {"I", infoCol}, {"D", dbgCol}} {
		if lx+22 > bounds.X+bounds.Width-4 {
			break
		}
		canvas.Rounded(gfx.Rect{X: lx, Y: legendY + 3, Width: 6, Height: 6}, 3, item.col)
		canvas.Label(item.lbl, gfx.Rect{X: lx + 8, Y: legendY, Width: 12, Height: 12},
			gfx.TextStyle{Size: 8.5, Color: palette.muted})
		lx += 22
	}
	metaY += 16
	canvas.Fill(gfx.Rect{X: bounds.X + 4, Y: metaY, Width: bounds.Width - 8, Height: 1}, palette.chromeLine)
	metaY += 4

	plotH := bounds.Y + bounds.Height - metaY - 22
	if plotH < 24 || len(tl.Buckets) == 0 {
		return
	}
	barAreaW := max(16, bounds.Width-14)
	barH := plotH / float32(len(tl.Buckets))
	maxCnt := max(1, tl.MaxCount)
	hoveredIdx := -1

	for i, b := range tl.Buckets {
		by := metaY + float32(i)*barH
		rowRect := gfx.Rect{X: bounds.X + 4, Y: by, Width: bounds.Width - 8, Height: max(2, barH)}
		id := timelineBucketScope.At(i)
		if canvas.Hovered() == id {
			hoveredIdx = i
			canvas.Fill(rowRect, palette.hover)
		}
		total := b.Total()
		if total > 0 {
			drawH := max(1.5, barH-1)
			cx := bounds.X + 7
			segs := []struct {
				cnt int
				col gfx.Color
			}{
				{b.Error, errCol},
				{b.Warn, warnCol},
				{b.Info, infoCol},
				{b.Debug + b.Other, dbgCol},
			}
			for _, seg := range segs {
				if seg.cnt <= 0 {
					continue
				}
				sw := barAreaW * (float32(seg.cnt) / float32(maxCnt))
				if sw < 1.5 {
					sw = 1.5
				}
				if cx+sw > bounds.X+7+barAreaW {
					sw = max(0, bounds.X+7+barAreaW-cx)
				}
				if sw > 0 {
					canvas.Fill(gfx.Rect{X: cx, Y: by + 0.5, Width: sw, Height: drawH}, seg.col)
					cx += sw
				}
			}
		}
		hint := fmt.Sprintf("E:%d W:%d I:%d", b.Error, b.Warn, b.Info)
		if b.HasTime {
			hint = b.StartTime.Format("15:04:05") + " · " + hint
		}
		canvas.HitWithOptions(id, rowRect, hint, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true, Hint: hint})
		if canvas.Clicked(id) {
			state.jumpToTimelineBucket(doc, b)
		}
	}

	// Footer readout for hovered bucket or total errors.
	footerY := bounds.Y + bounds.Height - 19
	footerText := ""
	if hoveredIdx >= 0 && hoveredIdx < len(tl.Buckets) {
		hb := tl.Buckets[hoveredIdx]
		if hb.HasTime {
			footerText = fmt.Sprintf("%s E:%d W:%d", hb.StartTime.Format("15:04:05"), hb.Error, hb.Warn)
		} else {
			footerText = fmt.Sprintf("L%d E:%d W:%d", max(1, hb.StartLine), hb.Error, hb.Warn)
		}
	} else {
		totE, totW := 0, 0
		for _, b := range tl.Buckets {
			totE += b.Error
			totW += b.Warn
		}
		footerText = fmt.Sprintf("ERR %d · WARN %d", totE, totW)
	}
	canvas.Label(canvas.FitLine(footerText, 9.5, gfx.WeightMedium, bounds.Width-12),
		gfx.Rect{X: bounds.X + 6, Y: footerY, Width: bounds.Width - 12, Height: 16},
		gfx.TextStyle{Size: 9.5, Mono: true, Color: palette.muted})
}

func (state *model) jumpToTimelineBucket(doc *document.Document, b logfilter.TimelineBucket) {
	if doc == nil {
		return
	}
	if lf := doc.LargeFile(); lf != nil {
		prog := lf.Progress()
		target := 1
		if prog.Size > 0 && prog.Lines > 1 {
			ratio := float64(b.StartOffset) / float64(prog.Size)
			target = max(1, min(prog.Lines, int(ratio*float64(prog.Lines))+1))
		}
		v := state.largeView(doc, state.activePane)
		v.top = target
		v.fraction = 0
		state.invalidator.Invalidate()
		return
	}
	line := max(1, b.StartLine)
	raw := state.cachedDocText(doc)
	curLine := 1
	bytePos := 0
	for i := 0; i < len(raw) && curLine < line; i++ {
		if raw[i] == '\n' {
			curLine++
			bytePos = i + 1
		}
	}
	runePos := utf8.RuneCountInString(raw[:bytePos])
	doc.Editor.SetSelection(text.Range{Start: runePos, End: runePos})
	state.requestEditorCommandFocus()
	state.invalidator.Invalidate()
}

// Saved & Shareable Filter Rule Sets (P2-2)

func (state *model) logRuleSetsPath() string {
	if state == nil || state.sessionPath == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(state.sessionPath), "log-rulesets.json")
}

func (state *model) loadSavedLogRuleSets() {
	if p := state.logRuleSetsPath(); p != "" {
		if sets, err := logfilter.LoadRuleSets(p); err == nil {
			state.savedLogRuleSets = sets
		}
	}
}

func (state *model) allLogRuleSets() []logfilter.RuleSet {
	out := logfilter.BuiltinRuleSets()
	for _, saved := range state.savedLogRuleSets {
		replaced := false
		for i := range out {
			if strings.EqualFold(out[i].Name, saved.Name) {
				out[i] = saved
				replaced = true
				break
			}
		}
		if !replaced {
			out = append(out, saved)
		}
	}
	return out
}

func (state *model) applyLogRuleSet(rs logfilter.RuleSet) {
	lf := state.ensureLogFilter()
	lf.open = true
	state.activeBottomDock = "logfilter"
	pattern := rs.Include
	lf.invert = false
	if pattern == "" && rs.Exclude != "" {
		pattern = rs.Exclude
		lf.invert = true
	}
	lf.regex = rs.Regex
	lf.matchCase = rs.MatchCase
	lf.query.SetSelection(text.Range{Start: 0, End: lf.query.RuneCount()})
	lf.query.Insert(pattern)
	// Also apply highlight tokens onto the active document (up to tokenStyleCount).
	doc := state.space.Current()
	if doc != nil && len(rs.Highlights) > 0 {
		for i, tok := range rs.Highlights {
			if i >= tokenStyleCount || strings.TrimSpace(tok) == "" {
				break
			}
			if doc.LargeFile() != nil {
				if state.largeStyledTokens == nil {
					state.largeStyledTokens = make(map[*document.Document][tokenStyleCount]string)
				}
				arr := state.largeStyledTokens[doc]
				arr[i] = tok
				state.largeStyledTokens[doc] = arr
			} else {
				state.styleTokenText(doc, i, tok)
			}
		}
	}
	state.runLogFilter()
	state.showToast(fmt.Sprintf(state.tr("Applied rule set: %s", "已应用日志规则集：%s"), rs.Name))
}

func (state *model) styleTokenText(doc *document.Document, style int, token string) {
	if doc == nil || doc.Editor == nil || token == "" || style < 0 || style >= tokenStyleCount {
		return
	}
	raw := state.cachedDocText(doc)
	var spans []text.Span
	pos := 0
	for len(spans) < 500 {
		idx := strings.Index(raw[pos:], token)
		if idx < 0 {
			break
		}
		s := pos + idx
		e := s + len(token)
		spans = append(spans, text.Span{Start: s, End: e})
		pos = e
	}
	if state.styledMarks == nil {
		state.styledMarks = make(map[*document.Document]*styleMarkState)
	}
	st := state.styledMarks[doc]
	if st == nil {
		st = &styleMarkState{}
		state.styledMarks[doc] = st
	}
	st.styles[style] = spans
	st.labels[style] = token
}

func (state *model) saveCurrentLogRuleSet(name string) {
	lf := state.ensureLogFilter()
	q := strings.TrimSpace(lf.query.String())
	if q == "" {
		return
	}
	if strings.TrimSpace(name) == "" {
		name = q
		if len(name) > 22 {
			name = name[:22]
		}
	}
	rs := logfilter.RuleSet{Name: name, Regex: lf.regex, MatchCase: lf.matchCase}
	if lf.invert {
		rs.Exclude = q
	} else {
		rs.Include = q
	}
	replaced := false
	for i := range state.savedLogRuleSets {
		if strings.EqualFold(state.savedLogRuleSets[i].Name, rs.Name) {
			state.savedLogRuleSets[i] = rs
			replaced = true
			break
		}
	}
	if !replaced {
		state.savedLogRuleSets = append(state.savedLogRuleSets, rs)
	}
	if p := state.logRuleSetsPath(); p != "" {
		_ = logfilter.SaveRuleSets(p, state.savedLogRuleSets)
	}
	state.showToast(fmt.Sprintf(state.tr("Saved rule set: %s", "已保存规则集：%s"), rs.Name))
}

func (state *model) exportLogRuleSetToFile(path string) error {
	lf := state.ensureLogFilter()
	rs := logfilter.RuleSet{
		Name:      "VivaPad Filter",
		Regex:     lf.regex,
		MatchCase: lf.matchCase,
	}
	if lf.invert {
		rs.Exclude = strings.TrimSpace(lf.query.String())
	} else {
		rs.Include = strings.TrimSpace(lf.query.String())
	}
	if rs.Include == "" && rs.Exclude == "" && len(state.savedLogRuleSets) > 0 {
		rs = state.savedLogRuleSets[len(state.savedLogRuleSets)-1]
	}
	data, err := logfilter.ExportRuleSetJSON(rs)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func (state *model) importLogRuleSetsFromFile(path string) (int, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	imported, err := logfilter.ImportRuleSetJSON(raw)
	if err != nil {
		return 0, err
	}
	for _, rs := range imported {
		replaced := false
		for i := range state.savedLogRuleSets {
			if strings.EqualFold(state.savedLogRuleSets[i].Name, rs.Name) {
				state.savedLogRuleSets[i] = rs
				replaced = true
				break
			}
		}
		if !replaced {
			state.savedLogRuleSets = append(state.savedLogRuleSets, rs)
		}
	}
	if p := state.logRuleSetsPath(); p != "" {
		_ = logfilter.SaveRuleSets(p, state.savedLogRuleSets)
	}
	return len(imported), nil
}

func (state *model) requestImportLogRuleSet() {
	paths, err := app.OpenFiles(app.OpenFileOptions{
		Title:         state.tr("Import Log Filter Rule Set (.json)", "导入日志过滤规则集（.json）"),
		AllowMultiple: false,
	})
	if err != nil || len(paths) == 0 {
		return
	}
	n, err := state.importLogRuleSetsFromFile(paths[0])
	if err != nil {
		state.notice = err.Error()
		return
	}
	state.showToast(fmt.Sprintf(state.tr("Imported %d rule set(s)", "已导入 %d 套日志过滤规则集"), n))
}

func (state *model) requestExportLogRuleSet() {
	path, err := app.SaveFile(app.SaveFileOptions{
		Title:         state.tr("Export Log Filter Rule Set (.json)", "导出日志过滤规则集（.json）"),
		SuggestedName: "vivapad-log-ruleset.json",
	})
	if err != nil || strings.TrimSpace(path) == "" {
		return
	}
	if err := state.exportLogRuleSetToFile(path); err != nil {
		state.notice = err.Error()
		return
	}
	state.showToast(state.tr("Rule set exported — share directly in chat!", "规则集已导出，可直接发群里共享"))
}
