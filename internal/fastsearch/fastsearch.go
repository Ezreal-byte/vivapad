package fastsearch

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"regexp/syntax"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf8"
)

const (
	// DefaultChunkBytes matches the 4 MiB chunk size specified for parallel file search.
	DefaultChunkBytes int64 = 4 << 20
	// DefaultMaxFileBytes skips enormous binary blobs during directory search unless overridden.
	DefaultMaxFileBytes int64 = 128 << 20
	maxPreviewBytes           = 200
)

// Options configures single-file and directory parallel search.
type Options struct {
	MatchCase     bool
	WholeWord     bool
	Regex         bool
	Workers       int
	ChunkBytes    int64
	MaxMatches    int
	MaxFileBytes  int64
	RespectIgnore bool // honor .gitignore patterns in SearchDir
	SkipBinary    bool // skip files containing NUL bytes in first 4 KiB
}

// Match represents one search hit with exact byte offsets and 1-based line/column.
type Match struct {
	Path    string
	Line    int
	Column  int
	Offset  int64
	End     int64
	Preview string
}

// Result collects ordered matches and truncation status.
type Result struct {
	Matches      []Match
	Truncated    bool
	FilesScanned int
	FilesSkipped int
}

// SearchReaderAt performs parallel chunked literal or prefiltered regex search over r.
// If onMatch is non-nil, hits are streamed as chunks finish (unordered across chunks),
// while the returned Result.Matches is strictly sorted by byte offset with exact 1-based line numbers.
func SearchReaderAt(ctx context.Context, r io.ReaderAt, size int64, query string, opts Options, onMatch func(Match)) (Result, error) {
	if query == "" || size <= 0 {
		return Result{}, nil
	}
	chunkSize := opts.ChunkBytes
	if chunkSize <= 0 {
		chunkSize = DefaultChunkBytes
	}
	workers := opts.Workers
	if workers <= 0 {
		workers = max(1, runtime.NumCPU())
	}
	limit := opts.MaxMatches
	if limit <= 0 {
		limit = 5000
	}

	var (
		re          *regexp.Regexp
		prefilter   []byte
		literalFold []byte
		literalRaw  []byte
		asciiOnly   bool
	)
	if opts.Regex {
		pat := query
		if opts.WholeWord {
			pat = `\b(?:` + pat + `)\b`
		}
		if !opts.MatchCase {
			pat = `(?i)` + pat
		}
		var err error
		re, err = regexp.Compile(pat)
		if err != nil {
			return Result{}, err
		}
		if opts.MatchCase {
			if lit := ExtractRequiredLiteral(query); len(lit) >= 2 {
				prefilter = []byte(lit)
			}
		}
	} else {
		literalRaw = []byte(query)
		asciiOnly = isASCII(literalRaw)
		if !opts.MatchCase {
			literalFold = bytes.ToLower(literalRaw)
		}
	}

	overlap := int64(len(query) - 1)
	if opts.Regex {
		overlap = 0
	}
	type chunkSpec struct {
		idx   int
		start int64
		end   int64 // exclusive logical boundary
	}
	var chunks []chunkSpec
	for pos, idx := int64(0), 0; pos < size; idx++ {
		end := min(size, pos+chunkSize)
		if opts.Regex && end < size {
			end = alignNextNewline(r, end, size)
		}
		chunks = append(chunks, chunkSpec{idx: idx, start: pos, end: end})
		pos = end
	}
	workers = min(workers, len(chunks))

	type chunkOut struct {
		newlines int
		matches  []Match
		err      error
	}
	outs := make([]chunkOut, len(chunks))
	jobs := make(chan chunkSpec, len(chunks))
	for _, c := range chunks {
		jobs <- c
	}
	close(jobs)

	var streamedCount atomic.Int64
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ch := range jobs {
				if ctx.Err() != nil {
					return
				}
				readEnd := min(size, ch.end+overlap)
				buf := make([]byte, readEnd-ch.start)
				n, rerr := r.ReadAt(buf, ch.start)
				if rerr != nil && !errors.Is(rerr, io.EOF) {
					outs[ch.idx].err = rerr
					cancel()
					return
				}
				buf = buf[:n]
				logicalLen := int(min(int64(len(buf)), ch.end-ch.start))
				outs[ch.idx].newlines = bytes.Count(buf[:logicalLen], []byte{'\n'})

				var hits []Match
				if opts.Regex {
					if len(prefilter) > 0 && !bytes.Contains(buf, prefilter) {
						continue
					}
					hits = scanRegexChunk(buf, ch.start, re, limit)
				} else {
					hits = scanLiteralChunk(buf, logicalLen, ch.start, literalRaw, literalFold, opts.MatchCase, opts.WholeWord, asciiOnly, limit)
				}
				outs[ch.idx].matches = hits
				if onMatch != nil {
					for _, m := range hits {
						if streamedCount.Add(1) <= int64(limit) {
							onMatch(m)
						}
					}
				}
			}
		}()
	}
	wg.Wait()

	var res Result
	lineBase := 1
	for _, o := range outs {
		if o.err != nil {
			return Result{}, o.err
		}
		for _, m := range o.matches {
			if len(res.Matches) >= limit {
				res.Truncated = true
				return res, nil
			}
			m.Line += lineBase - 1
			res.Matches = append(res.Matches, m)
		}
		lineBase += o.newlines
	}
	sort.Slice(res.Matches, func(i, j int) bool { return res.Matches[i].Offset < res.Matches[j].Offset })
	return res, nil
}

