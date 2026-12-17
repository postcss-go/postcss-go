package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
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
