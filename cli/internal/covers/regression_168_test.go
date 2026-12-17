package covers

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMalformedUTF8DiagnosticUsesOneReplacementForTruncatedRune(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "bad.py")
	raw := []byte{'#', ' ', '@', 'c', 'o', 'v', 'e', 'r', 's', '(', 0xe2, 0x82}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	_, diags, _, err := ScanRepoAttachmentsWithTexts(root, []string{"."})
	if err != nil {
		t.Fatal(err)
	}
	if len(diags) == 0 || !strings.HasSuffix(diags[0].Detail, "\ufffd") || strings.HasSuffix(diags[0].Detail, "\ufffd\ufffd") {
		t.Fatalf("diagnostics = %+v, want one trailing replacement", diags)
	}
}

func TestDirectoryWalkSkipsOutsideSymlinksAndDirectoryLinks(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "outside.py"), []byte("# @covers(a/FT-01)\ndef test_a(): pass\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "outside.py"), filepath.Join(root, "link.py")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "linked-dir")); err != nil {
		t.Fatal(err)
	}
	attachments, _, _, err := ScanRepoAttachmentsWithTexts(root, []string{"."})
	if err != nil || len(attachments) != 0 {
		t.Fatalf("ScanRepoAttachmentsWithTexts = (%v, %v), want no outside claims", attachments, err)
	}
}
