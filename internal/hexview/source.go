// Package hexview provides byte-oriented file access and editing, independent of
// the document and text editor pipelines. It never interprets NUL as end of text.
package hexview

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
)

const (
	PageSize   = 64 << 10
	CachePages = 64
)

var (
	ErrInvalidOffset = errors.New("hexview: negative or out-of-range byte offset")
	ErrInvalidWindow = errors.New("hexview: rows must be nonnegative and bytes per row positive")
	ErrNotRegular    = errors.New("hexview: source must be a regular file")
)

// Row owns its Bytes; modifying them does not affect the source or its cache.
type Row struct {
	Offset int64
	Bytes  []byte
}

type page struct {
	offset int64
	data   []byte
	n      int
	used   uint64
}

// Source is a concurrent-safe, read-only regular-file reader. Its LRU owns at
// most 4 MiB of byte storage. Eviction reuses that storage, including during
// searches; neither file length nor bytes scanned increase the cache allocation.
// Call Refresh to observe external changes. Reads/searches are not filesystem
// snapshots when another process writes or Refresh runs concurrently.
type Source struct {
	mu    sync.Mutex
	file  *os.File
	path  string
	info  os.FileInfo
	pages [CachePages]page
	clock uint64
}

func Open(path string) (*Source, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	f, err := openShared(path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = ErrNotRegular
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return &Source{file: f, path: path, info: info}, nil
}

func (s *Source) Size() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.info.Size()
}

// ReadAt implements io.ReaderAt, including a partial count with io.EOF.
// Zero-length reads succeed at any nonnegative offset on an open source.
func (s *Source) ReadAt(p []byte, off int64) (int, error) {
	if len(p) == 0 || off < 0 {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.readAt(p, off)
	}
	read := 0
	for len(p) > 0 {
		// Release the cache lock between pages so a large foreground read
		// cannot monopolize the source while a search is being canceled.
		width := min(len(p), PageSize-int(off%PageSize))
		s.mu.Lock()
		n, err := s.readAt(p[:width], off)
		s.mu.Unlock()
		read += n
		if err != nil {
			return read, err
		}
		p = p[n:]
		off += int64(n)
	}
	return read, nil
}

func (s *Source) readAt(p []byte, off int64) (int, error) {
	if s.file == nil {
		return 0, os.ErrClosed
	}
	if off < 0 {
		return 0, ErrInvalidOffset
	}
	read := 0
	for len(p) > 0 {
		if off >= s.info.Size() {
			return read, io.EOF
		}
		pg, err := s.loadPage(off / PageSize * PageSize)
		if err != nil {
			return read, err
		}
		index := int(off - pg.offset)
		if index >= pg.n {
			return read, io.EOF
		}
		// Cached pages may contain bytes past the observed size after a
		// concurrent external write; the Refresh size remains authoritative.
		available := min(int64(pg.n-index), s.info.Size()-off)
		n := copy(p, pg.data[index:index+int(available)])
		read += n
		off += int64(n)
		p = p[n:]
	}
	return read, nil
}

func (s *Source) loadPage(off int64) (*page, error) {
	s.clock++
	oldest := &s.pages[0]
	for i := range s.pages {
		pg := &s.pages[i]
		if pg.data != nil && pg.offset == off {
			pg.used = s.clock
			return pg, nil
		}
		if pg.used < oldest.used {
			oldest = pg
		}
	}
	if oldest.data == nil {
		oldest.data = make([]byte, PageSize)
	}
	n, err := s.file.ReadAt(oldest.data, off)
	if err != nil && err != io.EOF {
		oldest.offset, oldest.used, oldest.n = -1, 0, 0
		return nil, err
	}
	oldest.offset, oldest.n, oldest.used = off, n, s.clock
	return oldest, nil
}

// Window starts at the exact byte offset (no row alignment). EOF itself yields
// an empty window; an offset beyond EOF yields io.EOF. Each row owns a copy.
func (s *Source) Window(offset int64, rows, bytesPerRow int) ([]Row, error) {
	s.mu.Lock()
	closed, size := s.file == nil, s.info.Size()
	s.mu.Unlock()
	if closed {
		return nil, os.ErrClosed
	}
	if offset < 0 {
		return nil, ErrInvalidOffset
	}
	if rows < 0 || bytesPerRow <= 0 {
		return nil, ErrInvalidWindow
	}
	if offset > size {
		return nil, io.EOF
	}
	remaining := size - offset
	available := remaining / int64(bytesPerRow)
	if remaining%int64(bytesPerRow) != 0 {
		available++
	}
	if int64(rows) > available {
		rows = int(available)
	}
	result := make([]Row, 0, rows)
	for range rows {
		width := int64(bytesPerRow)
		if width > remaining {
			width = remaining
		}
		p := make([]byte, int(width))
		n, err := s.ReadAt(p, offset)
		if n > 0 {
			result = append(result, Row{Offset: offset, Bytes: p[:n]})
		}
		if err != nil {
			return result, err
		}
		offset += int64(n)
		remaining -= int64(n)
	}
	return result, nil
}

func sameVersion(a, b os.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

// Refresh follows path replacements as well as growth, truncation and mtime
// changes. It invalidates every page on change. Changes preserving identity,
// size and mtime cannot be detected through metadata alone.
func (s *Source) Refresh() (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.file == nil {
		return false, os.ErrClosed
	}
	f, err := openShared(s.path)
	if err != nil {
		return false, err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = ErrNotRegular
	}
	if err != nil {
		_ = f.Close()
		return false, err
	}
	if sameVersion(s.info, info) {
		return false, f.Close()
	}
	old := s.file
	s.file, s.info = f, info
	for i := range s.pages {
		// Retain storage for reuse, but mark every page invalid.
		s.pages[i].offset, s.pages[i].used, s.pages[i].n = -1, 0, 0
	}
	return true, old.Close()
}

func (s *Source) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.file == nil {
		return nil
	}
	err := s.file.Close()
	s.file = nil
	s.pages = [CachePages]page{}
	return err
}
