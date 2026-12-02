package largefile

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Size, modification time and even the change stamp can be equal after an
// external rewrite on a file system with coarse timestamps (observed on Windows
// CI). The content sample taken when the overlay was created must still catch
// it. verifyBaseContent is called directly so the check is deterministic on
// every platform instead of depending on timestamp granularity.
func TestOverlayBaseContentSampleDetectsSameSizeRewrite(t *testing.T) {
	big := make([]byte, 200<<10)
	for i := range big {
		big[i] = byte('a' + i%26)
	}
	for _, tc := range []struct {
		name   string
		source []byte
		change func(data []byte) []byte
		detect bool
	}{
		{"head of small file", []byte("alpha\nbeta\n"), func(d []byte) []byte { d[0] = 'A'; return d }, true},
		{"tail of small file", []byte("alpha\nbeta\n"), func(d []byte) []byte { d[len(d)-2] = 'A'; return d }, true},
		{"whole small file", []byte("alpha\n"), func([]byte) []byte { return []byte("omega\n") }, true},
		{"head of large file", big, func(d []byte) []byte { d[10] ^= 1; return d }, true},
		{"tail of large file", big, func(d []byte) []byte { d[len(d)-10] ^= 1; return d }, true},
		// Documented limit: bytes between the sampled head and tail are not read.
		{"unsampled middle of large file", big, func(d []byte) []byte { d[len(d)/2] ^= 1; return d }, false},
		{"unchanged", []byte("alpha\n"), func(d []byte) []byte { return d }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o, path := openOverlay(t, tc.source)
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			changed := tc.change(append([]byte(nil), tc.source...))
			if err := os.WriteFile(path, changed, 0600); err != nil {
				t.Fatal(err)
			}
			// Same size and same mtime: only the content sample can tell.
			if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
				t.Fatal(err)
			}
			err = o.verifyBaseContent()
			if tc.detect && !errors.Is(err, ErrChanged) {
				t.Fatalf("rewrite not detected: %v", err)
			}
			if !tc.detect && err != nil {
				t.Fatalf("unexpected rejection: %v", err)
			}
		})
	}
}

func TestOverlaySaveStillWorksWithUnchangedBase(t *testing.T) {
	o, path := openOverlay(t, []byte("alpha\n"))
	if err := o.Insert(0, []byte("edit")); err != nil {
		t.Fatal(err)
	}
	if err := o.Save(context.Background()); err != nil {
		t.Fatalf("unchanged base rejected: %v", err)
	}
	if got := string(readSaved(t, path)); got != "editalpha\n" {
		t.Fatalf("saved %q", got)
	}
	assertNoReplaceTemp(t, filepath.Dir(path))
}
