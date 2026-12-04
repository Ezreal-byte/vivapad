package extension

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"vivapad/internal/privatejson"
)

type grantKey struct {
	ExtID        string `json:"ext_id"`
	CommandID    string `json:"command_id"`
	ManifestHash string `json:"manifest_hash"`
	BinaryHash   string `json:"binary_hash"`
}

type GrantRecord struct {
	ExtID        string   `json:"ext_id"`
	CommandID    string   `json:"command_id"`
	ManifestHash string   `json:"manifest_hash"`
	BinaryHash   string   `json:"binary_hash"`
	Permissions  []string `json:"permissions,omitempty"`
}

type GrantStore struct {
	mu     sync.Mutex
	path   string
	once   map[grantKey]bool
	always map[grantKey]GrantRecord
}

func LoadGrants(path string) (*GrantStore, error) {
	s := &GrantStore{
		path:   path,
		once:   make(map[grantKey]bool),
		always: make(map[grantKey]GrantRecord),
	}
	if path == "" {
		return s, nil
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	var records []GrantRecord
	if err := json.Unmarshal(raw, &records); err != nil {
		return s, err
	}
	for _, rec := range records {
		s.always[grantKey{
			ExtID:        rec.ExtID,
			CommandID:    rec.CommandID,
			ManifestHash: rec.ManifestHash,
			BinaryHash:   rec.BinaryHash,
		}] = rec
	}
	return s, nil
}

func makeGrantKey(ext LoadedExtension, cmdID string) grantKey {
	return grantKey{
		ExtID:        ext.Manifest.ID,
		CommandID:    cmdID,
		ManifestHash: ext.ManifestHash,
		BinaryHash:   ext.BinaryHash,
	}
}

// Check reports whether ext/cmdID is currently authorized (and consumes any one-time grant).
func (s *GrantStore) Check(ext LoadedExtension, cmdID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := makeGrantKey(ext, cmdID)
	if s.always[key].ExtID != "" {
		return true
	}
	if s.once[key] {
		return true
	}
	return false
}

// ConsumeOnce clears a one-time grant after execution completes.
func (s *GrantStore) ConsumeOnce(ext LoadedExtension, cmdID string) {
	s.mu.Lock()
	delete(s.once, makeGrantKey(ext, cmdID))
	s.mu.Unlock()
}

func (s *GrantStore) GrantOnce(ext LoadedExtension, cmdID string) {
	s.mu.Lock()
	s.once[makeGrantKey(ext, cmdID)] = true
	s.mu.Unlock()
}

func (s *GrantStore) GrantAlways(ext LoadedExtension, cmd CommandSpec) error {
	s.mu.Lock()
	key := makeGrantKey(ext, cmd.ID)
	s.always[key] = GrantRecord{
		ExtID:        ext.Manifest.ID,
		CommandID:    cmd.ID,
		ManifestHash: ext.ManifestHash,
		BinaryHash:   ext.BinaryHash,
		Permissions:  append([]string(nil), cmd.Permissions...),
	}
	err := s.saveLocked()
	s.mu.Unlock()
	return err
}

func (s *GrantStore) HasPersistentGrant(extID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k := range s.always {
		if k.ExtID == extID {
			return true
		}
	}
	return false
}

func (s *GrantStore) RevokeExtension(extID string) error {
	s.mu.Lock()
	for k := range s.always {
		if k.ExtID == extID {
			delete(s.always, k)
		}
	}
	for k := range s.once {
		if k.ExtID == extID {
			delete(s.once, k)
		}
	}
	err := s.saveLocked()
	s.mu.Unlock()
	return err
}

func (s *GrantStore) ResetAll() error {
	s.mu.Lock()
	clear(s.always)
	clear(s.once)
	err := s.saveLocked()
	s.mu.Unlock()
	return err
}

func (s *GrantStore) saveLocked() error {
	if s.path == "" {
		return nil
	}
	records := make([]GrantRecord, 0, len(s.always))
	for _, rec := range s.always {
		records = append(records, rec)
	}
	data, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".vivapad-grants-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		_ = tmp.Close()
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0600); err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	cleanup = false
	return privatejson.Replace(tmpName, s.path)
}
