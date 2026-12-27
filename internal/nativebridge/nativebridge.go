// Package nativebridge owns the operations exposed through the native Node
// addon. internal/nativeaddon only adapts this API to a small C ABI.
package nativebridge

import (
	"encoding/json"
	"fmt"

	"github.com/postcss-go/postcss-go/internal/execution"
	"github.com/postcss-go/postcss-go/internal/postcss"
	"github.com/postcss-go/postcss-go/internal/result"

	_ "github.com/postcss-go/postcss-go/pkg/plugins"
)

// Operation identifies an operation on the private Go/C boundary.
type Operation uint8

const (
	Parse            Operation = 0
	Stringify        Operation = 1
	Process          Operation = 2
	NoWork           Operation = 3
	StringifyBuilder Operation = 4
)

type stringifyResult struct {
	CSS     string `json:"css"`
	Map     string `json:"map,omitempty"`
	MapFile string `json:"mapFile,omitempty"`
}

type processResult struct {
	CSS         string           `json:"css"`
	Map         string           `json:"map,omitempty"`
	MapFile     string           `json:"mapFile,omitempty"`
	Messages    []result.Message `json:"messages,omitempty"`
	Diagnostics *diagnostics     `json:"diagnostics,omitempty"`
}

type diagnostics struct {
	Mode    string   `json:"mode"`
	Plugins []string `json:"plugins"`
}

type warning struct {
	Type   string `json:"type"`
	Text   string `json:"text"`
	Plugin string `json:"plugin,omitempty"`
}

var errBinaryAST = fmt.Errorf("binary AST frames are removed; use handle sessions")

// Call executes one native operation. The two byte slices are interpreted
// according to the operation, keeping transport details out of addon.c.
func Call(operation Operation, first, second []byte) ([]byte, error) {
	switch operation {
	case Parse, Stringify, StringifyBuilder:
		return nil, errBinaryAST
	case Process:
		return process(string(first), second)
	case NoWork:
		return noWork(string(first), second)
	default:
		return nil, fmt.Errorf("unknown native operation %d", operation)
	}
}

func process(css string, optionsJSON []byte) ([]byte, error) {
	var request struct {
		postcss.ProcessOptions
		Mode    string            `json:"mode,omitempty"`
		Plugins *[]execution.Spec `json:"plugins,omitempty"`
	}
	if len(optionsJSON) > 0 {
		if err := json.Unmarshal(optionsJSON, &request); err != nil {
			return nil, err
		}
	}
	if request.Mode != "" && request.Mode != execution.ModeNative {
		return nil, &execution.Error{
			Code:    execution.CodeUnsupportedExecutionMode,
			Message: fmt.Sprintf("%s execution is not available; it is not downgraded to another mode", request.Mode),
		}
	}
	if request.Plugins != nil || request.Mode == execution.ModeNative {
		specs := []execution.Spec{}
		if request.Plugins != nil {
			specs = *request.Plugins
		}
		processed, err := execution.Process(execution.Builtin(), css, specs, request.ProcessOptions)
		if err != nil {
			return nil, err
		}
		messages := processed.Messages
		return json.Marshal(processResult{
			CSS:      processed.CSS,
			Map:      processed.Map,
			MapFile:  processed.MapFile,
			Messages: messages,
			Diagnostics: &diagnostics{
				Mode:    processed.Diagnostics.Mode,
				Plugins: processed.Diagnostics.Plugins,
			},
		})
	}
	processed, err := postcss.New().Process(css, request.ProcessOptions)
	if err != nil {
		return nil, err
	}
	return json.Marshal(processResult{
		CSS:      processed.CSS,
		Map:      processed.Map,
		MapFile:  processed.MapFile,
		Messages: processed.AllMessages(),
	})
}

func noWork(css string, optionsJSON []byte) ([]byte, error) {
	var options postcss.ProcessOptions
	if len(optionsJSON) > 0 {
		if err := json.Unmarshal(optionsJSON, &options); err != nil {
			return nil, err
		}
	}
	processed, err := postcss.NoWork(css, options)
	if err != nil {
		return nil, err
	}
	return json.Marshal(stringifyResult{
		CSS:     processed.CSS,
		Map:     processed.Map,
		MapFile: processed.MapFile,
	})
}

func warnings(messages []result.Warning) []warning {
	if len(messages) == 0 {
		return nil
	}
	output := make([]warning, 0, len(messages))
	for _, message := range messages {
		output = append(output, warning{
			Type:   message.Type,
			Text:   message.Text,
			Plugin: message.Plugin,
		})
	}
	return output
}
