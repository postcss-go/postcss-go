package processor

import (
	"github.com/postcss-go/postcss-go/internal/ast"
	"github.com/postcss-go/postcss-go/internal/parser"
	"github.com/postcss-go/postcss-go/internal/sourcemap"
)

// ParseInput retains the input's original map, including confined external maps.
// Import uses this without running a second transformation or stringification.
func ParseInput(css string, opts Options) (*ast.Root, error) {
	previous, url, err := previousSourceMap(css, opts)
	if err != nil {
		return nil, err
	}
	return parser.Parse(css, sourcemap.Options{From: opts.From, SourceMap: []byte(previous), SourceMapURL: url, TrackSource: true})
}
