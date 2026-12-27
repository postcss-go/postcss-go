package api

import (
	"strings"
	"testing"
)

func TestTrackedMoveRevisitsOldParentAndMovedSubtree(t *testing.T) {
	var trace []string
	plugin := TrackedPlugin("move", func(*PluginContext) TrackedVisitor {
		var source NodeView
		moved := false
		return TrackedVisitor{
			Rule: func(n NodeView, _ *PluginContext) error {
				selector, _ := n.Field("selector")
				trace = append(trace, "rule "+selector)
				if selector == "a" {
					source = n
				} else if !moved {
					moved = true
					return n.Append(source.Children()[0])
				}
				return nil
			},
			Declaration: func(n NodeView, _ *PluginContext) error {
				parent, _ := n.Parent()
				selector, _ := parent.Field("selector")
				prop, _ := n.Field("prop")
				trace = append(trace, prop+" in "+selector)
				return nil
			},
		}
	})
	if _, err := New(plugin).Process("a{x:1} b{y:2}"); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(trace, ";")
	if !strings.Contains(got, "x in b") || strings.Count(got, "rule a") != 2 {
		t.Fatal(got)
	}
}
