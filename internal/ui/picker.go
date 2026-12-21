package ui

import (
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	gitpkg "github.com/krystof/worktree-workflow/internal/git"
)

const mainWorktreeLabel = " (main)"

type worktreeItem struct {
	branch   string
	path     string
	disabled bool
	isMain   bool
}

func (i worktreeItem) Title() string {
	if i.disabled {
		return dimStyle.Render(i.branch) + dimStyle.Render(mainWorktreeLabel)
	}
	if i.isMain {
		return i.branch + dimStyle.Render(mainWorktreeLabel)
	}
	return i.branch
}

func (i worktreeItem) Description() string {
	if i.disabled {
		return dimStyle.Render("main worktree — not removable")
	}
	return i.path
}

func (i worktreeItem) FilterValue() string { return i.branch }

// worktreeDelegate renders list items. "(main)" is always dim (no hover color).
// In multi-select mode, each item gets a mark that shows if it is selected.
type worktreeDelegate struct {
	list.DefaultDelegate
	multiSelect bool
	marked      map[string]bool // shared with PickerModel, keyed by worktree path
}

func (d worktreeDelegate) Render(w io.Writer, m list.Model, index int, item list.Item) {
	wi, ok := item.(worktreeItem)
	if !ok || (!wi.isMain && !d.multiSelect) {
		d.DefaultDelegate.Render(w, m, index, item)
		return
	}
	s := &d.Styles
	width := m.Width()
	if width <= 0 {
		return
	}

	mark := ""
	if d.multiSelect {
		switch {
		case wi.disabled:
			mark = "  "
		case d.marked[wi.path]:
			mark = markedStyle.Render("●") + " "
		default:
			mark = dimStyle.Render("○") + " "
		}
	}
	indent := strings.Repeat(" ", lipgloss.Width(mark))

	textwidth := width - s.NormalTitle.GetPaddingLeft() - s.NormalTitle.GetPaddingRight() - lipgloss.Width(mark)
	label := ""
	if wi.isMain {
		label = mainWorktreeLabel
	}
	fullTitle := ansi.Truncate(wi.branch+label, textwidth, "...")
	branchPart, mainSuffix := fullTitle, ""
	if label != "" && strings.HasSuffix(fullTitle, label) {
		branchPart = strings.TrimSuffix(fullTitle, label)
		mainSuffix = label
	}
	desc := wi.Description()
	if d.ShowDescription {
		desc = ansi.Truncate(desc, textwidth, "...")
	}

	isCursor := index == m.Index()
	emptyFilter := m.FilterState() == list.Filtering && m.FilterValue() == ""
	isFiltered := m.FilterState() == list.Filtering || m.FilterState() == list.FilterApplied

	titleStyle, descStyle := s.NormalTitle, s.NormalDesc
	if emptyFilter {
		titleStyle, descStyle = s.DimmedTitle, s.DimmedDesc
	} else if isCursor && m.FilterState() != list.Filtering {
		titleStyle, descStyle = s.SelectedTitle, s.SelectedDesc
	}

	// Style the branch inline: the mark before it ends with a reset code,
	// so the outer title style alone would not color the branch.
	unmatched := titleStyle.Inline(true)
	if isFiltered && !emptyFilter {
		matched := unmatched.Inherit(s.FilterMatch)
		branchPart = lipgloss.StyleRunes(branchPart, m.MatchesForItem(index), matched, unmatched)
	} else {
		branchPart = unmatched.Render(branchPart)
	}

	title := titleStyle.Render(mark+branchPart) + dimStyle.Render(mainSuffix)
	if d.ShowDescription {
		_, _ = fmt.Fprintf(w, "%s\n%s", title, descStyle.Render(indent+desc))
		return
	}
	_, _ = fmt.Fprint(w, title)
}

// actionDoneMsg is sent when the post-selection action completes.
type actionDoneMsg struct {
	result string
	err    error
}

