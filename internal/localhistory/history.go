package localhistory

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	MaxFileSize       = 4 << 20
	MaxEntriesPerFile = 25
)

// Entry describes one saved snapshot of a file in Local History.
type Entry struct {
	ID        string    `json:"id"`
	Timestamp time.Time `json:"timestamp"`
	Reason    string    `json:"reason"`
	Digest    string    `json:"digest"`
	Bytes     int       `json:"bytes"`
	Lines     int       `json:"lines"`
}

// Store persists deduplicated per-file snapshots inside a root directory.
type Store struct {
	root string
	now  func() time.Time
}

// NewStore creates a Local History store rooted at dir.
func NewStore(root string) *Store {
	return &Store{root: root, now: time.Now}
}

func (s *Store) bucketDir(filePath string) string {
	clean := filepath.Clean(strings.TrimSpace(filePath))
	sum := sha256.Sum256([]byte(clean))
	return filepath.Join(s.root, hex.EncodeToString(sum[:12]))
}

func (s *Store) loadIndex(bucket string) ([]Entry, error) {
	raw, err := os.ReadFile(filepath.Join(bucket, "index.json"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []Entry
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, err
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].Timestamp.After(entries[j].Timestamp)
	})
	return entries, nil
}

func (s *Store) saveIndex(bucket string, entries []Entry) error {
	raw, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(bucket, "index.json.tmp")
	if err := os.WriteFile(tmp, raw, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(bucket, "index.json"))
}

// Record stores content for filePath if non-empty, <= MaxFileSize, and distinct from the latest snapshot.
func (s *Store) Record(filePath string, content []byte, reason string) (Entry, bool, error) {
	if s == nil || s.root == "" || strings.TrimSpace(filePath) == "" || len(content) == 0 || len(content) > MaxFileSize {
		return Entry{}, false, nil
	}
	bucket := s.bucketDir(filePath)
	if err := os.MkdirAll(bucket, 0700); err != nil {
		return Entry{}, false, err
	}
	entries, err := s.loadIndex(bucket)
	if err != nil {
		entries = nil
	}
	sum := sha256.Sum256(content)
	digest := hex.EncodeToString(sum[:])
	if len(entries) > 0 && entries[0].Digest == digest {
		return Entry{}, false, nil
	}
	now := s.now().UTC()
	id := fmt.Sprintf("%d-%s", now.UnixNano(), digest[:8])
	lines := bytes.Count(content, []byte{'\n'}) + 1
	entry := Entry{
		ID:        id,
		Timestamp: now,
		Reason:    reason,
		Digest:    digest,
		Bytes:     len(content),
		Lines:     lines,
	}
	snapPath := filepath.Join(bucket, id+".snap")
	if err := os.WriteFile(snapPath, content, 0600); err != nil {
		return Entry{}, false, err
	}
	entries = append([]Entry{entry}, entries...)
	if len(entries) > MaxEntriesPerFile {
		for _, old := range entries[MaxEntriesPerFile:] {
			_ = os.Remove(filepath.Join(bucket, old.ID+".snap"))
		}
		entries = entries[:MaxEntriesPerFile]
	}
	if err := s.saveIndex(bucket, entries); err != nil {
		return Entry{}, false, err
	}
	return entry, true, nil
}

// List returns snapshots for filePath, newest first.
func (s *Store) List(filePath string) ([]Entry, error) {
	if s == nil || s.root == "" || strings.TrimSpace(filePath) == "" {
		return nil, nil
	}
	return s.loadIndex(s.bucketDir(filePath))
}

// Read returns the raw bytes of snapshot id for filePath.
func (s *Store) Read(filePath, id string) ([]byte, error) {
	if s == nil || s.root == "" || strings.TrimSpace(filePath) == "" || strings.TrimSpace(id) == "" {
		return nil, os.ErrNotExist
	}
	cleanID := filepath.Base(id)
	return os.ReadFile(filepath.Join(s.bucketDir(filePath), cleanID+".snap"))
}

// Clear removes all snapshots for filePath.
func (s *Store) Clear(filePath string) error {
	if s == nil || s.root == "" || strings.TrimSpace(filePath) == "" {
		return nil
	}
	return os.RemoveAll(s.bucketDir(filePath))
}
