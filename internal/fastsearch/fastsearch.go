package fastsearch

import (
	"bytes"
	"context"
	"errors"
	"io"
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
	maxPreviewBytes         = 200
)

// Options configures parallel chunked file search.
type Options struct {
	MatchCase  bool
	WholeWord  bool
	Regex      bool
	Workers    int
	ChunkBytes int64
	MaxMatches int
}

// Match represents one search hit with exact byte offsets and 1-based line/column.
type Match struct {
	Line    int
	Column  int
	Offset  int64
	End     int64
	Preview string
}

// Result collects ordered matches and truncation status.
type Result struct {
	Matches   []Match
	Truncated bool
}

// SearchReaderAt performs parallel chunked literal or prefiltered regex search over r.
// If onMatch is non-nil, hits are streamed as chunks finish (unordered across chunks),
// while the returned Result.Matches is strictly sorted by byte offset with exact 1-based line numbers.
func SearchReaderAt(ctx context.Context, r io.ReaderAt, size int64, query string, opts Options, onMatch func(Match)) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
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
		foldRe      *regexp.Regexp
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
			if asciiOnly {
				literalFold = asciiLowerCopy(literalRaw)
			}
			pat := `(?i)` + regexp.QuoteMeta(query)
			if opts.WholeWord {
				pat = `(?i)\b(?:` + regexp.QuoteMeta(query) + `)\b`
			}
			var err error
			foldRe, err = regexp.Compile(pat)
			if err != nil {
				return Result{}, err
			}
		}
	}

	// Multiply overlap by 4 when case-insensitive so multibyte Unicode equivalents (e.g. 3-byte 'K' matching 1-byte 'k') fit across chunk edges.
	overlap := int64(len(query) - 1)
	if !opts.MatchCase && !opts.Regex {
		overlap = int64(len(query)*4 - 1)
	}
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
		newlines  int
		matches   []Match
		truncated bool
		skipped   bool
		err       error
	}
	outs := make([]chunkOut, len(chunks))
	jobs := make(chan chunkSpec, len(chunks))
	for _, c := range chunks {
		jobs <- c
	}
	close(jobs)

	var streamedCount atomic.Int64
	var minFullIdx atomic.Int64
	minFullIdx.Store(int64(len(chunks)))
	parentCtx := ctx
	workCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ch := range jobs {
				if workCtx.Err() != nil {
					return
				}
				if int64(ch.idx) > minFullIdx.Load() {
					outs[ch.idx].skipped = true
					continue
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
				var hitLimit bool
				if opts.Regex {
					if len(prefilter) > 0 && !bytes.Contains(buf, prefilter) {
						continue
					}
					hits, hitLimit = scanRegexChunk(buf, logicalLen, ch.start, re, limit)
				} else if !opts.MatchCase && (!asciiOnly || !isASCII(buf)) {
					hits, hitLimit = scanRegexChunk(buf, logicalLen, ch.start, foldRe, limit)
				} else {
					hits, hitLimit = scanLiteralChunk(buf, logicalLen, ch.start, literalRaw, literalFold, opts.MatchCase, opts.WholeWord, limit)
				}
				outs[ch.idx].matches = hits
				outs[ch.idx].truncated = hitLimit
				if hitLimit {
					for {
						cur := minFullIdx.Load()
						if int64(ch.idx) >= cur || minFullIdx.CompareAndSwap(cur, int64(ch.idx)) {
							break
						}
					}
				}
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

	if err := parentCtx.Err(); err != nil {
		return Result{}, err
	}

	var res Result
	lineBase := 1
	for _, o := range outs {
		if o.err != nil {
			return Result{}, o.err
		}
		if o.skipped {
			res.Truncated = true
			break
		}
		for _, m := range o.matches {
			if len(res.Matches) >= limit {
				res.Truncated = true
				return res, nil
			}
			m.Line += lineBase - 1
			res.Matches = append(res.Matches, m)
		}
		if o.truncated && len(res.Matches) >= limit {
			res.Truncated = true
			return res, nil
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

func scanLiteralChunk(buf []byte, logicalLen int, baseOffset int64, raw, fold []byte, matchCase, wholeWord bool, limit int) ([]Match, bool) {
	haystack := buf
	needle := raw
	if !matchCase {
		haystack = asciiLowerCopy(buf)
		needle = fold
	}
	if len(needle) == 0 || !bytes.Contains(haystack, needle) {
		return nil, false
	}
	var hits []Match
	relLine := 1
	lastLinePos := 0
	pos := 0
	truncated := false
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
			if len(hits) >= limit {
				truncated = true
				break
			}
			relLine += bytes.Count(buf[lastLinePos:absInBuf], []byte{'\n'})
			lineStart := bytes.LastIndexByte(buf[:absInBuf], '\n') + 1
			lastLinePos = absInBuf
			lineEnd := bytes.IndexByte(buf[absInBuf:], '\n')
			if lineEnd < 0 {
				lineEnd = len(buf)
			} else {
				lineEnd += absInBuf
			}
			previewBytes := truncateUTF8Bytes(bytes.TrimSuffix(buf[lineStart:lineEnd], []byte{'\r'}), maxPreviewBytes)
			hits = append(hits, Match{
				Line:    relLine,
				Column:  utf8.RuneCount(buf[lineStart:absInBuf]) + 1,
				Offset:  baseOffset + int64(absInBuf),
				End:     baseOffset + int64(endInBuf),
				Preview: string(previewBytes),
			})
		}
		pos = absInBuf + max(1, len(needle))
	}
	return hits, truncated
}

func scanRegexChunk(buf []byte, logicalLen int, baseOffset int64, re *regexp.Regexp, limit int) ([]Match, bool) {
	locs := re.FindAllIndex(buf, limit+1)
	if len(locs) == 0 {
		return nil, false
	}
	hits := make([]Match, 0, min(limit, len(locs)))
	relLine := 1
	lastPos := 0
	truncated := false
	for _, loc := range locs {
		s, e := loc[0], loc[1]
		if s >= logicalLen {
			break
		}
		if len(hits) >= limit {
			truncated = true
			break
		}
		relLine += bytes.Count(buf[lastPos:s], []byte{'\n'})
		lastPos = s
		lineStart := bytes.LastIndexByte(buf[:s], '\n') + 1
		lineEnd := bytes.IndexByte(buf[s:], '\n')
		if lineEnd < 0 {
			lineEnd = len(buf)
		} else {
			lineEnd += s
		}
		previewBytes := truncateUTF8Bytes(bytes.TrimSuffix(buf[lineStart:lineEnd], []byte{'\r'}), maxPreviewBytes)
		hits = append(hits, Match{
			Line:    relLine,
			Column:  utf8.RuneCount(buf[lineStart:s]) + 1,
			Offset:  baseOffset + int64(s),
			End:     baseOffset + int64(e),
			Preview: string(previewBytes),
		})
	}
	return hits, truncated
}

func truncateUTF8Bytes(b []byte, maxBytes int) []byte {
	if len(b) <= maxBytes {
		return b
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(b[cut]) {
		cut--
	}
	return b[:cut]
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
