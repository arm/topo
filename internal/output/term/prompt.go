package term

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unicode"

	"github.com/chzyer/readline"
)

// Choice is a row in a prompt. Use the constructors to create one.
type Choice struct {
	label    string
	editable bool
	value    string
}

// NewChoice creates a choice that submits a fixed value.
func NewChoice(label, value string) Choice {
	return Choice{label: label, value: value}
}

// NewEditableChoice creates a choice that lets the user enter a value.
func NewEditableChoice(label string) Choice {
	return Choice{label: label, editable: true}
}

type Prompt struct {
	Choices  []Choice                 // Display order. The first row starts selected; at most one row is editable.
	Validate func(value string) error // A non-nil error blocks submission and is shown in the hint.
	Content  []string
	Hint     func(value string, errorMsg string) string
}

func ReadPrompt(inputFile, outputFile *os.File, prompt Prompt) (_ string, err error) {
	if !IsTerminal(inputFile) || !IsTerminal(outputFile) {
		panic("internal error: ReadPrompt not running in an interactive terminal")
	}

	if len(prompt.Choices) == 0 {
		panic("internal error: ReadPrompt requires at least one choice")
	}
	// Place readline on the editable row, or on the last row in a preset-only prompt.
	readlineRowIndex := len(prompt.Choices) - 1
	editable := false
	for i, choice := range prompt.Choices {
		if choice.editable {
			if editable {
				panic("internal error: ReadPrompt accepts only one editable choice")
			}
			readlineRowIndex, editable = i, true
		}
	}

	inputFd := int(inputFile.Fd())   // #nosec G115 - posix fds and Windows handles fit into an int
	outputFd := int(outputFile.Fd()) // #nosec G115
	var inputOriginalState *readline.State
	output := &promptOutput{writer: outputFile}

	state := choiceState{choices: prompt.Choices}
	var validationMessage string
	painter := promptPainter{
		choices:          prompt.Choices,
		readlineRowIndex: readlineRowIndex,
		palette:          NewPaletteFor(outputFile),
	}
	if editable {
		painter.prefix = painter.rowLabel(readlineRowIndex, false)
	}
	getTerminalWidth := func() int {
		terminalWidth, _, err := readline.GetSize(outputFd)
		if err != nil {
			return 0
		}
		return terminalWidth
	}
	editor, err := readline.NewEx(&readline.Config{
		Prompt: painter.prefix,
		Stdin:  inputFile,
		Painter: promptPaintFunc(func(line []rune) []rune {
			// Readline appends a newline to the buffer for its final paint on submit,
			// interrupt, or Ctrl+D on an empty buffer. End the prompt instead of restoring the edit cursor.
			editableText, finishing := strings.CutSuffix(string(line), lineFeed)
			state.editableText = editableText
			hint := validationMessage
			if !finishing && prompt.Hint != nil {
				hint = prompt.Hint(state.selectedValue(), hint)
			}
			return painter.paint(editableText, hint, state.selected, getTerminalWidth(), finishing)
		}),
		Stdout:              output,
		Stderr:              output,
		HistoryLimit:        -1,
		ForceUseInteractive: true,
		FuncGetWidth:        getTerminalWidth,
		FuncMakeRaw: func() error {
			var err error
			inputOriginalState, err = readline.MakeRaw(inputFd)
			return err
		},
		FuncExitRaw: func() error {
			if inputOriginalState == nil {
				return nil
			}
			err := readline.Restore(inputFd, inputOriginalState)
			if syscallErr, ok := errors.AsType[syscall.Errno](err); ok && syscallErr == 0 {
				err = nil
			}
			return err
		},
	})
	if err != nil {
		return "", err
	}
	defer func() {
		err = errors.Join(err, output.Close(), editor.Close())
	}()

	editor.Config.FuncFilterInputRune = func(key rune) (rune, bool) {
		validationMessage = ""
		switch key {
		case readline.CharCtrlL:
			// Repaint without clearing the rows reserved above the editor.
			editor.Refresh()
			return readline.CharBell, true
		case readline.CharPrev:
			state.selectPrev()
			editor.Refresh()
			return readline.CharBell, true
		case readline.CharNext:
			state.selectNext()
			editor.Refresh()
			return readline.CharBell, true
		case readline.CharEnter, readline.CharCtrlJ:
			if prompt.Validate != nil {
				if err := prompt.Validate(state.selectedValue()); err != nil {
					validationMessage = err.Error()
					return key, false
				}
			}
		case readline.CharInterrupt, 0:
			// Let readline handle cancellation and EOF.
		case readline.CharDelete:
			if !state.isSelectedEditable() {
				// On a preset, Ctrl+D must not edit the hidden text in the editable row or signal EOF.
				return key, false
			}
		default:
			if !state.isSelectedEditable() {
				// Use CharBell as a no-op so editing keys can't modify the hidden text in the editable row.
				return readline.CharBell, true
			}
		}
		return key, true
	}
	for _, line := range prompt.Content {
		if _, err := fmt.Fprint(outputFile, line+lineBreak); err != nil {
			return "", err
		}
	}
	if _, err := fmt.Fprint(outputFile, strings.Repeat(lineBreak, readlineRowIndex)); err != nil {
		return "", err
	}
	editableText, err := editor.Readline()
	if err != nil {
		return "", err
	}
	state.editableText = editableText
	return state.selectedValue(), nil
}

