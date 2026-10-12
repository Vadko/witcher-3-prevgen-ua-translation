package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestJoinParts(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "logo.usm")
	os.WriteFile(p+".part1", []byte("abc"), 0o644)
	os.WriteFile(p+".part2", []byte("def"), 0o644)
	if err := joinParts(p); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "abcdef" {
		t.Fatalf("got %q", b)
	}
	os.WriteFile(p+".part1", []byte("xyz"), 0o644)
	if err := joinParts(p); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "abcdef" {
		t.Fatal("existing file must be kept")
	}
}

// The payload in the repository must list a file for every entry of files.txt.
func TestPayloadComplete(t *testing.T) {
	root := filepath.Join("..", "..", "_witcher3_ua", "payload")
	for _, v := range []string{"prevgen", "nextgen"} {
		lines := readLines(filepath.Join(root, v, "files.txt"))
		if len(lines) == 0 {
			t.Fatalf("%s: files.txt is empty", v)
		}
		for _, l := range lines {
			rel := l[66:]
			if md5File(filepath.Join(root, v, filepath.FromSlash(rel))) != l[33:65] {
				t.Errorf("%s: %s does not match files.txt", v, rel)
			}
		}
	}
}
