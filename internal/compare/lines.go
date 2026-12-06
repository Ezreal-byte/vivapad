package compare

import (
	"slices"
	"sort"
	"strings"
)

type Hunk struct {
	LeftStart, LeftEnd, RightStart, RightEnd int
}

// Options configures line-matching normalization during line diffing.
type Options struct {
	IgnoreWhitespace bool
	IgnoreCase       bool
	IgnoreEOL        bool
}

func (hunk Hunk) Range(side int) (start, end int) {
	if side == 0 {
		return hunk.LeftStart, hunk.LeftEnd
	}
	return hunk.RightStart, hunk.RightEnd
}

type LineDiff struct {
	Hunks       []Hunk
	Approximate bool
}

func (diff LineDiff) PeerLine(side, line int) int {
	index := sort.Search(len(diff.Hunks), func(index int) bool {
		_, end := diff.Hunks[index].Range(side)
		return end > line
	})
	if index < len(diff.Hunks) {
		hunk := diff.Hunks[index]
		start, end := hunk.Range(side)
		peerStart, peerEnd := hunk.Range(1 - side)
		if line >= start {
			return peerStart + (line-start)*(peerEnd-peerStart)/(end-start)
		}
	}
	if index != 0 {
		_, end := diff.Hunks[index-1].Range(side)
		_, peerEnd := diff.Hunks[index-1].Range(1 - side)
		return peerEnd + line - end
	}
	return line
}

// FormatUnifiedHunk renders one Hunk as a standard unified-diff patch snippet
// using precomputed line-start byte tables (or splitting lines if starts are nil).
func FormatUnifiedHunk(left, right string, leftStarts, rightStarts []int, hunk Hunk) string {
	sliceLine := func(src string, starts []int, idx int) string {
		if idx < 0 || idx >= len(starts) {
			return ""
		}
		s := starts[idx]
		e := len(src)
		if idx+1 < len(starts) {
			e = starts[idx+1]
		}
		s = min(max(0, s), len(src))
		e = min(max(s, e), len(src))
		line := src[s:e]
		line = strings.TrimSuffix(line, "\n")
		line = strings.TrimSuffix(line, "\r")
		return line
	}
	buildStarts := func(src string) []int {
		st := []int{0}
		for i := 0; i < len(src); i++ {
			if src[i] == '\n' {
				st = append(st, i+1)
			}
		}
		return st
	}
	if len(leftStarts) == 0 {
		leftStarts = buildStarts(left)
	}
	if len(rightStarts) == 0 {
		rightStarts = buildStarts(right)
	}
	lCount := max(0, hunk.LeftEnd-hunk.LeftStart)
	rCount := max(0, hunk.RightEnd-hunk.RightStart)
	var b strings.Builder
	b.WriteString("@@ -")
	b.WriteString(itoaDiff(hunk.LeftStart + 1))
	b.WriteByte(',')
	b.WriteString(itoaDiff(lCount))
	b.WriteString(" +")
	b.WriteString(itoaDiff(hunk.RightStart + 1))
	b.WriteByte(',')
	b.WriteString(itoaDiff(rCount))
	b.WriteString(" @@\n")
	for i := hunk.LeftStart; i < hunk.LeftEnd; i++ {
		b.WriteByte('-')
		b.WriteString(sliceLine(left, leftStarts, i))
		b.WriteByte('\n')
	}
	for i := hunk.RightStart; i < hunk.RightEnd; i++ {
		b.WriteByte('+')
		b.WriteString(sliceLine(right, rightStarts, i))
		b.WriteByte('\n')
	}
	return b.String()
}

func itoaDiff(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func DiffLines(left, right string) LineDiff {
	return DiffLinesWithOptions(left, right, Options{})
}

// DiffLinesWithOptions computes a minimal line diff after applying the requested normalization options.
func DiffLinesWithOptions(left, right string, options Options) LineDiff {
	if left == right {
		return LineDiff{}
	}
	leftLines := splitTextLines(left)
	rightLines := splitTextLines(right)
	if options.IgnoreWhitespace || options.IgnoreCase || options.IgnoreEOL {
		leftLines = normalizeCompareLines(leftLines, options)
		rightLines = normalizeCompareLines(rightLines, options)
	}
	result := LineDiff{}
	work := 2_000_000
	result.diff(leftLines, rightLines, 0, 0, &work, 0)
	return result
}

func normalizeCompareLines(lines []string, options Options) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = normalizeCompareLine(line, options)
	}
	return out
}

func normalizeCompareLine(line string, options Options) string {
	eol := ""
	switch {
	case strings.HasSuffix(line, "\r\n"):
		eol = "\r\n"
		line = line[:len(line)-2]
	case strings.HasSuffix(line, "\n"):
		eol = "\n"
		line = line[:len(line)-1]
	case strings.HasSuffix(line, "\r"):
		eol = "\r"
		line = line[:len(line)-1]
	}
	if options.IgnoreWhitespace {
		line = strings.Join(strings.Fields(line), " ")
	}
	if options.IgnoreCase {
		line = strings.ToLower(line)
	}
	if options.IgnoreEOL {
		eol = ""
	}
	return line + eol
}

