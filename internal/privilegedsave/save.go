package privilegedsave

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

var ErrChanged = errors.New("file changed before authorized save")
var ErrCanceled = errors.New("administrator authorization canceled")

type Request struct {
	Target  string   `json:"target"`
	Payload string   `json:"payload"`
	Before  [32]byte `json:"before"`
	After   [32]byte `json:"after"`
}

func (request Request) Encode() (string, error) {
	data, err := json.Marshal(request)
	return base64.RawURLEncoding.EncodeToString(data), err
}

func Decode(encoded string) (Request, error) {
	var request Request
	data, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return request, err
	}
	if err := json.Unmarshal(data, &request); err != nil {
		return request, err
	}
	return request, nil
}

// Save stages exactly this buffer; the OS-specific prompt authorizes only its
// replacement of the already opened destination.
func Save(target string, before, after []byte) error {
	stage, err := os.CreateTemp("", "vivapad-authorized-save-*")
	if err != nil {
		return err
	}
	defer os.Remove(stage.Name())
	if _, err := stage.Write(after); err != nil {
		stage.Close()
		return err
	}
	if err := stage.Close(); err != nil {
		return err
	}
	request := Request{Target: target, Payload: stage.Name(), Before: sha256.Sum256(before), After: sha256.Sum256(after)}
	if err := authorizeWithSession(request); err != nil {
		return err
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return err
	}
	if sha256.Sum256(data) != request.After {
		return ErrChanged
	}
	return nil
}

// Apply is the sole operation executed after an OS authorization prompt.
func Apply(request Request) error {
	if !filepath.IsAbs(request.Target) || !filepath.IsAbs(request.Payload) || request.Target == request.Payload {
		return errors.New("authorized save requires absolute target and payload paths")
	}
	info, err := os.Lstat(request.Target)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0222 == 0 {
		return fmt.Errorf("%s: %w", request.Target, os.ErrPermission)
	}
	before, err := os.ReadFile(request.Target)
	if err != nil {
		return err
	}
	if sha256.Sum256(before) != request.Before {
		return ErrChanged
	}
	stagedInfo, err := os.Lstat(request.Payload)
	if err != nil {
		return err
	}
	if !stagedInfo.Mode().IsRegular() || runtime.GOOS != "windows" && stagedInfo.Mode().Perm()&0077 != 0 {
		return errors.New("authorized save payload is not a private regular file")
	}
	data, err := os.ReadFile(request.Payload)
	if err != nil {
		return err
	}
	if sha256.Sum256(data) != request.After {
		return ErrChanged
	}
	file, err := os.CreateTemp(filepath.Dir(request.Target), ".vivapad-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Chmod(info.Mode().Perm()); err != nil {
		file.Close()
		return err
	}
	if err := preserveOwnership(file, info); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	current, err := os.Lstat(request.Target)
	if err != nil {
		return err
	}
	if !os.SameFile(info, current) || !current.Mode().IsRegular() {
		return ErrChanged
	}
	before, err = os.ReadFile(request.Target)
	if err != nil || sha256.Sum256(before) != request.Before {
		return ErrChanged
	}
	return replaceFile(file.Name(), request.Target)
}
