package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestStandaloneJSONRunner(t *testing.T) {
	config := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(config, []byte(`{"plugins":[{"name":"@postcss-go/discard-empty"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	var output, diagnostics bytes.Buffer
	if err := run(context.Background(), []string{"--config", config}, strings.NewReader("a{} b{color:red}"), &output, &diagnostics); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output.String(), "a{") || !strings.Contains(output.String(), "color:red") {
		t.Fatal(output.String())
	}
	output.Reset()
	if err := run(context.Background(), []string{"--list-plugins"}, strings.NewReader(""), &output, &diagnostics); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "discard-empty") {
		t.Fatal(output.String())
	}
}

func TestAssetsAndCancellation(t *testing.T) {
	dir := t.TempDir()
	if err := writeAsset(dir, "nested/file.txt", []byte("asset")); err != nil {
		t.Fatal(err)
	}
	if err := writeAsset(dir, "../escape.txt", nil); err == nil {
		t.Fatal("accepted escaping asset")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out bytes.Buffer
	if err := run(ctx, nil, strings.NewReader("a{}"), &out, &out); err == nil {
		t.Fatal("cancelled call succeeded")
	}
	if out.Len() != 0 {
		t.Fatal("cancelled call wrote output")
	}
}

func TestCLIOptionsAndErrors(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "in.css")
	if err := os.WriteFile(input, []byte("a{} b{color:red}"), 0600); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(dir, "config.json")
	if err := os.WriteFile(config, []byte(`{"plugins":[{"name":"@postcss-go/discard-empty"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	outCSS := filepath.Join(dir, "out", "out.css")
	var stdout, stderr bytes.Buffer
	if err := run(context.Background(), []string{"--config", config, "--from", "in.css", "--map", "--output", outCSS, input}, strings.NewReader(""), &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(outCSS); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), []string{"a.css", "b.css"}, strings.NewReader(""), &stdout, &stderr); err == nil {
		t.Fatal("expected extra arg error")
	}
	if err := run(context.Background(), []string{"--config", filepath.Join(dir, "missing.json")}, strings.NewReader("a{}"), &stdout, &stderr); err == nil {
		t.Fatal("missing config")
	}
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{"plugins":[]}{}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), []string{"--config", bad}, strings.NewReader("a{}"), &stdout, &stderr); err == nil {
		t.Fatal("trailing json")
	}
	unknown := filepath.Join(dir, "unknown.json")
	if err := os.WriteFile(unknown, []byte(`{"nope":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), []string{"--config", unknown}, strings.NewReader("a{}"), &stdout, &stderr); err == nil {
		t.Fatal("unknown field")
	}
	if err := run(context.Background(), []string{filepath.Join(dir, "missing.css")}, strings.NewReader(""), &stdout, &stderr); err == nil {
		t.Fatal("missing input")
	}
	if err := run(context.Background(), []string{"--config", config, "--assets-dir", dir}, strings.NewReader("a{}"), &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), []string{"--nope"}, strings.NewReader("a{}"), &stdout, &stderr); err == nil {
		t.Fatal("unknown flag")
	}
	stdout.Reset()
	if err := run(context.Background(), []string{"--map", "--from", "in.css"}, strings.NewReader("a{color:red}"), &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), []string{"-"}, strings.NewReader("a{color:red}"), &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	badPlugin := filepath.Join(dir, "bad-plugin.json")
	if err := os.WriteFile(badPlugin, []byte(`{"plugins":[{"name":"missing"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), []string{"--config", badPlugin}, strings.NewReader("a{}"), &stdout, &stderr); err == nil {
		t.Fatal("unknown plugin")
	}
}

func TestCLIWriteAndIOFailures(t *testing.T) {
	if err := run(context.Background(), nil, errReader{}, ioDiscard(), ioDiscard()); err == nil {
		t.Fatal("stdin read")
	}

	dir := t.TempDir()
	blocker := filepath.Join(dir, "file")
	if err := os.WriteFile(blocker, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(filepath.Join(blocker, "out.css"), []byte("a{}")); err == nil {
		t.Fatal("mkdir parent file")
	}
	if err := writeAsset(blocker, "a.txt", []byte("x")); err == nil {
		t.Fatal("asset dir is file")
	}
	if runtime.GOOS != "windows" {
		locked := filepath.Join(dir, "locked")
		if err := os.Mkdir(locked, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(locked, 0); err != nil {
			t.Fatal(err)
		}
		openRootErr := writeAsset(locked, "a.txt", []byte("x"))
		if err := os.Chmod(locked, 0700); err != nil {
			t.Fatal(err)
		}
		if openRootErr == nil {
			t.Fatal("unreadable asset dir")
		}
	}
	if err := writeAsset(dir, "file/child.txt", []byte("x")); err == nil {
		t.Fatal("asset parent is file")
	}

	input := filepath.Join(dir, "in.css")
	if err := os.WriteFile(input, []byte("a{color:red}"), 0600); err != nil {
		t.Fatal(err)
	}
	outCSS := filepath.Join(dir, "out.css")
	if err := os.Mkdir(outCSS+".map", 0700); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), []string{"--map", "--output", outCSS, input}, strings.NewReader(""), ioDiscard(), ioDiscard()); err == nil {
		t.Fatal("map path is directory")
	}

	child := filepath.Join(dir, "child.css")
	if err := os.WriteFile(child, []byte(".c{color:blue}"), 0600); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(dir, "import.json")
	if err := os.WriteFile(config, []byte(`{"plugins":[{"name":"@postcss-go/import"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(dir, "entry.css")
	if err := os.WriteFile(entry, []byte(`@import "child.css";`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), []string{"--config", config, entry}, strings.NewReader(""), ioDiscard(), errWriter{}); err == nil {
		t.Fatal("stderr write")
	}

	old := os.Args
	os.Args = []string{"postcss-go", "--list-plugins"}
	defer func() { os.Args = old }()
	main()
}

func TestMainReportsErrors(t *testing.T) {
	if os.Getenv("POSTCSS_GO_MAIN_HELPER") == "1" {
		os.Args = append([]string{"postcss-go"}, strings.Fields(os.Getenv("POSTCSS_GO_MAIN_ARGS"))...)
		main()
		return
	}
	flag := exec.Command(os.Args[0], "-test.run=TestMainReportsErrors")
	flag.Env = append(os.Environ(), "POSTCSS_GO_MAIN_HELPER=1", "POSTCSS_GO_MAIN_ARGS=--nope")
	if err := flag.Run(); err == nil {
		t.Fatal("main succeeded for unknown flag")
	}

	config := filepath.Join(t.TempDir(), "bad-plugin.json")
	if err := os.WriteFile(config, []byte(`{"plugins":[{"name":"missing"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	native := exec.Command(os.Args[0], "-test.run=TestMainReportsErrors")
	native.Env = append(os.Environ(), "POSTCSS_GO_MAIN_HELPER=1", "POSTCSS_GO_MAIN_ARGS=--config "+config)
	native.Stdin = strings.NewReader("a{}")
	if err := native.Run(); err == nil {
		t.Fatal("native main error")
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errString("read") }

type errWriter struct{}

func (errWriter) Write([]byte) (int, error) { return 0, errString("write") }

type errString string

func (e errString) Error() string { return string(e) }

func ioDiscard() *bytes.Buffer { return &bytes.Buffer{} }