// needsForceMsg is sent when remove fails due to modified/untracked files.
type needsForceMsg struct {
	item worktreeItem
}

// PickerAction defines what happens when a worktree is selected.
type PickerAction func(item worktreeItem) tea.Cmd

type pickerState int

const (
	stateBrowsing pickerState = iota
	stateConfirmForce
	stateConfirmBatch
	stateLoading
)

// pickerResult is the outcome of the action on one worktree.
type pickerResult struct {
	text    string
	err     error
	skipped bool
}

type PickerModel struct {
	list          list.Model
	title         string
	action        PickerAction
	quitting      bool
	selected      *worktreeItem // item that the action runs on now
	results       []pickerResult
	state         pickerState
	forceItem     *worktreeItem
	forcePromptFn func(item worktreeItem) tea.Cmd // action to run on force confirm
	spinner       spinner.Model
	loadingLabel  string

	multiSelect bool
	marked      map[string]bool // marked worktree paths, shared with the delegate
	queue       []worktreeItem  // items left to process; queue[0] is the current item
	batch       bool            // true when enter runs the action on marked items
	batchSize   int
}

var toggleKey = key.NewBinding(key.WithKeys(" "), key.WithHelp("space", "select"))

var (
	docStyle    = lipgloss.NewStyle().Margin(1, 2)
	warnStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	promptStyle = lipgloss.NewStyle().Bold(true)
	markedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("205"))
)

func NewPickerModel(title string, worktrees []gitpkg.Worktree, action PickerAction, mainPath, disabledPath, loadingLabel string) PickerModel {
	items := make([]list.Item, len(worktrees))
	for i, wt := range worktrees {
		items[i] = worktreeItem{
			branch:   wt.Branch,
			path:     wt.Path,
			disabled: wt.Path == disabledPath,
			isMain:   mainPath != "" && wt.Path == mainPath,
		}
	}

	marked := make(map[string]bool)
	delegate := worktreeDelegate{DefaultDelegate: list.NewDefaultDelegate(), marked: marked}
	l := list.New(items, delegate, 0, 0)
	l.Title = title
	l.Filter = normalizedSubstringFilter
	l.SetShowStatusBar(true)
	l.SetFilteringEnabled(true)

	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = spinnerStyle

	return PickerModel{
		list:          l,
		title:         title,
		action:        action,
		state:         stateBrowsing,
		forcePromptFn: forceRemoveAction,
		spinner:       s,
		loadingLabel:  loadingLabel,
		marked:        marked,
	}
}

// WithMultiSelect lets the user mark several worktrees with space.
// Enter then runs the action on each marked worktree.
// If no worktree is marked, enter runs the action on the highlighted worktree.
func (m PickerModel) WithMultiSelect() PickerModel {
	m.multiSelect = true
	m.list.SetDelegate(worktreeDelegate{DefaultDelegate: list.NewDefaultDelegate(), multiSelect: true, marked: m.marked})
	helpKeys := func() []key.Binding { return []key.Binding{toggleKey} }
	m.list.AdditionalShortHelpKeys = helpKeys
	m.list.AdditionalFullHelpKeys = helpKeys
	return m
}

func (m PickerModel) Init() tea.Cmd {
	return nil
}

