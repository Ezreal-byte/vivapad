package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vivaui/viva/text"
	"vivapad/internal/crashguard"
	"vivapad/internal/csvtable"
	"vivapad/internal/document"
	"vivapad/internal/singleinstance"
)

const (
	csvStreamStatsCommand = "CSV Column Stats (Streaming HLL)"
	ndjsonTableCommand    = "NDJSON / JSON Lines Table View"
	stdinStreamChunkBytes = 64 << 10
	stdinStreamMaxMem     = 32 << 20
)

// tryStreamStdinToSingleInstance forwards live stdin chunks (e.g. `kubectl logs -f | vp -`)
// to an already running VivaPad window without buffering EOF first.
func tryStreamStdinToSingleInstance(sessionPath string, r io.Reader, title string) bool {
	endpoint := singleInstanceEndpoint(sessionPath)
	if endpoint == "" || r == nil {
		return false
	}
	streamID := fmt.Sprintf("stdin-%d-%d", os.Getpid(), time.Now().UnixNano())
	if title == "" {
		title = "stdin (live)"
	}
	ok, err := singleinstance.TrySend(endpoint, singleinstance.LaunchRequest{
		StreamID:    streamID,
		StreamKind:  "start",
		StreamTitle: title,
		HasStdin:    true,
	})
	if err != nil || !ok {
		return false
	}
	buf := make([]byte, stdinStreamChunkBytes)
	for {
		n, rerr := r.Read(buf)
		if n > 0 {
			_, _ = singleinstance.TrySend(endpoint, singleinstance.LaunchRequest{
				StreamID:   streamID,
				StreamKind: "chunk",
				Stdin:      string(buf[:n]),
				HasStdin:   true,
			})
		}
		if rerr != nil {
			break
		}
	}
	_, _ = singleinstance.TrySend(endpoint, singleinstance.LaunchRequest{
		StreamID:   streamID,
		StreamKind: "end",
		HasStdin:   true,
	})
	return true
}

// handleIncomingStreamRequest appends live IPC stream chunks into a dedicated read-only
// tab with automatic follow-tail scrolling (unless user paused monitoring/scrolled up).
func (state *model) handleIncomingStreamRequest(req singleinstance.LaunchRequest) bool {
	if req.StreamID == "" || req.StreamKind == "" {
		return false
	}
	if state.liveStreams == nil {
		state.liveStreams = make(map[string]*document.Document)
	}
	switch req.StreamKind {
	case "start":
		doc := state.space.NewDocument()
		title := req.StreamTitle
		if title == "" {
			title = "stdin (live)"
		}
		doc.Name = title
		state.readOnly[doc] = true
		state.languages[doc] = ".log"
		state.liveStreams[req.StreamID] = doc
		state.showInActivePane(doc)
		state.notice = state.tr("Streaming stdin (live follow)…", "正在流式接收标准输入（自动跟随）…")
	case "chunk":
		doc := state.liveStreams[req.StreamID]
		if doc == nil || doc.Editor == nil {
			return true
		}
		// Keep bounded memory for indefinite `kubectl logs -f` sessions.
		if doc.Editor.RuneCount()+len(req.Stdin) > stdinStreamMaxMem {
			drop := min(doc.Editor.RuneCount()/4, len(req.Stdin)+stdinStreamChunkBytes)
			if drop > 0 {
				doc.Editor.SetSelection(text.Range{Start: 0, End: drop})
				doc.Editor.Insert("")
			}
		}
		end := doc.Editor.RuneCount()
		doc.Editor.SetSelection(text.Range{Start: end, End: end})
		doc.Editor.Insert(req.Stdin)
		doc.Editor.ClearHistory()
		delete(state.docTextCache, doc)
		if !state.monitorPaused[doc] && doc == state.space.Current() {
			ed := state.codeEditor()
			ed.SetScrollY(ed.MaxScrollY())
		}
	case "end":
		if doc := state.liveStreams[req.StreamID]; doc != nil {
			doc.Name = strings.TrimSuffix(doc.Name, " (live)")
			state.notice = state.tr("Stdin stream completed", "标准输入流已结束")
		}
		delete(state.liveStreams, req.StreamID)
	}
	state.invalidator.Invalidate()
	return true
}

// runCSVStreamStats computes constant-memory HyperLogLog distinct counts, null rates,
// min/max, and numeric averages for either regular or GB-scale paged CSV/TSV files.
func (state *model) runCSVStreamStats() {
	doc := state.space.Current()
	if doc == nil {
		return
	}
	delim := rune(',')
	ext := strings.ToLower(filepath.Ext(doc.Name))
	if ext == ".tsv" || strings.Contains(strings.ToLower(state.languageFor(doc)), "tsv") {
		delim = '\t'
	}
	title := doc.Name + " · stats.md"
	if lf := doc.LargeFile(); lf != nil {
		size := lf.Progress().Size
		state.notice = state.tr("Computing streaming CSV stats (HLL)…", "正在流式计算超大 CSV 列统计（HyperLogLog）…")
		inv := &state.invalidator
		ch := make(chan string, 1)
		state.csvStatsPending = ch
		state.csvStatsTitle = title
		crashguard.Go(func() {
			sr := io.NewSectionReader(lf, 0, size)
			stats, err := csvtable.StreamColumnStats(sr, delim)
			if err != nil {
				ch <- "# Error\n\n" + err.Error() + "\n"
			} else {
				header := fmt.Sprintf("# CSV Streaming Column Stats · %s (%.1f MiB)\n\n", doc.Name, float64(size)/(1024*1024))
				ch <- header + csvtable.FormatStreamStatsMarkdown(stats)
			}
			inv.Invalidate()
		})
		return
	}
	raw := state.cachedDocText(doc)
	if delim == ',' {
		delim = csvtable.DetectDelimiter(raw)
	}
	stats, err := csvtable.StreamColumnStats(strings.NewReader(raw), delim)
	if err != nil {
		state.notice = err.Error()
		return
	}
	if len(stats) == 0 {
		state.notice = state.tr("No CSV columns found", "未检测到 CSV 列")
		return
	}
	report := fmt.Sprintf("# CSV Column Stats · %s\n\n%s", doc.Name, csvtable.FormatStreamStatsMarkdown(stats))
	state.openNamedScratchTab(title, report, ".md")
	state.showToast(fmt.Sprintf(state.tr("Computed stats for %d columns", "已完成 %d 列流式统计（含 HLL 近似去重）"), len(stats)))
}

func (state *model) consumeCSVStatsResult() {
	if state.csvStatsPending == nil {
		return
	}
	select {
	case md := <-state.csvStatsPending:
		title := state.csvStatsTitle
		state.csvStatsPending = nil
		state.csvStatsTitle = ""
		state.openNamedScratchTab(title, md, ".md")
	default:
	}
}
