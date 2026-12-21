package ui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/krystof/worktree-workflow/internal/config"
	gitpkg "github.com/krystof/worktree-workflow/internal/git"
)

var (
	keySpace = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	keyEnter = tea.KeyMsg{Type: tea.KeyEnter}
	keyDown  = tea.KeyMsg{Type: tea.KeyDown}
	keyEsc   = tea.KeyMsg{Type: tea.KeyEsc}
	keyN     = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}}
)

// newTestPicker returns a multi-select picker over main, a, b, c.
// The action records each branch it runs on.
func newTestPicker(t *testing.T, calls *[]string) PickerModel {
	t.Helper()
	worktrees := []gitpkg.Worktree{
		{Path: "/repo", Branch: "main"},
		{Path: "/wt/a", Branch: "a"},
		{Path: "/wt/b", Branch: "b"},
		{Path: "/wt/c", Branch: "c"},
	}
	action := func(item worktreeItem) tea.Cmd {
		*calls = append(*calls, item.branch)
		return nil
	}
	m := NewPickerModel("Remove worktree", worktrees, action, "/repo", "/repo", "Removing").WithMultiSelect()
	return update(t, m, tea.WindowSizeMsg{Width: 80, Height: 40})
}

func update(t *testing.T, m PickerModel, msgs ...tea.Msg) PickerModel {
	t.Helper()
	for _, msg := range msgs {
		next, _ := m.Update(msg)
		var ok bool
		if m, ok = next.(PickerModel); !ok {
			t.Fatalf("Update returned %T, want PickerModel", next)
		}
	}
	return m
}

func done(branch string) actionDoneMsg {
	return actionDoneMsg{result: "Removed worktree '" + branch + "'"}
}

func TestPickerSpaceMarksItems(t *testing.T) {
	var calls []string
	m := newTestPicker(t, &calls)

	// main is disabled and cannot be marked.
	m = update(t, m, keySpace)
	if len(m.marked) != 0 {
		t.Fatalf("marked the disabled main worktree: %v", m.marked)
	}

	m = update(t, m, keyDown, keySpace, keyDown, keyDown, keySpace)
	if !m.marked["/wt/a"] || !m.marked["/wt/c"] || m.marked["/wt/b"] {
		t.Fatalf("marked = %v, want a and c", m.marked)
	}
	if m.list.Title != "Remove worktree (2 selected)" {
		t.Errorf("title = %q", m.list.Title)
	}

	// Space again unmarks.
	m = update(t, m, keySpace)
	if m.marked["/wt/c"] {
		t.Errorf("space did not unmark c")
	}
	if m.list.Title != "Remove worktree (1 selected)" {
		t.Errorf("title = %q", m.list.Title)
	}
	if len(calls) != 0 {
		t.Errorf("space ran the action: %v", calls)
	}

	view := ansi.Strip(m.View())
	if !strings.Contains(view, "● a") || !strings.Contains(view, "○ b") {
		t.Errorf("view does not show marks:\n%s", view)
	}
}

func TestPickerEnterWithoutMarksRemovesHighlighted(t *testing.T) {
	var calls []string
	m := newTestPicker(t, &calls)

	m = update(t, m, keyDown, keyDown, keyEnter)
	if strings.Join(calls, ",") != "b" {
		t.Fatalf("calls = %v, want [b]", calls)
	}
	if m.batch {
		t.Errorf("single removal ran as a batch")
	}

	m = update(t, m, done("b"))
	if got := ansi.Strip(m.ResultMessage()); got != "\n  ✓ Removed worktree 'b'\n" {
		t.Errorf("ResultMessage = %q", got)
	}
}

func TestPickerEnterWithMarksRemovesAllMarked(t *testing.T) {
	var calls []string
	m := newTestPicker(t, &calls)

	// Mark c, then a; enter on b (unmarked) still removes only the marked items, in list order.
	keyUp := tea.KeyMsg{Type: tea.KeyUp}
	m = update(t, m, keyDown, keyDown, keyDown, keySpace, keyUp, keyUp, keySpace)
	m = update(t, m, keyDown, keyEnter)
	if strings.Join(calls, ",") != "a" {
		t.Fatalf("calls = %v, want [a]", calls)
	}
	if view := ansi.Strip(m.View()); !strings.Contains(view, "Removing 'a' (1/2)...") {
		t.Errorf("loading view does not show progress:\n%s", view)
	}

	m = update(t, m, done("a"))
	if view := ansi.Strip(m.View()); !strings.Contains(view, "✓ Removed worktree 'a'") || !strings.Contains(view, "Removing 'c' (2/2)...") {
		t.Errorf("loading view does not show earlier results:\n%s", view)
	}
	m = update(t, m, done("c"))
	if strings.Join(calls, ",") != "a,c" {
		t.Fatalf("calls = %v, want [a c]", calls)
	}

	got := ansi.Strip(m.ResultMessage())
	want := "\n  ✓ Removed worktree 'a'\n  ✓ Removed worktree 'c'\n"
	if got != want {
		t.Errorf("ResultMessage = %q, want %q", got, want)
	}
}

