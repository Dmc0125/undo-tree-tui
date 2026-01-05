package main

import (
	"fmt"
	"log"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type action int

const (
	increment action = iota
	decrement
	undo
	redo
)

func (a action) string() string {
	switch a {
	case increment:
		return "increment"
	case decrement:
		return "decrement"
	case undo:
		return "undo"
	case redo:
		return "redo"
	default:
		panic("unknown action")
	}
}

type message struct {
	id     int
	action action
	value  int
	isUndo bool

	prev *message
	next []*message
}

func (m *message) process(counter *int) {
	m.isUndo = false
	switch m.action {
	case increment:
		*counter++
	case decrement:
		*counter--
	}
}

func (m *message) undo(counter *int) {
	m.isUndo = true
	switch m.action {
	case increment:
		*counter--
	case decrement:
		*counter++
	}
}

func (m *message) traverse(accumulator *[]*message) {
	for _, next := range m.next {
		*accumulator = append(*accumulator, next)
		next.traverse(accumulator)
	}
}

type messages struct {
	head *message
	tail *message
}

func (m *messages) lastDoneMessage() *message {
	t := m.tail
	for t != nil && t.isUndo {
		t = t.prev
	}
	return t
}

func (m *messages) newMessage(id int, action action, value int) *message {
	mm := &message{
		id:     id,
		action: action,
		value:  value,
	}

	if m.head == nil {
		m.head = mm
		m.tail = mm
	} else {
		t := m.lastDoneMessage()

		if t != nil {
			mm.prev = t
			t.next = []*message{mm}
			m.tail = mm
		} else {
			m.head = mm
			m.tail = mm
		}
	}

	return mm
}

type viewMode string

const (
	viewModeCounter  viewMode = "counter"
	viewModeMessages viewMode = "messages"
)

type model struct {
	mode viewMode

	// messages display
	nextMessageId  int
	messages       *messages
	currentMessage *message

	// counter display
	counter       int
	currentAction action
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		case "tab":
			switch m.mode {
			case viewModeCounter:
				if m.messages.tail != nil {
					m.mode = viewModeMessages
					m.currentMessage = m.messages.tail
				}
			case viewModeMessages:
				m.mode = viewModeCounter
			}
		case "down", "j":
			switch m.mode {
			case viewModeCounter:
				m.currentAction = m.currentAction + 1
				if m.currentAction > 3 {
					m.currentAction = 0
				}
			case viewModeMessages:
				if m.currentMessage.prev != nil {
					m.currentMessage = m.currentMessage.prev
				} else {
					m.currentMessage = m.messages.tail
				}
			}
		case "up", "k":
			switch m.mode {
			case viewModeCounter:
				m.currentAction = m.currentAction - 1
				if m.currentAction < 0 {
					m.currentAction = 3
				}
			case viewModeMessages:
				if len(m.currentMessage.next) != 0 {
					m.currentMessage = m.currentMessage.next[0]
				} else {
					m.currentMessage = m.messages.head
				}
			}
		case "enter":
			log.Println("enter", m.mode, m.currentAction)

			switch m.mode {
			case viewModeCounter:
				switch m.currentAction {
				case undo:
					mm := m.messages.lastDoneMessage()
					if mm != nil {
						mm.undo(&m.counter)
					}
				case redo:
					mm := m.messages.lastDoneMessage()
					if mm != nil {
						if len(mm.next) > 0 {
							mm.next[len(mm.next)-1].process(&m.counter)
						}
					} else if m.messages.head != nil {
						m.messages.head.process(&m.counter)
					}
				default:
					mm := m.messages.newMessage(m.nextMessageId, m.currentAction, 1)
					mm.process(&m.counter)
					m.nextMessageId += 1
				}
			case viewModeMessages:
			}
		}
	}
	return m, nil
}

type row struct {
	divider bool
	text    string
	padding int
}

func (r row) width() int {
	return len(r.text) + r.padding*2
}

