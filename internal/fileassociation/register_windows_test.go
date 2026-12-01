package fileassociation

import (
	"fmt"
	"os"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestWriteEntriesToCurrentUser(t *testing.T) {
	path := fmt.Sprintf(`Software\VivaPadAssociationTest%d`, os.Getpid())
	name := "candidate"
	value := `"C:\Program Files\VivaPad\vivapad.exe" "%1"`
	t.Cleanup(func() {
		if err := registry.DeleteKey(registry.CURRENT_USER, path); err != nil {
			t.Error(err)
		}
	})
	if err := writeEntries([]entry{{Path: path, Name: name, Value: value}}); err != nil {
		t.Fatal(err)
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer key.Close()
	got, _, err := key.GetStringValue(name)
	if err != nil || got != value {
		t.Fatalf("registered command = %q, err = %v", got, err)
	}
}
