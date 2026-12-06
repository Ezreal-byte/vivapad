package extension

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	SamplesExtensionID = "vivapad.builtin-samples"
	SampleCLIFlag      = "--extension-sample"
)

// HandleCommandLine checks args for the built-in self-hosted extension runner flag.
func HandleCommandLine(args []string) (handled bool, err error) {
	if len(args) == 0 || args[0] != SampleCLIFlag {
		return false, nil
	}
	overrideCmd := ""
	if len(args) >= 2 {
		overrideCmd = args[1]
	}
	return true, RunSampleCommand(overrideCmd, os.Stdin, os.Stdout)
}

// RunSampleCommand reads one InvokeRequest JSON line from in and writes an InvokeResult JSON line to out.
func RunSampleCommand(overrideCmd string, in io.Reader, out io.Writer) error {
	raw, err := io.ReadAll(io.LimitReader(in, MaxInputBytes))
	if err != nil {
		return err
	}
	var req InvokeRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return fmt.Errorf("invalid extension request: %w", err)
	}
	cmdID := overrideCmd
	if cmdID == "" {
		cmdID = req.Command
	}
	res := InvokeResult{
		V:    ProtocolVersion,
		Type: "result",
		ID:   req.ID,
	}
	src := strings.TrimSpace(req.Input.Text)
	switch cmdID {
	case "sql-format":
		formatted := formatSampleSQL(req.Input.Text)
		res.Status = "ok"
		res.ReplaceAll = &formatted
		res.Message = "Formatted SQL keywords"
	case "cron-explain":
		summary, err := explainSampleCron(src)
		if err != nil {
			res.Status = "error"
			res.Message = err.Error()
		} else {
			res.Status = "ok"
			res.Message = summary
		}
	case "curl-format":
		formatted, err := formatSampleCurl(src)
		if err != nil {
			res.Status = "error"
			res.Message = err.Error()
		} else {
			res.Status = "ok"
			res.ReplaceAll = &formatted
			res.Message = "Formatted cURL command"
		}
	default:
		if exRes, handled := RunOfficialExample(cmdID, req.Input.Text); handled {
			exRes.V = ProtocolVersion
			exRes.Type = "result"
			exRes.ID = req.ID
			res = exRes
		} else {
			res.Status = "error"
			res.Message = fmt.Sprintf("unknown sample command %q", cmdID)
		}
	}
	encoded, err := json.Marshal(res)
	if err != nil {
		return err
	}
	_, err = out.Write(append(encoded, '\n'))
	return err
}

// InstallSamples installs the self-hosted cross-platform sample extension pack into extDir.
// It links (or copies) execPath inside the extension directory so runtime stays sandboxed.
func InstallSamples(extDir, execPath string) error {
	if extDir == "" || execPath == "" {
		return errors.New("extension directory and executable path are required")
	}
	resolvedExe, err := filepath.Abs(execPath)
	if err != nil {
		return err
	}
	if eval, err := filepath.EvalSymlinks(resolvedExe); err == nil {
		resolvedExe = eval
	}
	sampleRoot := filepath.Join(extDir, SamplesExtensionID)
	binDir := filepath.Join(sampleRoot, "bin")
	if err := os.MkdirAll(binDir, 0755); err != nil {
		return err
	}
	binName := "vivapad-samples" + filepath.Ext(resolvedExe)
	targetBin := filepath.Join(binDir, binName)
	_ = os.Remove(targetBin)
	// Never create a hard link to the running executable on Windows, or NTFS
	// locks targetBin against deletion until the host process exits.
	if runtime.GOOS == "windows" {
		if copyErr := copyExecutableFile(resolvedExe, targetBin); copyErr != nil {
			return copyErr
		}
	} else if err := os.Link(resolvedExe, targetBin); err != nil {
		if copyErr := copyExecutableFile(resolvedExe, targetBin); copyErr != nil {
			return copyErr
		}
	}

	relCmd := "./bin/" + binName
	manifest := Manifest{
		Schema:      1,
		ID:          SamplesExtensionID,
		Name:        "VivaPad Built-in Samples",
		Version:     "1.0.0",
		Description: "Zero-dependency sample tools (SQL Format, Cron Explain, cURL Format)",
		Runtime: RuntimeConfig{
			Command: []string{relCmd, SampleCLIFlag},
		},
		Commands: []CommandSpec{
			{
				ID:          "sql-format",
				Title:       LocalizedTitle{EN: "Format SQL Query", ZH: "格式化 SQL 查询"},
				Input:       "selection_or_document",
				Output:      "replace_input",
				Permissions: []string{"read_selection", "read_document", "write_selection", "write_document"},
			},
			{
				ID:          "cron-explain",
				Title:       LocalizedTitle{EN: "Explain Cron Expression", ZH: "解析 Cron 表达式"},
				Input:       "selection_or_document",
				Output:      "message",
				Permissions: []string{"read_selection", "read_document"},
			},
			{
				ID:          "curl-format",
				Title:       LocalizedTitle{EN: "Format cURL Command", ZH: "格式化 cURL 命令"},
				Input:       "selection_or_document",
				Output:      "replace_input",
				Permissions: []string{"read_selection", "read_document", "write_selection", "write_document"},
			},
		},
	}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(sampleRoot, "manifest.json"), raw, 0600)
}