func splitTextLines(value string) []string {
	lines := strings.SplitAfter(value, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

type linePair struct{ left, right int }

func (result *LineDiff) diff(left, right []string, leftBase, rightBase int, work *int, depth int) {
	for len(left) != 0 && len(right) != 0 && left[0] == right[0] {
		left, right = left[1:], right[1:]
		leftBase, rightBase = leftBase+1, rightBase+1
	}
	for len(left) != 0 && len(right) != 0 && left[len(left)-1] == right[len(right)-1] {
		left, right = left[:len(left)-1], right[:len(right)-1]
	}
	add := func(leftStart, leftEnd, rightStart, rightEnd int) {
		if leftStart != leftEnd || rightStart != rightEnd {
			result.Hunks = append(result.Hunks, Hunk{leftBase + leftStart, leftBase + leftEnd, rightBase + rightStart, rightBase + rightEnd})
		}
	}
	if len(left) == 0 || len(right) == 0 {
		add(0, len(left), 0, len(right))
		return
	}
	if pairs, exact := myersMatches(left, right, work); exact {
		leftAt, rightAt := 0, 0
		for _, pair := range pairs {
			add(leftAt, pair.left, rightAt, pair.right)
			leftAt, rightAt = pair.left+1, pair.right+1
		}
		add(leftAt, len(left), rightAt, len(right))
		return
	}
	anchors, shared := uniqueAnchors(left, right)
	if len(anchors) == 0 || depth >= 8 {
		result.Approximate = result.Approximate || shared
		add(0, len(left), 0, len(right))
		return
	}
	leftAt, rightAt := 0, 0
	for _, pair := range anchors {
		result.diff(left[leftAt:pair.left], right[rightAt:pair.right], leftBase+leftAt, rightBase+rightAt, work, depth+1)
		leftAt, rightAt = pair.left+1, pair.right+1
	}
	result.diff(left[leftAt:], right[rightAt:], leftBase+leftAt, rightBase+rightAt, work, depth+1)
}

func myersMatches(left, right []string, work *int) ([]linePair, bool) {
	const maxDistance = 512
	if max(len(left), len(right))-min(len(left), len(right)) > maxDistance {
		return nil, false
	}
	trace := make([][]int, 0, min(maxDistance+1, len(left)+len(right)+1))
	for distance := 0; distance <= min(maxDistance, len(left)+len(right)); distance++ {
		row := make([]int, distance+1)
		trace = append(trace, row)
		for diagonal := -distance; diagonal <= distance; diagonal += 2 {
			*work--
			if *work < 0 {
				return nil, false
			}
			leftAt := 0
			if distance > 0 {
				previous := trace[distance-1]
				from := previousDiagonal(previous, distance, diagonal)
				leftAt = previous[(from+distance-1)/2]
				if from < diagonal {
					leftAt++
				}
			}
			rightAt := leftAt - diagonal
			for leftAt < len(left) && rightAt < len(right) && left[leftAt] == right[rightAt] {
				leftAt, rightAt = leftAt+1, rightAt+1
				*work--
				if *work < 0 {
					return nil, false
				}
			}
			row[(diagonal+distance)/2] = leftAt
			if leftAt == len(left) && rightAt == len(right) {
				return traceMatches(trace, leftAt, rightAt), true
			}
		}
	}
	return nil, false
}

func previousDiagonal(row []int, distance, diagonal int) int {
	if diagonal == -distance || diagonal != distance && row[(diagonal-1+distance-1)/2] < row[(diagonal+1+distance-1)/2] {
		return diagonal + 1
	}
	return diagonal - 1
}

func traceMatches(trace [][]int, leftAt, rightAt int) []linePair {
	var pairs []linePair
	for distance := len(trace) - 1; distance >= 0; distance-- {
		beforeLeft, beforeRight := 0, 0
		if distance > 0 {
			previous := trace[distance-1]
			from := previousDiagonal(previous, distance, leftAt-rightAt)
			beforeLeft = previous[(from+distance-1)/2]
			beforeRight = beforeLeft - from
		}
		for leftAt > beforeLeft && rightAt > beforeRight {
			leftAt, rightAt = leftAt-1, rightAt-1
			pairs = append(pairs, linePair{leftAt, rightAt})
		}
		leftAt, rightAt = beforeLeft, beforeRight
	}
	slices.Reverse(pairs)
	return pairs
}

func uniqueAnchors(left, right []string) ([]linePair, bool) {
	type positions struct{ left, right int }
	counts := make(map[string]positions, len(left))
	for index, line := range left {
		entry := counts[line]
		if entry.left == 0 {
			entry.left = index + 1
		} else {
			entry.left = -1
		}
		counts[line] = entry
	}
	shared := false
	for index, line := range right {
		if entry, ok := counts[line]; ok {
			shared = true
			if entry.right == 0 {
				entry.right = index + 1
			} else {
				entry.right = -1
			}
			counts[line] = entry
		}
	}
	var tails, previous []int
	var pairs []linePair
	for index, line := range left {
		entry := counts[line]
		if entry.left != index+1 || entry.right <= 0 {
			continue
		}
		rightAt := entry.right - 1
		position := sort.Search(len(tails), func(index int) bool { return pairs[tails[index]].right >= rightAt })
		parent := -1
		if position > 0 {
			parent = tails[position-1]
		}
		if position == len(tails) {
			tails = append(tails, len(pairs))
		} else {
			tails[position] = len(pairs)
		}
		pairs = append(pairs, linePair{index, rightAt})
		previous = append(previous, parent)
	}
	anchors := make([]linePair, len(tails))
	if len(tails) > 0 {
		index := tails[len(tails)-1]
		for position := len(anchors) - 1; position >= 0; position-- {
			anchors[position], index = pairs[index], previous[index]
		}
	}
	return anchors, shared
}
