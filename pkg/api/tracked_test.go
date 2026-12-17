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

func TestTrackedMutationDifferentialCorpus(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		expected string
		plugin   func(*api.PluginContext) api.TrackedVisitor
	}{
		{
			name:     "insert declaration",
			input:    "a{color:red}",
			expected: "a{color:red;width:1px}",
			plugin: func(*api.PluginContext) api.TrackedVisitor {
				seen := false
				return api.TrackedVisitor{Rule: func(n api.NodeView, _ *api.PluginContext) error {
					if seen {
						return nil
					}
					seen = true
					return n.Append(api.View(api.NewDeclaration("width", "1px")))
				}}
			},
		},
		{
			name:     "delete empty rule after removing decl",
			input:    "a{color:red}b{color:blue}",
			expected: "b{color:blue}",
			plugin: func(*api.PluginContext) api.TrackedVisitor {
				return api.TrackedVisitor{Declaration: func(n api.NodeView, _ *api.PluginContext) error {
					prop, _ := n.Field("prop")
					if prop == "color" {
						value, _ := n.Field("value")
						if value == "red" {
							n.Remove()
						}
					}
					return nil
				}, Rule: func(n api.NodeView, _ *api.PluginContext) error {
					if len(n.Children()) == 0 {
						n.Remove()
					}
					return nil
				}}
			},
		},
		{
			name:     "replace via clone and remove",
			input:    "a{color:red}",
			expected: "a{color:green}",
			plugin: func(*api.PluginContext) api.TrackedVisitor {
				return api.TrackedVisitor{Declaration: func(n api.NodeView, _ *api.PluginContext) error {
					value, _ := n.Field("value")
					if value != "red" {
						return nil
					}
					clone := n.Clone()
					if err := clone.Set("value", "green"); err != nil {
						return err
					}
					parent, ok := n.Parent()
					if !ok {
						return errors.New("missing parent")
					}
					n.Remove()
					return parent.Append(clone)
				}}
			},
		},
		{
			name:     "same-value write does not loop",
			input:    "a{color:red}",
			expected: "a{color:red}",
			plugin: func(*api.PluginContext) api.TrackedVisitor {
				return api.TrackedVisitor{Declaration: func(n api.NodeView, _ *api.PluginContext) error {
					value, _ := n.Field("value")
					return n.Set("value", value)
				}}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := api.New(api.TrackedPlugin("corpus", tc.plugin)).Process(tc.input)
			if err != nil {
				t.Fatal(err)
			}
			if result.CSS != tc.expected {
				t.Fatalf("got %q want %q", result.CSS, tc.expected)
			}
		})
	}
}