// ExtractRequiredLiteral extracts the longest fixed literal substring required by a regex
// pattern for SIMD bytes.Index chunk prefiltering.
func ExtractRequiredLiteral(pattern string) string {
	parsed, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return ""
	}
	parsed = parsed.Simplify()
	return longestRequiredLiteral(parsed)
}

func longestRequiredLiteral(re *syntax.Regexp) string {
	switch re.Op {
	case syntax.OpLiteral:
		if re.Flags&syntax.FoldCase != 0 {
			return ""
		}
		return string(re.Rune)
	case syntax.OpCapture:
		if len(re.Sub) == 1 {
			return longestRequiredLiteral(re.Sub[0])
		}
	case syntax.OpConcat:
		best := ""
		var run strings.Builder
		flush := func() {
			if run.Len() > len(best) {
				best = run.String()
			}
			run.Reset()
		}
		for _, sub := range re.Sub {
			if sub.Op == syntax.OpLiteral && sub.Flags&syntax.FoldCase == 0 {
				run.WriteString(string(sub.Rune))
				continue
			}
			flush()
			if cand := longestRequiredLiteral(sub); len(cand) > len(best) {
				best = cand
			}
		}
		flush()
		return best
	case syntax.OpPlus:
		if len(re.Sub) == 1 {
			return longestRequiredLiteral(re.Sub[0])
		}
	}
	return ""
}

func scanLiteralChunk(buf []byte, logicalLen int, baseOffset int64, raw, fold []byte, matchCase, wholeWord, asciiOnly bool, limit int) []Match {
	haystack := buf
	needle := raw
	if !matchCase {
		if asciiOnly {
			haystack = asciiLowerCopy(buf)
		} else {
			haystack = bytes.ToLower(buf)
		}
		needle = fold
	}
	if len(needle) == 0 || !bytes.Contains(haystack, needle) {
		return nil
	}
	var hits []Match
	relLine := 1
	lastLinePos := 0
	pos := 0
	for pos < logicalLen {
		idx := bytes.Index(haystack[pos:], needle)
		if idx < 0 {
			break
		}
		absInBuf := pos + idx
		if absInBuf >= logicalLen {
			break
		}
		endInBuf := absInBuf + len(needle)
		if !wholeWord || hasWordBoundaries(buf, absInBuf, endInBuf) {
			relLine += bytes.Count(buf[lastLinePos:absInBuf], []byte{'\n'})
			lineStart := bytes.LastIndexByte(buf[:absInBuf], '\n') + 1
			lastLinePos = absInBuf
			lineEnd := bytes.IndexByte(buf[absInBuf:], '\n')
			if lineEnd < 0 {
				lineEnd = len(buf)
			} else {
				lineEnd += absInBuf
			}
			previewBytes := bytes.TrimSuffix(buf[lineStart:lineEnd], []byte{'\r'})
			if len(previewBytes) > maxPreviewBytes {
				previewBytes = previewBytes[:maxPreviewBytes]
			}
			hits = append(hits, Match{
				Line:    relLine,
				Column:  utf8.RuneCount(buf[lineStart:absInBuf]) + 1,
				Offset:  baseOffset + int64(absInBuf),
				End:     baseOffset + int64(endInBuf),
				Preview: string(previewBytes),
			})
			if len(hits) >= limit {
				break
			}
		}
		pos = absInBuf + max(1, len(needle))
	}
	return hits
}