// ImportExtension validates and copies an extension directory (or manifest.json's parent directory) into extDir.
func ImportExtension(extDir, srcPath string) (string, error) {
	if extDir == "" || strings.TrimSpace(srcPath) == "" {
		return "", errors.New("invalid source path")
	}
	info, err := os.Stat(srcPath)
	if err != nil {
		return "", err
	}
	srcDir := srcPath
	if !info.IsDir() {
		if filepath.Base(srcPath) != "manifest.json" {
			return "", errors.New("select an extension folder or manifest.json")
		}
		srcDir = filepath.Dir(srcPath)
	}
	loaded, err := LoadDir(srcDir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(extDir, 0700); err != nil {
		return "", err
	}
	dstDir := filepath.Join(extDir, loaded.Manifest.ID)
	_ = os.RemoveAll(dstDir)
	if err := copyDirectory(loaded.Dir, dstDir); err != nil {
		return "", err
	}
	return loaded.Manifest.ID, nil
}

// RemoveExtension deletes an installed extension directory strictly inside extDir.
func RemoveExtension(extDir, id string) error {
	if extDir == "" || !validExtID(id) {
		return fmt.Errorf("invalid extension id %q", id)
	}
	absRoot, err := filepath.Abs(extDir)
	if err != nil {
		return err
	}
	target := filepath.Join(absRoot, id)
	rel, err := filepath.Rel(absRoot, target)
	if err != nil || rel == "." || rel == ".." || strings.ContainsRune(rel, filepath.Separator) {
		return fmt.Errorf("refusing to remove outside extensions directory: %q", target)
	}
	var removeErr error
	for attempt := 0; attempt < 6; attempt++ {
		if removeErr = os.RemoveAll(target); removeErr == nil {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return removeErr
}

func copyExecutableFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
}

func copyDirectory(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode()&0777)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(out, in)
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
}

func formatSampleSQL(src string) string {
	keywords := []string{"SELECT", "FROM", "WHERE", "INNER JOIN", "LEFT JOIN", "RIGHT JOIN", "JOIN", "ON", "GROUP BY", "ORDER BY", "HAVING", "LIMIT", "AND", "OR"}
	s := strings.Join(strings.Fields(src), " ")
	for _, kw := range keywords {
		prefix := " " + kw + " "
		if strings.HasPrefix(strings.ToUpper(s), kw+" ") {
			s = kw + s[len(kw):]
		}
		idx := 0
		for {
			pos := strings.Index(strings.ToUpper(s[idx:]), prefix)
			if pos < 0 {
				break
			}
			at := idx + pos
			indent := "\n"
			if kw == "AND" || kw == "OR" || kw == "ON" {
				indent = "\n  "
			}
			s = s[:at] + indent + kw + " " + s[at+len(prefix):]
			idx = at + len(indent) + len(kw) + 1
		}
	}
	return s
}

func explainSampleCron(expr string) (string, error) {
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return "", errors.New("expected 5-field cron expression: min hour dom mon dow")
	}
	return fmt.Sprintf("Cron (%s): minute=%s hour=%s day=%s month=%s weekday=%s", expr, fields[0], fields[1], fields[2], fields[3], fields[4]), nil
}

func formatSampleCurl(src string) (string, error) {
	trimmed := strings.TrimSpace(src)
	if !strings.HasPrefix(strings.ToLower(trimmed), "curl ") && strings.ToLower(trimmed) != "curl" {
		return "", errors.New("selection does not look like a curl command")
	}
	tokens := splitShellWords(trimmed)
	if len(tokens) == 0 {
		return "", errors.New("empty curl command")
	}
	var lines []string
	var cur []string
	for i, tok := range tokens {
		if i > 0 && strings.HasPrefix(tok, "-") && len(cur) > 0 {
			lines = append(lines, strings.Join(cur, " "))
			cur = []string{"  " + tok}
			continue
		}
		cur = append(cur, tok)
	}
	if len(cur) > 0 {
		lines = append(lines, strings.Join(cur, " "))
	}
	return strings.Join(lines, " \\\n"), nil
}

func splitShellWords(s string) []string {
	var out []string
	var cur strings.Builder
	var quote byte
	inTok := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			cur.WriteByte(c)
			if c == quote && (i == 0 || s[i-1] != '\\') {
				quote = 0
			}
			inTok = true
			continue
		}
		if c == '\'' || c == '"' {
			quote = c
			cur.WriteByte(c)
			inTok = true
			continue
		}
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || (c == '\\' && i+1 < len(s) && s[i+1] == '\n') {
			if inTok {
				out = append(out, cur.String())
				cur.Reset()
				inTok = false
			}
			continue
		}
		cur.WriteByte(c)
		inTok = true
	}
	if inTok {
		out = append(out, cur.String())
	}
	return out
}
