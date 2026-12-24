package result

import "encoding/json"

// Message is a portable plugin message. Asset content is bytes (base64 in JSON).
// Data carries plugin-specific serializable fields without losing their order.
type Message struct {
	Encoding  string         `json:"encoding,omitempty"`
	Type      string         `json:"type"`
	Plugin    string         `json:"plugin,omitempty"`
	Text      string         `json:"text,omitempty"`
	File      string         `json:"file,omitempty"`
	Parent    string         `json:"parent,omitempty"`
	Dir       string         `json:"dir,omitempty"`
	Glob      string         `json:"glob,omitempty"`
	Content   []byte         `json:"content,omitempty"`
	Data      map[string]any `json:"data,omitempty"`
	Line      int            `json:"line,omitempty"`
	Column    int            `json:"column,omitempty"`
	EndLine   int            `json:"endLine,omitempty"`
	EndColumn int            `json:"endColumn,omitempty"`
}

// Emit appends a portable message after reconciling legacy warning appends.
func (r *Result) Emit(message Message) {
	r.syncWarnings()
	if message.Type == "asset" {
		message.Encoding = "base64"
	}
	if message.Plugin == "" {
		message.Plugin = r.LastPlugin
	}
	if message.Type == "warning" {
		r.Messages = append(r.Messages, Warning{Type: "warning", Plugin: message.Plugin, Text: message.Text, Line: message.Line, Column: message.Column, EndLine: message.EndLine, EndColumn: message.EndColumn})
		r.warningCursor++
	}
	r.events = append(r.events, message)
}

func (r *Result) syncWarnings() {
	// A plugin may replace or filter Messages; already emitted events remain.
	r.warningCursor = min(r.warningCursor, len(r.Messages))
	for r.warningCursor < len(r.Messages) {
		w := r.Messages[r.warningCursor]
		r.warningCursor++
		m := Message{Type: w.Type, Plugin: w.Plugin, Text: w.Text, Line: w.Line, Column: w.Column, EndLine: w.EndLine, EndColumn: w.EndColumn}
		if w.Node != nil && w.Node.Source() != nil && w.Node.Source().Input != nil {
			m.File = w.Node.Source().Input.From()
		}
		r.events = append(r.events, m)
	}
}

// AllMessages returns the ordered message stream, including legacy warnings.
func (r *Result) AllMessages() []Message {
	r.syncWarnings()
	return append([]Message(nil), r.events...)
}

// MarshalJSON includes empty asset content while keeping non-asset records small.
func (m Message) MarshalJSON() ([]byte, error) {
	type plain Message
	if m.Type == "asset" {
		content := m.Content
		if content == nil {
			content = []byte{}
		}
		return json.Marshal(struct {
			plain
			Content []byte `json:"content"`
		}{plain(m), content})
	}
	return json.Marshal(plain(m))
}