func scanRegexChunk(buf []byte, baseOffset int64, re *regexp.Regexp, limit int) []Match {
	locs := re.FindAllIndex(buf, limit)
	if len(locs) == 0 {
		return nil
	}
	hits := make([]Match, 0, len(locs))
	relLine := 1
	lastPos := 0
	for _, loc := range locs {
		s, e := loc[0], loc[1]
		relLine += bytes.Count(buf[lastPos:s], []byte{'\n'})
		lastPos = s
		lineStart := bytes.LastIndexByte(buf[:s], '\n') + 1
		lineEnd := bytes.IndexByte(buf[s:], '\n')
		if lineEnd < 0 {
			lineEnd = len(buf)
		} else {
			lineEnd += s
		}
		previewBytes := bytes.TrimSuffix(buf[lineStart:lineEnd], []byte{'\r'})
		if len(previewBytes) > maxPreviewBytes {
			previewBytes = previewBytes[:maxPreviewBytes]
		}
		hits = append(hits, Match{
			Line:    relLine,
			Column:  utf8.RuneCount(buf[lineStart:s]) + 1,
			Offset:  baseOffset + int64(s),
			End:     baseOffset + int64(e),
			Preview: string(previewBytes),
		})
	}
	return hits
}

func alignNextNewline(r io.ReaderAt, pos, size int64) int64 {
	var probe [4096]byte
	for cur := pos; cur < size && cur-pos < 1<<20; {
		n, err := r.ReadAt(probe[:min(int64(len(probe)), size-cur)], cur)
		if n > 0 {
			if nl := bytes.IndexByte(probe[:n], '\n'); nl >= 0 {
				return cur + int64(nl) + 1
			}
			cur += int64(n)
		}
		if err != nil {
			break
		}
	}
	return min(size, pos+(1<<20))
}

func hasWordBoundaries(buf []byte, start, end int) bool {
	if start > 0 {
		r, _ := utf8.DecodeLastRune(buf[:start])
		if isWordRune(r) {
			return false
		}
	}
	if end < len(buf) {
		r, _ := utf8.DecodeRune(buf[end:])
		if isWordRune(r) {
			return false
		}
	}
	return true
}

func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func isASCII(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 {
			return false
		}
	}
	return true
}

func asciiLowerCopy(b []byte) []byte {
	out := make([]byte, len(b))
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		out[i] = c
	}
	return out
}

