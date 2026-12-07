package bree

import (
	"strings"
	"testing"
)

func TestCheckVersions(t *testing.T) {
	if err := checkVersions("0.1.0", "0.1.0"); err != nil {
		t.Fatal(err)
	}
	err := checkVersions("0.1.0", "0.2.0")
	if err == nil || !strings.Contains(err.Error(), "the linked libbree is version 0.2.0, but this bree-go was written for 0.1.0") {
		t.Fatalf("got %v", err)
	}
}

func TestAMismatchedLibraryIsRefused(t *testing.T) {
	saved := errVersion
	defer func() { errVersion = saved }()
	errVersion = checkVersions("0.1.0", "0.0.9")
	if _, err := Open(Bundle{Root: "rules"}, WithDir(t.TempDir())); err != errVersion {
		t.Fatalf("Open: got %v", err)
	}
	if _, err := GenerateGo(".", "rules", nil); err != errVersion {
		t.Fatalf("GenerateGo: got %v", err)
	}
}
