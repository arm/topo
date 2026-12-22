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

// Preset is a prompt row that submits a fixed value.
type Preset struct {
	Label string
	Value string
}

type Prompt struct {
	Presets       []Preset                 // Optional fixed rows above the editable row, in display order.
	EditableLabel string                   // Label for the single editable row at the bottom.
	Validate      func(value string) error // A non-nil error blocks submission and is shown in the hint.
	Content       []string
	Hint          func(value string, errorMsg string) string
}

func ReadPrompt(inputFile, outputFile *os.File, prompt Prompt) (_ string, err error) {
	if !IsTerminal(inputFile) || !IsTerminal(outputFile) {
		panic("internal error: ReadPrompt not running in an interactive terminal")
	}

	inputFd := int(inputFile.Fd())   // #nosec G115 - posix fds and Windows handles fit into an int
	outputFd := int(outputFile.Fd()) // #nosec G115
	var inputOriginalState *readline.State
	output := &promptOutput{writer: outputFile}

	state := choiceState{presets: prompt.Presets}
	var validationMessage string
	painter := promptPainter{
		presets:       prompt.Presets,
		editableLabel: prompt.EditableLabel,
		palette:       NewPaletteFor(outputFile),
	}
	painter.prefix = painter.rowLabel(prompt.EditableLabel, false)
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
			if state.isSelectedEditable() {
				break
			}
			if !unicode.IsPrint(key) {
				// Use CharBell as a no-op so editing keys can't modify the hidden text in the editable row.
				return readline.CharBell, true
			}
			state.selected = len(state.presets)
		}
		return key, true
	}
	for _, line := range prompt.Content {
		if _, err := fmt.Fprint(outputFile, line+lineBreak); err != nil {
			return "", err
		}
	}
	if _, err := fmt.Fprint(outputFile, strings.Repeat(lineBreak, len(prompt.Presets))); err != nil {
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
	presets      []Preset
	selected     int
	editableText string
}

func (s *choiceState) selectPrev() {
	s.selected = max(0, s.selected-1)
}

func (s *choiceState) selectNext() {
	s.selected = min(len(s.presets), s.selected+1)
}

func (s *choiceState) isSelectedEditable() bool {
	return s.selected == len(s.presets)
}

func (s *choiceState) selectedValue() string {
	if s.isSelectedEditable() {
		return s.editableText
	}
	return s.presets[s.selected].Value
}

type promptPaintFunc func([]rune) []rune

func (paint promptPaintFunc) Paint(line []rune, _ int) []rune {
	return paint(line)
}

type promptPainter struct {
	presets       []Preset
	editableLabel string
	palette       Palette
	prefix        string
}

func (p *promptPainter) paint(editableText, hint string, selected, terminalWidth int, finishing bool) []rune {
	runes := readline.Runes{}
	prefixWidth := runes.WidthAll(runes.ColorFilter([]rune(p.prefix)))
	rowsAbove := len(p.presets)
	if terminalWidth > 0 && prefixWidth > 0 {
		// Readline emits its prefix before calling Paint; back up if it wrapped.
		rowsAbove += (prefixWidth - 1) / terminalWidth
	}

	var output strings.Builder
	output.WriteString(carriageReturn)
	if rowsAbove > 0 {
		fmt.Fprintf(&output, cursorUpRows, rowsAbove)
	}
	for i, preset := range p.presets {
		p.writePresetRow(&output, preset, i == selected)
		output.WriteString(lineBreak)
	}

	editing := selected == len(p.presets)
	column := p.writeEditableRow(&output, editableText, editing, terminalWidth, prefixWidth)
	if finishing {
		output.WriteString(showCursor + lineBreak)
		return []rune(output.String())
	}

	// Readline expects the cursor back at the end of its buffer before it moves
	// left to the editing position.
	if hint != "" {
		output.WriteString(lineBreak + lineBreak + disableAutowrap + hint + enableAutowrap)
	}
	output.WriteString(carriageReturn)
	if hint != "" {
		fmt.Fprintf(&output, cursorUpRows, 2)
	}
	if column > 0 {
		fmt.Fprintf(&output, cursorForwardColumns, column)
	}
	if editing {
		output.WriteString(showCursor)
	} else {
		output.WriteString(hideCursor)
	}
	return []rune(output.String())
}

func (p *promptPainter) rowLabel(label string, selected bool) string {
	if len(p.presets) == 0 {
		return "   " + p.palette.Color(Magenta, label) + " "
	}
	if selected {
		return "   " + p.palette.Color(Magenta, "● "+label) + " "
	}
	return "   ○ " + label + " "
}

func (p *promptPainter) writePresetRow(output *strings.Builder, preset Preset, selected bool) {
	// Keep presets to one physical row so readline's row stays fixed.
	value := preset.Value
	if strings.IndexFunc(value, func(r rune) bool { return !unicode.IsGraphic(r) }) >= 0 {
		value = strconv.QuoteToGraphic(value)
	}
	output.WriteString(disableAutowrap + p.rowLabel(preset.Label, selected) + value + enableAutowrap)
}

func (p *promptPainter) writeEditableRow(output *strings.Builder, editableText string, selected bool, terminalWidth, prefixWidth int) int {
	output.WriteString(p.rowLabel(p.editableLabel, selected) + editableText)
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