// SearchDir walks root in parallel, optionally honoring .gitignore patterns and skipping binary files.
func SearchDir(ctx context.Context, root, query string, opts Options, onMatch func(Match)) (Result, error) {
	if query == "" {
		return Result{}, nil
	}
	workers := opts.Workers
	if workers <= 0 {
		workers = max(1, runtime.NumCPU())
	}
	maxFile := opts.MaxFileBytes
	if maxFile <= 0 {
		maxFile = DefaultMaxFileBytes
	}
	limit := opts.MaxMatches
	if limit <= 0 {
		limit = 5000
	}

	var ignoreRules []ignoreRule
	if opts.RespectIgnore {
		ignoreRules = loadGitIgnore(filepath.Join(root, ".gitignore"))
	}

	paths := make(chan string, 256)
	var scanned, skipped atomic.Int64
	go func() {
		defer close(paths)
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || ctx.Err() != nil {
				return nil
			}
			rel, relErr := filepath.Rel(root, p)
			if relErr != nil {
				return nil
			}
			rel = filepath.ToSlash(rel)
			if d.IsDir() {
				if d.Name() == ".git" || d.Name() == "node_modules" {
					return filepath.SkipDir
				}
				if opts.RespectIgnore && rel != "." && matchIgnore(ignoreRules, rel, true) {
					return filepath.SkipDir
				}
				return nil
			}
			if opts.RespectIgnore && matchIgnore(ignoreRules, rel, false) {
				skipped.Add(1)
				return nil
			}
			info, infoErr := d.Info()
			if infoErr != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > maxFile {
				skipped.Add(1)
				return nil
			}
			select {
			case paths <- p:
			case <-ctx.Done():
				return ctx.Err()
			}
			return nil
		})
	}()

	var (
		mu      sync.Mutex
		allHits []Match
		trunc   bool
		wg      sync.WaitGroup
	)
	fileOpts := opts
	fileOpts.Workers = 1 // parallelize across files to avoid oversubscription
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range paths {
				if ctx.Err() != nil {
					return
				}
				f, err := os.Open(p)
				if err != nil {
					skipped.Add(1)
					continue
				}
				info, statErr := f.Stat()
				if statErr != nil {
					_ = f.Close()
					skipped.Add(1)
					continue
				}
				if opts.SkipBinary && looksBinary(f) {
					_ = f.Close()
					skipped.Add(1)
					continue
				}
				scanned.Add(1)
				sub, serr := SearchReaderAt(ctx, f, info.Size(), query, fileOpts, nil)
				_ = f.Close()
				if serr != nil || len(sub.Matches) == 0 {
					continue
				}
				mu.Lock()
				for _, m := range sub.Matches {
					m.Path = p
					if len(allHits) >= limit {
						trunc = true
						break
					}
					allHits = append(allHits, m)
					if onMatch != nil {
						onMatch(m)
					}
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	sort.Slice(allHits, func(i, j int) bool {
		if allHits[i].Path != allHits[j].Path {
			return allHits[i].Path < allHits[j].Path
		}
		return allHits[i].Offset < allHits[j].Offset
	})
	return Result{
		Matches:      allHits,
		Truncated:    trunc,
		FilesScanned: int(scanned.Load()),
		FilesSkipped: int(skipped.Load()),
	}, nil
}

func looksBinary(r io.ReaderAt) bool {
	var head [4096]byte
	n, _ := r.ReadAt(head[:], 0)
	return bytes.IndexByte(head[:n], 0) >= 0
}

type ignoreRule struct {
	pattern string
	dirOnly bool
	negate  bool
}

func loadGitIgnore(path string) []ignoreRule {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var rules []ignoreRule
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		r := ignoreRule{}
		if strings.HasPrefix(line, "!") {
			r.negate = true
			line = strings.TrimPrefix(line, "!")
		}
		if strings.HasSuffix(line, "/") {
			r.dirOnly = true
			line = strings.TrimSuffix(line, "/")
		}
		r.pattern = strings.TrimPrefix(line, "/")
		if r.pattern != "" {
			rules = append(rules, r)
		}
	}
	return rules
}

func matchIgnore(rules []ignoreRule, slashRel string, isDir bool) bool {
	base := filepath.Base(slashRel)
	ignored := false
	for _, r := range rules {
		if r.dirOnly && !isDir {
			continue
		}
		matched := false
		if strings.Contains(r.pattern, "/") {
			matched, _ = filepath.Match(r.pattern, slashRel)
		} else {
			matched, _ = filepath.Match(r.pattern, base)
		}
		if matched {
			ignored = !r.negate
		}
	}
	return ignored
}
