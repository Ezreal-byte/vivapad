package main

import (
	"strings"
	"testing"
)

func TestLightweightPlainASCIIKeepsControlRepresentationsWhenNeeded(t *testing.T) {
	state := newModel()
	if !lightweightPlainASCII(strings.Repeat("log item 123\n", 32)) {
		t.Fatal("ordinary ASCII text should use the fast representation path")
	}
	for _, value := range []string{"row\x01tail", "row\x7ftail", "row\u200b", "row\u2028"} {
		if lightweightPlainASCII(value) {
			t.Fatalf("representation-bearing text was treated as plain: %q", value)
		}
	}
	if len(state.codeRepresentations()) == 0 {
		t.Fatal("test requires visible control representations in default settings")
	}
}
