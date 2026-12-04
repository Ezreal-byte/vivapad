package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"vivapad/internal/cliinstall"
	"vivapad/internal/texttools"
)

const installCLICommand = "Install 'vp' CLI"

const maxPipedStdinBytes = 16 << 20

type launchTarget struct {
	path string
	line int
	col  int
}

type launchPlan struct {
	targets    []launchTarget
	help       bool
	diff       bool
	formatJSON bool
	readStdin  bool
}

func fileExistsOnDisk(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

// parseLaunchPlan parses power-user CLI flags (--diff, --json, -, file:line[:col])
// while leaving parseLaunchArguments unchanged for existing launch operand behavior.
func parseLaunchPlan(args []string, exists func(string) bool) launchPlan {
	if exists == nil {
		exists = fileExistsOnDisk
	}
	var plan launchPlan
	literalOnly := false
	for _, arg := range args {
		if !literalOnly {
			switch arg {
			case "-h", "--help":
				plan.help = true
				return plan
			case "--":
				literalOnly = true
				continue
			case "--diff":
				plan.diff = true
				continue
			case "--json", "--format":
				plan.formatJSON = true
				continue
			case "-":
				plan.readStdin = true
				continue
			}
		}
		plan.targets = append(plan.targets, splitTargetLocation(arg, exists))
	}
	return plan
}

func splitTargetLocation(raw string, exists func(string) bool) launchTarget {
	if exists != nil && exists(raw) {
		return launchTarget{path: raw}
	}
	// Try path:line:col or path:line when literal path does not exist.
	lastColon := strings.LastIndexByte(raw, ':')
	if lastColon <= 0 || lastColon == len(raw)-1 {
		return launchTarget{path: raw}
	}
	// Guard Windows drive letters like C:\foo
	if lastColon == 1 && len(raw) >= 2 && ((raw[0] >= 'a' && raw[0] <= 'z') || (raw[0] >= 'A' && raw[0] <= 'Z')) {
		return launchTarget{path: raw}
	}
	n1, err1 := strconv.Atoi(raw[lastColon+1:])
	if err1 != nil || n1 <= 0 {
		return launchTarget{path: raw}
	}
	prefix := raw[:lastColon]
	if secondColon := strings.LastIndexByte(prefix, ':'); secondColon > 1 {
		if n0, err0 := strconv.Atoi(prefix[secondColon+1:]); err0 == nil && n0 > 0 {
			cand := prefix[:secondColon]
			if exists == nil || exists(cand) || strings.ContainsAny(cand, `/\.`) {
				return launchTarget{path: cand, line: n0, col: n1}
			}
		}
	}
	return launchTarget{path: prefix, line: n1}
}

func (p launchPlan) paths() []string {
	if len(p.targets) == 0 {
		return nil
	}
	out := make([]string, len(p.targets))
	for i, t := range p.targets {
		out[i] = t.path
	}
	return out
}

func stdinIsPiped() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeNamedPipe) != 0
}

func readPipedStdin(r io.Reader, limit int64) (string, bool, error) {
	if r == nil {
		return "", false, nil
	}
	if limit <= 0 {
		limit = maxPipedStdinBytes
	}
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return "", false, err
	}
	truncated := int64(len(data)) > limit
	if truncated {
		data = data[:limit]
	}
	return string(data), truncated, nil
}

func (state *model) applyLaunchPlan(plan launchPlan, stdinText string, stdinTruncated bool) {
	if stdinText != "" {
		doc := state.space.Current()
		if doc == nil || !doc.Editor.CanUndo() && doc.Path != "" {
			doc = state.space.NewDocument()
		}
		textVal := stdinText
		if plan.formatJSON {
			if formatted, err := texttools.FormatJSON(textVal, "  "); err == nil {
				textVal = formatted
				state.languages[doc] = ".json"
			}
		}
		doc.Name = "stdin"
		doc.Editor.Insert(textVal)
		doc.Editor.ClearHistory()
		state.showInActivePane(doc)
		if stdinTruncated {
			state.notice = state.tr("Piped input truncated at 16 MiB", "管道输入超过 16 MiB，已截断显示")
		}
		return
	}
	if plan.diff && len(state.space.Documents) >= 2 && len(plan.targets) >= 2 {
		docs := state.space.Documents
		left := docs[max(0, len(docs)-2)]
		right := docs[len(docs)-1]
		state.splitEnabled = true
		state.paneDocs[0] = left
		state.paneDocs[1] = right
		state.activePane = 0
		state.space.Select(state.documentIndex(left))
		state.command(compareSplitCommand)
		return
	}
	if len(plan.targets) > 0 {
		last := plan.targets[len(plan.targets)-1]
		doc := state.space.Current()
		if plan.formatJSON && doc != nil && doc.LargeFile() == nil && doc.Editor != nil {
			if formatted, err := texttools.FormatJSON(doc.Editor.String(), "  "); err == nil {
				if err := replaceDocumentText(doc, formatted); err == nil {
					state.languages[doc] = ".json"
				}
			}
		}
		if last.line > 0 && doc != nil && doc.LargeFile() == nil && doc.Editor != nil {
			if doc.GoToLine(last.line) {
				state.codeEditor().Reveal(doc.Editor.ByteOffset(doc.Editor.Caret()))
			}
		}
	}
}

func (state *model) installCLICommandAction() {
	exe, err := os.Executable()
	if err != nil {
		state.notice = err.Error()
		return
	}
	res, err := cliinstall.Install("", exe)
	if err != nil {
		state.notice = state.tr("CLI install failed: ", "安装 vp 命令失败：") + err.Error()
		state.showToast(state.notice)
		return
	}
	msg := fmt.Sprintf(state.tr("Installed vp at %s", "已安装 vp 命令至 %s"), res.CommandPath)
	if !res.AlreadyInPath {
		dir := filepath.Dir(res.CommandPath)
		msg += fmt.Sprintf(state.tr(" (add %s to PATH)", "（请将 %s 加入 PATH）"), dir)
	}
	state.notice = msg
	state.showToast(msg)
}
