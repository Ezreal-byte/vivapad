package updater

import (
	"runtime"
	"testing"

	"github.com/vivaui/viva/update"
)

func TestInstallVersionPreservesStableAndMapsBetaBundle(t *testing.T) {
	for _, test := range []struct {
		channel, version, want string
	}{
		{"stable", "0.1.0", "0.1.0"},
		{"beta", "0.1.0-beta.2", "0.1.0"},
		{"beta", "0.1.0-beta.10", "0.1.0"},
	} {
		if got := installVersion(test.channel, test.version); got != test.want {
			t.Errorf("installVersion(%q, %q) = %q, want %q", test.channel, test.version, got, test.want)
		}
	}
}

func TestInstallMapsOnlyDarwinBetaBundleVersion(t *testing.T) {
	got := ""
	engine := &Engine{channel: "beta", install: func(options update.InstallOptions, quit func()) error {
		got = options.Version
		return nil
	}}
	prepared := &Prepared{engine: engine, options: update.InstallOptions{Version: "0.1.0-beta.2", Artifact: "archive.zip"}}
	if err := engine.Install(prepared, func() {}); err != nil {
		t.Fatal(err)
	}
	want := "0.1.0-beta.2"
	if runtime.GOOS == "darwin" {
		want = "0.1.0"
	}
	if got != want {
		t.Fatalf("installer version = %q, want %q", got, want)
	}
}
