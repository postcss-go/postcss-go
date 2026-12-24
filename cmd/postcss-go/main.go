// postcss-go is the standalone Go-native CSS runner. It never evaluates JS.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/postcss-go/postcss-go/pkg/api"
)

type config struct {
	Plugins []api.NativePluginSpec `json:"plugins"`
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("postcss-go", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "JSON native-plugin configuration")
	output := flags.String("output", "", "output CSS path (default stdout)")
	from := flags.String("from", "", "source name for stdin")
	maps := flags.Bool("map", false, "generate source map (external with --output, inline with stdout)")
	assets := flags.String("assets-dir", "", "directory for emitted plugin assets")
	manifest := flags.Bool("list-plugins", false, "print compiled registry manifest as JSON")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *manifest {
		return json.NewEncoder(stdout).Encode(api.NativeManifest())
	}
	if flags.NArg() > 1 {
		return fmt.Errorf("expected at most one input file")
	}
	var conf config
	if *configPath != "" {
		file, err := os.Open(*configPath)
		if err != nil {
			return err
		}
		defer file.Close()
		decoder := json.NewDecoder(file)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&conf); err != nil {
			return fmt.Errorf("config: %w", err)
		}
		var extra any
		if err := decoder.Decode(&extra); err != io.EOF {
			return fmt.Errorf("config must contain exactly one JSON object")
		}
	}
	input := stdin
	if flags.NArg() == 1 && flags.Arg(0) != "-" {
		file, err := os.Open(flags.Arg(0))
		if err != nil {
			return err
		}
		defer file.Close()
		input = file
		*from = flags.Arg(0)
	}
	// Validate plugins before reading input (stdin might be a stream).
	if err := api.ValidateNative(conf.Plugins); err != nil {
		return err
	}
	css, err := readAll(ctx, input)
	if err != nil {
		return err
	}
	opts := api.ProcessOptions{From: *from, To: *output, Map: *maps, Context: ctx}
	if *maps && *output != "" {
		inline := false
		opts.MapInline = &inline
		opts.MapAnnotationDefault = true
	}
	result, err := api.ProcessNative(string(css), conf.Plugins, opts)
	if err != nil {
		return err
	}
	for _, message := range result.Messages {
		if message.Type == "asset" {
			if *assets == "" {
				return fmt.Errorf("asset %q requires --assets-dir", message.File)
			}
			if err := writeAsset(*assets, message.File, message.Content); err != nil {
				return err
			}
		}
		if err := json.NewEncoder(stderr).Encode(message); err != nil {
			return err
		}
	}
	if *output == "" {
		_, err = io.WriteString(stdout, result.CSS)
		return err
	}
	if result.Map != "" {
		if err := writeFile(result.MapFile, []byte(result.Map)); err != nil {
			return err
		}
	}
	return writeFile(*output, []byte(result.CSS))
}

// readAll returns as soon as ctx is cancelled, even if the reader is blocked.
func readAll(ctx context.Context, r io.Reader) ([]byte, error) {
	type read struct {
		data []byte
		err  error
	}
	done := make(chan read, 1)
	go func() {
		data, err := io.ReadAll(r)
		done <- read{data, err}
	}()
	select {
	case <-ctx.Done():
		return nil, &api.NativeExecutionError{Code: "PROCESS_CANCELLED", Message: ctx.Err().Error()}
	case result := <-done:
		return result.data, result.err
	}
}

// writeFile replaces name atomically, so a failed or interrupted write cannot
// truncate it. Symlinks are followed and existing permissions are kept.
func writeFile(name string, data []byte) (err error) {
	if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(name); err == nil {
		name = resolved
	}
	existing, statErr := os.Lstat(name)
	// Devices, pipes and dangling symlinks cannot be replaced by renaming.
	if statErr == nil && !existing.Mode().IsRegular() {
		return os.WriteFile(name, data, 0644)
	}
	temp := fmt.Sprintf("%s.%d.tmp", name, rand.Uint64())
	file, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(temp)
		}
	}()
	_, err = file.Write(data)
	if err == nil && statErr == nil {
		err = file.Chmod(existing.Mode().Perm())
	}
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(temp, name)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	// Restore default handling so a second interrupt always terminates.
	context.AfterFunc(ctx, stop)
	if err := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		var native *api.NativeExecutionError
		if errors.As(err, &native) {
			_ = json.NewEncoder(os.Stderr).Encode(native)
		} else {
			_ = json.NewEncoder(os.Stderr).Encode(map[string]string{"error": err.Error()})
		}
		os.Exit(1)
	}
}

func writeAsset(dir, name string, content []byte) error {
	if !filepath.IsLocal(name) {
		return fmt.Errorf("asset name must be a relative path: %q", name)
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.MkdirAll(filepath.Dir(name), 0755); err != nil {
		return err
	}
	return root.WriteFile(name, content, 0644)
}
