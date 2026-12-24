package result

import "testing"

func TestWarnAfterMessagesAreReplaced(t *testing.T) {
	r := &Result{}
	r.Warn("first")
	r.Messages = nil
	r.Warn("second")
	all := r.AllMessages()
	if len(all) != 2 || all[1].Text != "second" {
		t.Fatalf("%#v", all)
	}
}