func (r row) render(sb *strings.Builder, width int) {
	for range r.padding {
		sb.WriteRune(' ')
	}
	sb.WriteString(r.text)
	for range width - len(r.text) - r.padding*2 {
		sb.WriteRune(' ')
	}
	for range r.padding {
		sb.WriteRune(' ')
	}
}

type column struct {
	minWidth int
	padding  int
	rows     []*row

	width int
}

func (c column) render(sb *strings.Builder, rowIdx int) {
	if rowIdx >= len(c.rows) {
		for range c.padding*2 + c.width {
			sb.WriteRune(' ')
		}
	} else {
		row := c.rows[rowIdx]

		if row.divider {
			for range c.width + c.padding*2 {
				sb.WriteRune('-')
			}
		} else {
			for range c.padding {
				sb.WriteRune(' ')
			}
			row.render(sb, c.width)
			for range c.padding {
				sb.WriteRune(' ')
			}
		}
	}
	sb.WriteRune('|')
}

func renderTable(columns []*column) string {
	for _, col := range columns {
		if len(col.rows) == 0 {
			col.width = col.minWidth
			continue
		}

		longest := max(col.rows[0].width(), col.minWidth)

		for _, row := range col.rows {
			if !row.divider && row.width() > longest {
				longest = row.width()
			}
		}

		col.width = longest
	}

	sb := strings.Builder{}
	rowIdx := 0
	done := make([]bool, len(columns))

outer:
	for {
		for i, col := range columns {
			col.render(&sb, rowIdx)
			if rowIdx == len(col.rows)-1 || len(col.rows) == 0 {
				done[i] = true
			}
		}

		sb.WriteRune('\n')

		for _, d := range done {
			if !d {
				rowIdx += 1
				continue outer
			}
		}
		break
	}

	return sb.String()
}

func renderButton(text string, selected bool) string {
	if selected {
		return fmt.Sprintf("> %s", text)
	}
	return fmt.Sprintf("  %s", text)
}

func (m model) View() string {
	counterView := column{
		padding:  2,
		minWidth: 30,
	}
	counterView.rows = append(counterView.rows, &row{text: fmt.Sprintf("Counter: %d", m.counter)})
	counterView.rows = append(counterView.rows, &row{divider: true})
	counterView.rows = append(counterView.rows, &row{text: renderButton(
		"increment",
		m.mode == viewModeCounter && m.currentAction == increment,
	)})
	counterView.rows = append(counterView.rows, &row{text: renderButton(
		"decrement",
		m.mode == viewModeCounter && m.currentAction == decrement,
	)})
	counterView.rows = append(counterView.rows, &row{text: renderButton(
		"undo",
		m.mode == viewModeCounter && m.currentAction == undo,
	)})
	counterView.rows = append(counterView.rows, &row{text: renderButton(
		"redo",
		m.mode == viewModeCounter && m.currentAction == redo,
	)})

	messages := make([]*message, 0)
	if m.messages.head != nil {
		messages = append(messages, m.messages.head)
		m.messages.head.traverse(&messages)
	}
	slices.Reverse(messages)

	messagesView := column{
		padding:  2,
		minWidth: 30,
	}
	messagesView.rows = append(messagesView.rows, &row{text: "Messages:"})
	messagesView.rows = append(messagesView.rows, &row{divider: true})

	for _, msg := range messages {
		text := fmt.Sprintf("%s: %d", msg.action.string(), msg.value)
		if msg.isUndo {
			text = fmt.Sprintf("%s (undo)", text)
		}

		messagesView.rows = append(messagesView.rows, &row{text: renderButton(
			text,
			m.mode == viewModeMessages && m.currentMessage.id == msg.id,
		)})
	}

	return renderTable([]*column{
		&counterView,
		&messagesView,
	})
}

func main() {
	f, err := tea.LogToFile("log.txt", "debug")
	if err != nil {
		panic(err)
	}
	defer f.Close()

	m := model{
		mode:          viewModeCounter,
		messages:      &messages{},
		counter:       0,
		currentAction: increment,
	}
	if _, err := tea.NewProgram(m, tea.WithAltScreen()).Run(); err != nil {
		panic(err)
	}
}