const (
	clearToEnd              = "\x1b[J"
	beginSynchronizedUpdate = "\x1b[?2026h"
	endSynchronizedUpdate   = "\x1b[?2026l"
	carriageReturn          = "\r"
	lineFeed                = "\n"
	lineBreak               = carriageReturn + lineFeed
	cursorUpOneRow          = "\x1b[A"
	cursorUpRows            = "\x1b[%dA"
	backspace               = "\b"
	disableAutowrap         = "\x1b[?7l"
	enableAutowrap          = "\x1b[?7h"
	cursorForwardColumns    = "\x1b[%dC"
	hideCursor              = "\x1b[?25l"
	showCursor              = "\x1b[?25h"
)

type promptOutput struct {
	writer io.Writer
	mu     sync.Mutex
	closed bool
}

func (w *promptOutput) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return len(data), nil
	}
	// Readline backspaces before moving up across a wrapped row. With reverse wrapping, that backspace already moves up, so remove the redundant step.
	frame := bytes.ReplaceAll(data, []byte(backspace+cursorUpOneRow), []byte(cursorUpOneRow))
	// Readline writes its clear and repaint separately; display them together.
	if bytes.HasPrefix(frame, []byte(clearToEnd)) {
		frame = append([]byte(beginSynchronizedUpdate), frame...)
	} else {
		frame = append(frame, endSynchronizedUpdate...)
	}
	_, err := w.writer.Write(frame)
	if err != nil {
		return 0, err
	}
	return len(data), nil
}

func (w *promptOutput) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil
	}
	w.closed = true
	_, err := fmt.Fprint(w.writer, showCursor+endSynchronizedUpdate)
	return err
}

type choiceState struct {
	choices      []Choice
	selected     int
	editableText string
}

func (s *choiceState) selectPrev() {
	s.selected = max(0, s.selected-1)
}

func (s *choiceState) selectNext() {
	s.selected = min(len(s.choices)-1, s.selected+1)
}

func (s *choiceState) isSelectedEditable() bool {
	return s.choices[s.selected].editable
}

func (s *choiceState) selectedValue() string {
	choice := s.choices[s.selected]
	if choice.editable {
		return s.editableText
	}
	return choice.value
}

type promptPaintFunc func([]rune) []rune

func (paint promptPaintFunc) Paint(line []rune, _ int) []rune {
	return paint(line)
}

type promptPainter struct {
	choices          []Choice
	readlineRowIndex int
	palette          Palette
	prefix           string
}

func (p *promptPainter) paint(editableText, hint string, selected, terminalWidth int, finishing bool) []rune {
	runes := readline.Runes{}
	prefixWidth := runes.WidthAll(runes.ColorFilter([]rune(p.prefix)))
	rowsAbove := p.readlineRowIndex
	if terminalWidth > 0 && prefixWidth > 0 {
		// Readline emits its prefix before calling Paint; back up if it wrapped.
		rowsAbove += (prefixWidth - 1) / terminalWidth
	}

	var output strings.Builder
	output.WriteString(carriageReturn)
	if rowsAbove > 0 {
		fmt.Fprintf(&output, cursorUpRows, rowsAbove)
	}
	for i := range p.readlineRowIndex {
		p.writeNonEditableChoiceRow(&output, i, selected)
		output.WriteString(lineBreak)
	}

	column := 0
	if p.choices[p.readlineRowIndex].editable {
		column = p.writeEditableChoiceRow(&output, editableText, selected, terminalWidth, prefixWidth)
	} else {
		p.writeNonEditableChoiceRow(&output, p.readlineRowIndex, selected)
	}
	rowsBelow := 0
	for i := p.readlineRowIndex + 1; i < len(p.choices); i++ {
		output.WriteString(lineBreak)
		p.writeNonEditableChoiceRow(&output, i, selected)
		rowsBelow++
	}
	if finishing {
		output.WriteString(showCursor + lineBreak)
		return []rune(output.String())
	}

	if hint != "" {
		output.WriteString(lineBreak + lineBreak + disableAutowrap + hint + enableAutowrap)
		rowsBelow += 2
	}
	// Readline expects the cursor back at the end of its buffer before it moves
	// left to the editing position.
	output.WriteString(carriageReturn)
	if rowsBelow > 0 {
		fmt.Fprintf(&output, cursorUpRows, rowsBelow)
	}
	if column > 0 {
		fmt.Fprintf(&output, cursorForwardColumns, column)
	}
	if p.choices[selected].editable {
		output.WriteString(showCursor)
	} else {
		output.WriteString(hideCursor)
	}
	return []rune(output.String())
}

func (p *promptPainter) rowLabel(index int, selected bool) string {
	choice := p.choices[index]
	if len(p.choices) == 1 && choice.editable {
		return "   " + p.palette.Color(Magenta, choice.label) + " "
	}
	if selected {
		return "   " + p.palette.Color(Magenta, "● "+choice.label) + " "
	}
	return "   ○ " + choice.label + " "
}

func (p *promptPainter) writeNonEditableChoiceRow(output *strings.Builder, index, selected int) {
	// Keep presets to one physical row so readline's row stays fixed.
	value := p.choices[index].value
	if strings.IndexFunc(value, func(r rune) bool { return !unicode.IsGraphic(r) }) >= 0 {
		value = strconv.QuoteToGraphic(value)
	}
	output.WriteString(disableAutowrap + p.rowLabel(index, index == selected) + value + enableAutowrap)
}

func (p *promptPainter) writeEditableChoiceRow(output *strings.Builder, editableText string, selected, terminalWidth, prefixWidth int) int {
	output.WriteString(p.rowLabel(p.readlineRowIndex, selected == p.readlineRowIndex) + editableText)
	runes := readline.Runes{}
	cells := prefixWidth + runes.WidthAll([]rune(editableText))
	if terminalWidth > 0 {
		if cells > 0 && cells%terminalWidth == 0 {
			output.WriteString(lineBreak)
		}
		return cells % terminalWidth
	}
	return cells
}