func TestPickerBatchForcePrompt(t *testing.T) {
	var calls []string
	m := newTestPicker(t, &calls)
	m = update(t, m, keyDown, keySpace, keyDown, keySpace, keyDown, keySpace, keyEnter)

	// a is dirty: n skips it and the batch goes on with b.
	m = update(t, m, needsForceMsg{item: worktreeItem{branch: "a", path: "/wt/a"}})
	if m.state != stateConfirmForce {
		t.Fatalf("state = %v, want confirm", m.state)
	}
	if view := ansi.Strip(m.View()); !strings.Contains(view, "Worktree 'a' (1/3)") {
		t.Errorf("prompt does not show progress:\n%s", view)
	}
	m = update(t, m, keyN)
	if strings.Join(calls, ",") != "a,b" {
		t.Fatalf("calls = %v, want [a b]", calls)
	}

	// b fails, c is dirty: esc stops and skips c.
	m = update(t, m, actionDoneMsg{err: errors.New("boom")})
	m = update(t, m, needsForceMsg{item: worktreeItem{branch: "c", path: "/wt/c"}}, keyEsc)

	got := ansi.Strip(m.ResultMessage())
	want := "\n  - Skipped worktree 'a'\n  ✗ boom\n  - Skipped worktree 'c'\n"
	if got != want {
		t.Errorf("ResultMessage = %q, want %q", got, want)
	}
}

func TestPickerSingleForcePromptNoReturnsToList(t *testing.T) {
	var calls []string
	m := newTestPicker(t, &calls)
	m = update(t, m, keyDown, keyEnter)
	m = update(t, m, needsForceMsg{item: worktreeItem{branch: "a", path: "/wt/a"}}, keyN)

	if m.state != stateBrowsing {
		t.Errorf("state = %v, want browsing", m.state)
	}
	if m.ResultMessage() != "" {
		t.Errorf("ResultMessage = %q, want empty", m.ResultMessage())
	}
}

func TestPickerSpaceIgnoredWithoutMultiSelect(t *testing.T) {
	worktrees := []gitpkg.Worktree{{Path: "/repo", Branch: "main"}, {Path: "/wt/a", Branch: "a"}}
	m := NewPickerModel("Worktrees", worktrees, OpenEditorAction(config.DefaultGlobal()), "/repo", "", "Opening")
	m = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 40}, keyDown, keySpace)
	if len(m.marked) != 0 {
		t.Errorf("space marked items in single-select picker: %v", m.marked)
	}
}

func TestPickerConfirmsWhenFilterHidesMarks(t *testing.T) {
	var calls []string
	m := newTestPicker(t, &calls)

	// Mark a, then filter to "c": a is marked but not on screen.
	m = update(t, m, keyDown, keySpace)
	m.list.SetFilterText("c")
	m = update(t, m, keyEnter)
	if m.state != stateConfirmBatch {
		t.Fatalf("state = %v, want batch confirm", m.state)
	}
	if len(calls) != 0 {
		t.Fatalf("enter ran the action before the confirm: %v", calls)
	}
	if view := ansi.Strip(m.View()); !strings.Contains(view, "● a") || !strings.Contains(view, "Remove this worktree?") {
		t.Errorf("confirm does not list the marked worktrees:\n%s", view)
	}

	// n goes back to the list and keeps the marks.
	m = update(t, m, keyN)
	if m.state != stateBrowsing || m.batch || !m.marked["/wt/a"] || len(calls) != 0 {
		t.Fatalf("n did not return to the list: state=%v batch=%v marked=%v calls=%v", m.state, m.batch, m.marked, calls)
	}

	// y runs the batch.
	m = update(t, m, keyEnter, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	if strings.Join(calls, ",") != "a" {
		t.Fatalf("calls = %v, want [a]", calls)
	}
	_ = m
}

func TestPickerNoConfirmWhenMarksAreVisible(t *testing.T) {
	var calls []string
	m := newTestPicker(t, &calls)
	m = update(t, m, keyDown, keySpace)
	m.list.SetFilterText("a")
	m = update(t, m, keyEnter)
	if m.state != stateLoading || strings.Join(calls, ",") != "a" {
		t.Fatalf("state = %v, calls = %v; want loading, [a]", m.state, calls)
	}
}

func TestPickerCtrlCStopsBatch(t *testing.T) {
	var calls []string
	m := newTestPicker(t, &calls)
	m = update(t, m, keyDown, keySpace, keyDown, keySpace, keyEnter)

	// ctrl+c while a is in flight: a finishes, b must not start.
	m = update(t, m, tea.KeyMsg{Type: tea.KeyCtrlC}, done("a"))
	if strings.Join(calls, ",") != "a" {
		t.Fatalf("calls = %v, want [a]", calls)
	}
	if got := ansi.Strip(m.ResultMessage()); got != "\n  ✓ Removed worktree 'a'\n" {
		t.Errorf("ResultMessage = %q", got)
	}
}
