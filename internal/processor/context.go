package processor

import (
	"context"
	"github.com/postcss-go/postcss-go/internal/result"
)

func (p *Processor) ProcessContext(ctx context.Context, css string, opts Options) (*result.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	opts.Context = ctx
	return p.Process(css, opts)
}