func (m PickerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		h, v := docStyle.GetFrameSize()
		m.list.SetSize(msg.Width-h, msg.Height-v)
		return m, nil

	case spinner.TickMsg:
		if m.state == stateLoading {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		}

	case tea.KeyMsg:
		// Loading — only allow ctrl+c
		if m.state == stateLoading {
			if msg.String() == "ctrl+c" {
				m.quitting = true
				return m, tea.Quit
			}
			return m, nil
		}

		// Force confirm prompt
		if m.state == stateConfirmForce {
			switch msg.String() {
			case "y", "Y":
				if m.forceItem != nil && m.forcePromptFn != nil {
					m.selected = m.forceItem
					m.state = stateLoading
					return m, tea.Batch(m.spinner.Tick, m.forcePromptFn(*m.forceItem))
				}
			case "n", "N":
				if m.batch {
					return m.skip(1)
				}
				return m.cancelForce()
			case "esc", "q":
				if m.batch {
					return m.skip(len(m.queue))
				}
				return m.cancelForce()
			case "ctrl+c":
				m.quitting = true
				return m, tea.Quit
			}
			return m, nil
		}

		// Batch confirm prompt
		if m.state == stateConfirmBatch {
			switch msg.String() {
			case "y", "Y":
				return m.runNext()
			case "n", "N", "esc", "q":
				m.state = stateBrowsing
				m.queue = nil
				m.batch = false
				return m, nil
			case "ctrl+c":
				m.quitting = true
				return m, tea.Quit
			}
			return m, nil
		}

		if m.list.FilterState() == list.Filtering {
			break
		}

		switch msg.String() {
		case "q", "esc":
			m.quitting = true
			return m, tea.Quit
		case "enter":
			if items := m.markedItems(); len(items) > 0 {
				m.queue = items
				m.batch = true
				m.batchSize = len(items)
				// The filter hides some marked worktrees: show the full
				// list and ask first, so that enter never removes a
				// worktree that is not on screen.
				if m.hasHiddenMarks() {
					m.state = stateConfirmBatch
					return m, nil
				}
				return m.runNext()
			}
			if item, ok := m.list.SelectedItem().(worktreeItem); ok && !item.disabled {
				m.queue = []worktreeItem{item}
				return m.runNext()
			}
		}

		if m.multiSelect && key.Matches(msg, toggleKey) {
			m.toggleMark()
			return m, nil
		}

	case needsForceMsg:
		if m.quitting {
			return m, tea.Quit
		}
		m.state = stateConfirmForce
		m.forceItem = &msg.item
		return m, nil

	case actionDoneMsg:
		m.results = append(m.results, pickerResult{text: msg.result, err: msg.err})
		if m.quitting {
			// ctrl+c during a batch: do not start the next removal.
			return m, tea.Quit
		}
		return m.next(1)
	}

	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

// runNext runs the action on the first item in the queue.
func (m PickerModel) runNext() (tea.Model, tea.Cmd) {
	item := m.queue[0]
	m.selected = &item
	m.state = stateLoading
	return m, tea.Batch(m.spinner.Tick, m.action(item))
}

// next drops n items from the queue. It runs the action on the next item,
// or quits when the queue is empty.
func (m PickerModel) next(n int) (tea.Model, tea.Cmd) {
	m.forceItem = nil
	m.queue = m.queue[min(n, len(m.queue)):]
	if len(m.queue) == 0 {
		return m, tea.Quit
	}
	return m.runNext()
}

// skip records the first n queued items as skipped and continues with the rest.
func (m PickerModel) skip(n int) (tea.Model, tea.Cmd) {
	for _, item := range m.queue[:min(n, len(m.queue))] {
		m.results = append(m.results, pickerResult{text: fmt.Sprintf("Skipped worktree '%s'", item.branch), skipped: true})
	}
	return m.next(n)
}

// cancelForce declines the force prompt for a single item and goes back to the list.
func (m PickerModel) cancelForce() (tea.Model, tea.Cmd) {
	m.state = stateBrowsing
	m.forceItem = nil
	m.selected = nil
	m.queue = nil
	return m, nil
}

// toggleMark marks or unmarks the highlighted worktree.
func (m *PickerModel) toggleMark() {
	item, ok := m.list.SelectedItem().(worktreeItem)
	if !ok || item.disabled {
		return
	}
	if m.marked[item.path] {
		delete(m.marked, item.path)
	} else {
		m.marked[item.path] = true
	}

	m.list.Title = m.title
	if len(m.marked) > 0 {
		m.list.Title = fmt.Sprintf("%s (%d selected)", m.title, len(m.marked))
	}
}

