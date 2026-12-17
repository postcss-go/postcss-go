package api_test

import (
	"context"
	"errors"
	"github.com/postcss-go/postcss-go/pkg/api"
	"strings"
	"testing"
)

func TestTrackedRevisitAndSameValue(t *testing.T) {
	visits := 0
	p := api.New(api.TrackedPlugin("tracked", func(ctx *api.PluginContext) api.TrackedVisitor {
		return api.TrackedVisitor{Declaration: func(n api.NodeView, _ *api.PluginContext) error {
			visits++
			v, _ := n.Field("value")
			if v == "red" {
				return n.Set("value", "blue")
			}
			return n.Set("value", v)
		}}
	}))
	r, err := p.Process("a{color:red}")
	if err != nil {
		t.Fatal(err)
	}
	if r.CSS != "a{color:blue}" || visits != 2 {
		t.Fatalf("%s visits %d", r.CSS, visits)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = p.ProcessContext(ctx, "a{}", api.ProcessOptions{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
}

func TestTrackedFilteredEventsAndContainerRevisit(t *testing.T) {
	trace := []string{}
	p := api.TrackedPlugin("tracked", func(ctx *api.PluginContext) api.TrackedVisitor {
		return api.TrackedVisitor{
			Rule: func(n api.NodeView, _ *api.PluginContext) error {
				selector, _ := n.Field("selector")
				trace = append(trace, selector)
				if selector == "a" {
					return n.Set("selector", "b")
				}
				return nil
			},
			Declaration:     func(n api.NodeView, _ *api.PluginContext) error { trace = append(trace, "generic"); return nil },
			DeclarationProp: map[string]api.TrackedListener{"color": func(n api.NodeView, _ *api.PluginContext) error { trace = append(trace, "filtered"); return nil }},
		}
	})
	_, err := api.New(p).Process("a{color:red}", api.ProcessOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(trace, ",") != "a,generic,filtered,b" {
		t.Fatalf("trace %v", trace)
	}
}
