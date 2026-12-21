// Package tty works around terminals that answer color queries late.
//
// Bubble Tea v1 asks the terminal for its background color when the program
// starts (see bubbletea's tea_init.go). termenv sends two queries in a row:
// the background color (OSC 11) and the cursor position (CSI 6n). It expects
// the color reply first. Some terminals, such as the VS Code terminal, send the
// cursor reply first. termenv then gives up and turns echo back on, and the
// late color reply is echoed into the terminal as "^[]11;rgb:0000/0000/0000^[\".
//
// DiscardLateColorReply reads and drops that late reply before it is echoed.
package tty

import (
	"bytes"
	"time"
)

const (
	esc = 0x1b
	bel = 0x07

	// fenceQuery asks for the foreground color (OSC 10) and the cursor position.
	// A terminal answers its OSC queries in order, so the reply to OSC 10 comes
	// after any late OSC 11 reply.
	fenceQuery = "\x1b]10;?\x1b\\" + "\x1b[6n"

	// graceTimeout is how long to wait for the OSC 10 reply after the cursor
	// reply came without it. Terminals without OSC support never send it,
	// so this keeps their start-up delay short.
	graceTimeout = 100 * time.Millisecond

	// lateTimeout is how long to wait for the replies in total. It applies
	// until the cursor reply arrives, so that a slow connection does not
	// deliver the replies after the wait ended, and after that when the
	// terminal is known to answer late.
	lateTimeout = time.Second
)

type replyKind int

const (
	replyOther replyKind = iota
	replyForeground
	replyBackground
	replyCursor
)

// parseReplies returns the kinds of the complete escape sequences in buf and
// the bytes of an incomplete sequence at its end. It drops bytes that are not
// part of an escape sequence.
func parseReplies(buf []byte) (kinds []replyKind, rest []byte) {
	for {
		i := bytes.IndexByte(buf, esc)
		if i < 0 {
			return kinds, nil
		}
		buf = buf[i:]
		if len(buf) < 2 {
			return kinds, buf
		}

		switch buf[1] {
		case ']':
			end := oscEnd(buf)
			if end < 0 {
				return kinds, buf
			}
			kinds = append(kinds, oscKind(buf[:end]))
			buf = buf[end:]
		case '[':
			end := csiEnd(buf)
			if end < 0 {
				return kinds, buf
			}
			kind := replyOther
			if buf[end-1] == 'R' {
				kind = replyCursor
			}
			kinds = append(kinds, kind)
			buf = buf[end:]
		default:
			buf = buf[1:]
		}
	}
}

// oscEnd returns the length of the OSC sequence at the start of buf,
// or -1 if the sequence is not complete. OSC ends with BEL or ESC \.
func oscEnd(buf []byte) int {
	for i := 2; i < len(buf); i++ {
		switch buf[i] {
		case bel:
			return i + 1
		case esc:
			if i+1 >= len(buf) {
				return -1
			}
			if buf[i+1] == '\\' {
				return i + 2
			}
			// A new sequence starts here, so the OSC sequence ends without ST.
			return i
		}
	}
	return -1
}

// csiEnd returns the length of the CSI sequence at the start of buf,
// or -1 if the sequence is not complete. CSI ends with a byte in 0x40–0x7E.
func csiEnd(buf []byte) int {
	for i := 2; i < len(buf); i++ {
		if buf[i] >= 0x40 && buf[i] <= 0x7e {
			return i + 1
		}
	}
	return -1
}

func oscKind(seq []byte) replyKind {
	switch {
	case bytes.HasPrefix(seq, []byte("\x1b]10;")):
		return replyForeground
	case bytes.HasPrefix(seq, []byte("\x1b]11;")):
		return replyBackground
	default:
		return replyOther
	}
}

// fence tracks the replies to fenceQuery.
type fence struct {
	start      time.Time
	late       bool // the terminal answers OSC queries late
	foreground bool
	cursor     bool
	cursorAt   time.Time // when the cursor reply arrived
	buf        []byte
}

func newFence(start time.Time, knownLate bool) *fence {
	return &fence{start: start, late: knownLate}
}

// add parses data that the terminal sent at the time now.
func (f *fence) add(now time.Time, data []byte) {
	var kinds []replyKind
	kinds, f.buf = parseReplies(append(f.buf, data...))
	for _, kind := range kinds {
		switch kind {
		case replyForeground:
			f.foreground = true
		case replyBackground:
			// Only a late reply to termenv's query gets here.
			f.late = true
		case replyCursor:
			if !f.cursor {
				f.cursorAt = now
			}
			f.cursor = true
		}
	}
}

// done reports if both replies to fenceQuery arrived.
func (f *fence) done() bool {
	return f.foreground && f.cursor
}

// deadline is when to stop waiting for the fence replies.
func (f *fence) deadline() time.Time {
	limit := f.start.Add(lateTimeout)
	if f.late || !f.cursor {
		return limit
	}
	// The cursor reply came without the foreground reply: the terminal
	// probably has no OSC support.
	if grace := f.cursorAt.Add(graceTimeout); grace.Before(limit) {
		return grace
	}
	return limit
}