// markedItems returns the marked worktrees in list order, filtered or not.
func (m PickerModel) markedItems() []worktreeItem {
	var items []worktreeItem
	for _, li := range m.list.Items() {
		if wi, ok := li.(worktreeItem); ok && !wi.disabled && m.marked[wi.path] {
			items = append(items, wi)
		}
	}
	return items
}

// hasHiddenMarks reports if the filter hides a marked worktree.
func (m PickerModel) hasHiddenMarks() bool {
	visible := 0
	for _, li := range m.list.VisibleItems() {
		if wi, ok := li.(worktreeItem); ok && !wi.disabled && m.marked[wi.path] {
			visible++
		}
	}
	return visible < len(m.markedItems())
}

// progress returns " (2/5)" while a batch runs, or "" for a single item.
func (m PickerModel) progress() string {
	if !m.batch {
		return ""
	}
	current := min(m.batchSize-len(m.queue)+1, m.batchSize)
	return fmt.Sprintf(" (%d/%d)", current, m.batchSize)
}

func (m PickerModel) View() string {
	if m.state == stateLoading && m.selected != nil {
		return fmt.Sprintf("\n%s  %s %s '%s'%s...\n",
			m.resultLines(), m.spinner.View(), m.loadingLabel, m.selected.branch, m.progress())
	}
	if m.state == stateConfirmForce && m.forceItem != nil {
		var b strings.Builder
		fmt.Fprint(&b, "\n")
		if lines := m.resultLines(); lines != "" {
			fmt.Fprintf(&b, "%s\n", lines)
		}
		fmt.Fprintf(&b, "  %s Worktree '%s'%s contains modified or untracked files.\n\n",
			warnStyle.Render("!"), m.forceItem.branch, m.progress())
		fmt.Fprintf(&b, "  %s %s\n\n",
			promptStyle.Render("Force remove?"),
			dimStyle.Render("[y/N]"))
		if m.batch {
			fmt.Fprintf(&b, "  %s\n\n", dimStyle.Render("n skips this worktree · esc stops and skips the rest"))
		}
		return b.String()
	}
	if m.state == stateConfirmBatch {
		var b strings.Builder
		question := "Remove this worktree?"
		if len(m.queue) > 1 {
			question = fmt.Sprintf("Remove these %d worktrees?", len(m.queue))
		}
		fmt.Fprintf(&b, "\n  %s The filter hides marked worktrees. All marked worktrees:\n\n", warnStyle.Render("!"))
		for _, item := range m.queue {
			fmt.Fprintf(&b, "    %s %s\n", markedStyle.Render("●"), item.branch)
		}
		fmt.Fprintf(&b, "\n  %s %s\n\n",
			promptStyle.Render(question),
			dimStyle.Render("[y/N]"))
		return b.String()
	}
	return docStyle.Render(m.list.View())
}

// resultLines renders one line per finished item.
func (m PickerModel) resultLines() string {
	var b strings.Builder
	for _, r := range m.results {
		switch {
		case r.err != nil:
			fmt.Fprintf(&b, "  %s %s\n", failStyle.Render("✗"), r.err)
		case r.skipped:
			fmt.Fprintf(&b, "  %s %s\n", dimStyle.Render("-"), r.text)
		case r.text != "":
			fmt.Fprintf(&b, "  %s %s\n", checkStyle.Render("✓"), r.text)
		}
	}
	return b.String()
}

// ResultMessage returns the result to print after the program exits (outside alt screen).
func (m PickerModel) ResultMessage() string {
	lines := m.resultLines()
	if lines == "" {
		return ""
	}
	return "\n" + lines
}

// SelectedPath returns the path of the selected worktree, or empty string if none selected.
func (m PickerModel) SelectedPath() string {
	if m.selected == nil {
		return ""
	}
	return m.selected.path
}
