package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWriteFileKeepsModeAndSymlink(t *testing.T) {
	dir := t.TempDir()
	target, link := filepath.Join(dir, "a.css"), filepath.Join(dir, "link.css")
	if err := os.WriteFile(target, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
	if err := writeFile(link, []byte("new")); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(target)
	info, _ := os.Lstat(link)
	mode, _ := os.Stat(target)
	// Windows reports a synthetic permission mask, so only Unix checks 0600.
	if string(data) != "new" || info.Mode()&os.ModeSymlink == 0 || (runtime.GOOS != "windows" && mode.Mode().Perm() != 0600) {
		t.Fatalf("%q %v %v", data, info.Mode(), mode.Mode())
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Fatalf("temporary file left behind: %v", entries)
	}
	if err := writeFile(os.DevNull, []byte("x")); err != nil {
		t.Fatal(err)
	}
	fresh := filepath.Join(dir, "nested", "out.css")
	if err := writeFile(fresh, []byte("fresh")); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(fresh); err != nil || string(data) != "fresh" {
		t.Fatalf("%q %v", data, err)
	}
	blocked := filepath.Join(dir, "file-as-dir")
	if err := os.WriteFile(blocked, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(filepath.Join(blocked, "out.css"), []byte("nope")); err == nil {
		t.Fatal("expected mkdir failure")
	}
}

func TestCancelWhileReadingStdin(t *testing.T) {
	reader, writer := io.Pipe()
	defer writer.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := readAll(ctx, reader)
	if err == nil || !strings.Contains(err.Error(), "PROCESS_CANCELLED") {
		t.Fatalf("got %v", err)
	}
}
