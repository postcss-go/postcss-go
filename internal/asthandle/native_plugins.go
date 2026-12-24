package asthandle

import (
	"encoding/json"
	"fmt"
	"github.com/postcss-go/postcss-go/internal/ast"
	"github.com/postcss-go/postcss-go/internal/execution"
	"github.com/postcss-go/postcss-go/internal/result"
	_ "github.com/postcss-go/postcss-go/pkg/plugins"
	"reflect"
	"sort"
)

type nativeRequest struct {
	Action string           `json:"action"`
	Spec   execution.Spec   `json:"spec"`
	Specs  []execution.Spec `json:"specs"`
	ID     uint32           `json:"id"`
	Event  string           `json:"event"`
}
type nativeResponse struct {
	ID       uint32           `json:"id,omitempty"`
	Events   []string         `json:"events,omitempty"`
	Changed  []Handle         `json:"changed,omitempty"`
	Messages []result.Message `json:"messages,omitempty"`
}

func (s *Session) nativePlugin(node ast.Node, raw string) (string, error) {
	var req nativeRequest
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		return "", err
	}
	response := nativeResponse{}
	switch req.Action {
	case "validate":
		if _, err := execution.Compile(execution.Builtin(), execution.ModeNative, req.Specs); err != nil {
			return "", err
		}
	case "prepare":
		root, ok := node.(*ast.Root)
		if !ok {
			return "", fmt.Errorf("native plugins require a stylesheet root")
		}
		if s.nextPlugin == ^uint32(0) {
			return "", ErrExhausted
		}
		var instance *execution.Instance
		changed, err := s.captureNative(false, func() error {
			var err error
			instance, err = execution.PrepareInstance(req.Spec, root)
			return err
		})
		if err != nil {
			return "", err
		}
		response.Changed = changed
		response.Messages = instance.Result.AllMessages()
		if s.nativePlugins == nil {
			s.nativePlugins = map[uint32]*execution.Instance{}
		}
		s.nextPlugin++
		s.nativePlugins[s.nextPlugin] = instance
		response.ID = s.nextPlugin
		response.Events = instance.Events()
	case "release":
		delete(s.nativePlugins, req.ID)
	case "invoke":
		instance := s.nativePlugins[req.ID]
		if instance == nil {
			return "", fmt.Errorf("invalid native plugin instance")
		}
		count := len(instance.Result.AllMessages())
		// Whole-tree hooks may restructure nodes the journal does not observe.
		journal := instance.Plugin.Tracked && !isWholeTreeEvent(req.Event)
		changed, err := s.captureNative(journal, func() error { return instance.Invoke(req.Event, node) })
		if err != nil {
			return "", err
		}
		response.Changed = changed
		response.Messages = instance.Result.AllMessages()[count:]
	default:
		return "", ErrInvalidArgument
	}
	encoded, err := json.Marshal(response)
	return string(encoded), err
}

func isWholeTreeEvent(event string) bool {
	switch event {
	case "Once", "OnceExit", "Root", "RootExit":
		return true
	}
	return false
}

// Legacy whole-tree hooks use one boundary snapshot comparison. Tracked hooks
// collect only changed handles and new children, without full-tree snapshots.
func (s *Session) captureNative(tracked bool, run func() error) ([]Handle, error) {
	before := map[Handle]Snapshot{}
	if !tracked {
		for id, slot := range s.slots {
			if slot.live {
				rows, err := s.ReadSnapshots([]Handle{Handle(id)})
				if err != nil {
					return nil, err
				}
				before[Handle(id)] = rows[0]
			}
		}
	}
	s.startObserving()
	s.nativeMutations = map[Handle]struct{}{}
	defer func() { s.nativeMutations = nil }()
	if err := run(); err != nil {
		return nil, err
	}
	if tracked {
		// A structural edit dirties its container. Intern only unknown child trees;
		// known subtrees already have observers, including detached retained nodes.
		ids := []Handle{}
		for id := range s.nativeMutations {
			ids = append(ids, id)
		}
		for _, id := range ids {
			slot := s.slots[uint32(id)]
			if container, ok := slot.node.(ast.Container); ok {
				for _, child := range container.Children() {
					if s.Identity(child) == 0 {
						if err := s.internTree(child); err != nil {
							return nil, err
						}
					}
				}
			}
		}
	} else {
		root, err := s.lookup(s.root)
		if err != nil {
			return nil, err
		}
		if err := s.internTree(root); err != nil {
			return nil, err
		}
		for id, slot := range s.slots {
			if !slot.live {
				continue
			}
			h := Handle(id)
			rows, err := s.ReadSnapshots([]Handle{h})
			if err != nil {
				return nil, err
			}
			old, known := before[h]
			if !known || !reflect.DeepEqual(old, rows[0]) {
				s.nativeMutations[h] = struct{}{}
			}
		}
	}
	changed := make([]Handle, 0, len(s.nativeMutations))
	for id := range s.nativeMutations {
		s.markDirty(id)
		changed = append(changed, id)
	}
	sort.Slice(changed, func(i, j int) bool { return changed[i] < changed[j] })
	return changed, nil
}
