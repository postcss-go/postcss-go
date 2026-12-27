package result

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMessagesPreserveWarningOrder(t *testing.T) {
	r := &Result{LastPlugin: "test"}
	r.Messages = append(r.Messages, Warning{Type: "warning", Text: "legacy"})
	r.Emit(Message{Type: "dependency", File: "a.css"})
	r.Warn("new")
	m := r.AllMessages()
	if len(m) != 3 || m[0].Text != "legacy" || m[1].File != "a.css" || m[2].Text != "new" {
		t.Fatalf("%#v", m)
	}
	if len(r.AllMessages()) != 3 || len(r.Warnings()) != 2 {
		t.Fatal("duplicate messages")
	}
}

func TestPortableWarningAndEmptyAsset(t *testing.T) {
	r := &Result{LastPlugin: "native"}
	r.Emit(Message{Type: "warning", Text: "one"})
	r.Warn("two")
	if len(r.Warnings()) != 2 || len(r.AllMessages()) != 2 {
		t.Fatal("warning compatibility")
	}
	r.Emit(Message{Type: "asset", File: "empty.txt"})
	encoded, err := json.Marshal(r.AllMessages()[2])
	if err != nil || !strings.Contains(string(encoded), `"content":""`) || !strings.Contains(string(encoded), `"encoding":"base64"`) {
		t.Fatalf("%s %v", encoded, err)
	}
	plain, err := json.Marshal(Message{Type: "dependency", File: "a.css"})
	if err != nil || !strings.Contains(string(plain), `"file":"a.css"`) {
		t.Fatalf("%s %v", plain, err)
	}
}
