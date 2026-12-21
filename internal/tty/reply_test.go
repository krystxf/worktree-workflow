package tty

import (
	"reflect"
	"testing"
	"time"
)

const (
	bgReply     = "\x1b]11;rgb:0000/0000/0000\x1b\\"
	fgReply     = "\x1b]10;rgb:ffff/ffff/ffff\x1b\\"
	cursorReply = "\x1b[12;1R"
)

func TestParseReplies(t *testing.T) {
	tests := []struct {
		name  string
		input string
		kinds []replyKind
		rest  string
	}{
		{"empty", "", nil, ""},
		{"background with ST", bgReply, []replyKind{replyBackground}, ""},
		{"foreground with BEL", "\x1b]10;rgb:ffff/ffff/ffff\a", []replyKind{replyForeground}, ""},
		{"cursor", cursorReply, []replyKind{replyCursor}, ""},
		{
			"late order",
			cursorReply + bgReply + fgReply,
			[]replyKind{replyCursor, replyBackground, replyForeground},
			"",
		},
		{"other CSI", "\x1b[?1;2c", []replyKind{replyOther}, ""},
		{"other OSC", "\x1b]4;1;rgb:0/0/0\a", []replyKind{replyOther}, ""},
		{"drops typed keys", "abc" + cursorReply + "x", []replyKind{replyCursor}, ""},
		{"drops lone ST", "\\" + fgReply, []replyKind{replyForeground}, ""},
		{"incomplete OSC", "\x1b]11;rgb:00", nil, "\x1b]11;rgb:00"},
		{"incomplete ST", "\x1b]11;rgb:0000/0000/0000\x1b", nil, "\x1b]11;rgb:0000/0000/0000\x1b"},
		{"incomplete CSI", cursorReply + "\x1b[12;", []replyKind{replyCursor}, "\x1b[12;"},
		{"lone ESC", "\x1b", nil, "\x1b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kinds, rest := parseReplies([]byte(tt.input))
			if !reflect.DeepEqual(kinds, tt.kinds) {
				t.Errorf("kinds = %v, want %v", kinds, tt.kinds)
			}
			if string(rest) != tt.rest {
				t.Errorf("rest = %q, want %q", rest, tt.rest)
			}
		})
	}
}

func TestFenceSplitReads(t *testing.T) {
	f := newFence(time.Now(), false)
	input := bgReply + cursorReply + fgReply
	for i := range len(input) {
		f.add([]byte{input[i]})
	}
	if !f.done() {
		t.Errorf("fence not done after byte-by-byte replies")
	}
	if !f.late {
		t.Errorf("late background reply did not mark the terminal as late")
	}
}

func TestFenceInOrderTerminal(t *testing.T) {
	start := time.Now()
	f := newFence(start, false)
	f.add([]byte(fgReply))
	if f.done() {
		t.Fatalf("fence done before the cursor reply")
	}
	f.add([]byte(cursorReply))
	if !f.done() {
		t.Errorf("fence not done after both replies")
	}
	if got := f.deadline(); !got.Equal(start.Add(graceTimeout)) {
		t.Errorf("deadline = %v, want grace timeout", got.Sub(start))
	}
}

func TestFenceWaitsLongerForLateTerminal(t *testing.T) {
	start := time.Now()

	// No OSC support: only the cursor reply comes, so the short timeout applies.
	f := newFence(start, false)
	f.add([]byte(cursorReply))
	if f.done() {
		t.Fatalf("fence done without the foreground reply")
	}
	if got := f.deadline(); !got.Equal(start.Add(graceTimeout)) {
		t.Errorf("deadline = %v, want grace timeout", got.Sub(start))
	}

	// A late background reply shows that the foreground reply is still coming.
	f.add([]byte(bgReply))
	if got := f.deadline(); !got.Equal(start.Add(lateTimeout)) {
		t.Errorf("deadline = %v, want late timeout", got.Sub(start))
	}

	// VS Code is known to answer late.
	if got := newFence(start, true).deadline(); !got.Equal(start.Add(lateTimeout)) {
		t.Errorf("known late terminal deadline = %v, want late timeout", got.Sub(start))
	}
}
