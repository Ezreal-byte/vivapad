package hexview

import (
	"context"
	"errors"
	"io"
	"os"
)

var ErrEmptyPattern = errors.New("hexview: search pattern must not be empty")

// Search returns the first match whose starting offset is >= start (forward)
// or <= start (backward), inclusively, without wrapping. Backward starts beyond
// EOF are clamped. A miss is (0, false, nil). Memory is O(PageSize + len(pattern))
// beyond the bounded cache. Cancellation is checked before and after each page
// read, during prefix construction, and at most every 256 scanned bytes. An OS
// file read already in progress cannot be interrupted by context cancellation.
func (s *Source) Search(ctx context.Context, pattern []byte, start int64, backward bool) (int64, bool, error) {
	if err := ctx.Err(); err != nil {
		return 0, false, err
	}
	if start < 0 {
		return 0, false, ErrInvalidOffset
	}
	if len(pattern) == 0 {
		return 0, false, ErrEmptyPattern
	}
	s.mu.Lock()
	closed := s.file == nil
	size := s.info.Size()
	s.mu.Unlock()
	if closed {
		return 0, false, os.ErrClosed
	}
	return searchBytes(ctx, s, size, pattern, start, backward)
}

// searchBytes shares the bounded streaming search between disk and edit buffers.
func searchBytes(ctx context.Context, reader io.ReaderAt, size int64, pattern []byte, start int64, backward bool) (int64, bool, error) {
	if err := ctx.Err(); err != nil {
		return 0, false, err
	}
	if start < 0 {
		return 0, false, ErrInvalidOffset
	}
	if len(pattern) == 0 {
		return 0, false, ErrEmptyPattern
	}
	m := int64(len(pattern))
	if m > size {
		return 0, false, nil
	}
	if !backward && start > size-m {
		return 0, false, nil
	}
	// Reverse access to both haystack and needle avoids a second needle copy.
	at := func(i int) byte {
		if backward {
			return pattern[len(pattern)-1-i]
		}
		return pattern[i]
	}
	prefix := make([]int, len(pattern))
	for i, matched := 1, 0; i < len(pattern); i++ {
		if i&255 == 0 {
			if err := ctx.Err(); err != nil {
				return 0, false, err
			}
		}
		for matched > 0 && at(i) != at(matched) {
			if err := ctx.Err(); err != nil {
				return 0, false, err
			}
			matched = prefix[matched-1]
		}
		if at(i) == at(matched) {
			matched++
		}
		prefix[i] = matched
	}
	block := make([]byte, PageSize)
	matched := 0
	pos, end := start, size
	if backward {
		if start > size-m {
			start = size - m
		}
		pos, end = 0, start+m // exclusive end; no int64 overflow
	}
	for pos < end {
		if err := ctx.Err(); err != nil {
			return 0, false, err
		}
		lo, hi := pos, end
		if backward {
			lo = (end - 1) / PageSize * PageSize
		} else {
			hi = pos + min(int64(PageSize)-pos%PageSize, end-pos)
		}
		n, err := reader.ReadAt(block[:int(hi-lo)], lo)
		if cancelErr := ctx.Err(); cancelErr != nil {
			return 0, false, cancelErr
		}
		if err != nil && err != io.EOF {
			return 0, false, err
		}
		// A truncated file cannot satisfy this snapshot's search range.
		if n != int(hi-lo) {
			return 0, false, io.ErrUnexpectedEOF
		}
		for j := range n {
			if j&255 == 0 {
				if err := ctx.Err(); err != nil {
					return 0, false, err
				}
			}
			index := j
			if backward {
				index = n - 1 - j
			}
			b := block[index]
			for matched > 0 && b != at(matched) {
				if err := ctx.Err(); err != nil {
					return 0, false, err
				}
				matched = prefix[matched-1]
			}
			if b == at(matched) {
				matched++
			}
			if matched == len(pattern) {
				offset := lo + int64(index)
				if !backward {
					offset -= m - 1
				}
				if err := ctx.Err(); err != nil {
					return 0, false, err
				}
				return offset, true, nil
			}
		}
		if backward {
			end = lo
		} else {
			pos = hi
		}
	}
	return 0, false, ctx.Err()
}
