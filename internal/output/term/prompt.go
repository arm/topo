package term

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unicode"

	"github.com/chzyer/readline"
)

// Choice is a prompt row that submits a fixed value or opens a picker.
type Choice struct {
	label string
	value string
	pick  func(context.Context) (string, error)
}

func NewFixedChoice(label, value string) Choice {
	return Choice{label: label, value: value}
}

// NewPickerChoice adds a row whose result replaces the editable without submitting it.
func NewPickerChoice(label string, pick func(context.Context) (string, error)) Choice {
	if pick == nil {
		panic("internal error: picker choice requires a picker")
	}
	return Choice{label: label, pick: pick}
}

type Prompt struct {
	Choices       []Choice // Rows above the editable row, in display order.
	EditableLabel string
	Validate      func(value string) error // A non-nil error blocks submission and is shown in the hint.
	Content       []string
	Hint          func(value string, errorMsg string) string
}

func ReadPrompt(ctx context.Context, inputFile, outputFile *os.File, prompt Prompt) (string, error) {
	if !IsTerminal(inputFile) || !IsTerminal(outputFile) {
		panic("internal error: ReadPrompt not running in an interactive terminal")
	}
	for _, line := range prompt.Content {
		if _, err := fmt.Fprint(outputFile, line+lineBreak); err != nil {
			return "", err
		}
	}
	state := promptState{choices: prompt.Choices, validate: prompt.Validate}
	for {
		var err error
		state, err = readPromptSession(inputFile, outputFile, prompt, state)
		if err != nil {
			return "", err
		}
		pick := state.selectedPicker()
		if pick == nil {
			return state.selectedValue(), nil
		}
		if !state.pickerRequested {
			// Readline can return the hidden draft if stdin reaches EOF.
			return "", io.EOF
		}
		pending := newPendingPicker(pick)
		// Readline has exited raw mode, so Ctrl+C arrives as SIGINT.
		// Keep it registered for as long as the cancel hint is visible.
		pickerCtx, stopWaiting := signal.NotifyContext(ctx, os.Interrupt)
		frame := pickerWaitFrame(pending.inProgressMessage, pending.hint, NewPaletteFor(outputFile))
		var result pickerResult
		if _, err = fmt.Fprint(outputFile, frame); err == nil {
			result = pending.waitForValue(pickerCtx)
			err = ctx.Err()
		}
		_, restoreErr := fmt.Fprint(outputFile, carriageReturn+clearToEnd+enableAutowrap+showCursor)
		stopWaiting()
		if err := errors.Join(err, restoreErr); err != nil {
			return "", err
		}
		// Enter pressed during the wait must not confirm the result.
		if err := discardTerminalInput(inputFile.Fd()); err != nil {
			return "", fmt.Errorf("discard input after browser picker: %w", err)
		}
		state.editableText, state.validationError = resolvePickerResult(state.editableText, result)
		state.selectEditable()
	}
}

func newPendingPicker(pick func(context.Context) (string, error)) pendingPicker {
	return pendingPicker{
		hint:              "Ctrl+C to cancel",
		inProgressMessage: "Waiting for browser selection…",
		pick:              pick,
	}
}

type pendingPicker struct {
	hint              string
	inProgressMessage string
	pick              func(context.Context) (string, error)
}

func (p pendingPicker) waitForValue(ctx context.Context) pickerResult {
	value, err := p.pick(ctx)
	return pickerResult{value: value, err: err, canceled: ctx.Err() != nil}
}

type pickerResult struct {
	value    string
	err      error
	canceled bool
}

func pickerWaitFrame(message, hint string, palette Palette) string {
	const hintOffset = 2
	return hideCursor + disableAutowrap + "   " + message +
		carriageReturn + fmt.Sprintf(cursorDownRows, hintOffset) + "   " + palette.Color(Dim, hint) +
		enableAutowrap + carriageReturn + fmt.Sprintf(cursorUpRows, hintOffset)
}

func resolvePickerResult(editableText string, result pickerResult) (string, error) {
	if result.canceled {
		return editableText, nil
	}
	if result.err != nil {
		return editableText, fmt.Errorf("browser picker failed: %w", result.err)
	}
	if strings.ContainsFunc(result.value, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return editableText, errors.New("browser picker failed: selection contains non-printable characters")
	}
	return result.value, nil
}

func readPromptSession(inputFile, outputFile *os.File, prompt Prompt, state promptState) (_ promptState, err error) {
	inputFd := int(inputFile.Fd())   // #nosec G115 - posix fds and Windows handles fit into an int
	outputFd := int(outputFile.Fd()) // #nosec G115
	var inputOriginalState *readline.State
	output := &promptOutput{writer: outputFile}

	painter := promptPainter{
		choices:       prompt.Choices,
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
	var editor *readline.Instance
	editor, err = readline.NewEx(&readline.Config{
		Prompt: painter.prefix,
		Stdin:  inputFile,
		Painter: promptPaintFunc(func(line []rune) []rune {
			// Readline appends a newline to the buffer for its final paint on submit,
			// interrupt, or Ctrl+D on an empty buffer. End the prompt instead of restoring the edit cursor.
			editableText, isFinalPaint := strings.CutSuffix(string(line), lineFeed)
			state.editableText = editableText
			terminalWidth := getTerminalWidth()
			if isFinalPaint && state.pickerRequested {
				return []rune(painter.cursorToPromptStart(terminalWidth) + clearToEnd)
			}
			var hint string
			if !isFinalPaint {
				hint = painter.hint(&state, prompt.Hint)
			}
			return painter.paint(editableText, hint, state.selected, terminalWidth, isFinalPaint)
		}),
		FuncFilterInputRune: func(key rune) (rune, bool) {
			// Readline can deliver EOF when closing the editor, after Readline returns.
			if key == 0 {
				return key, true
			}
			state.clearValidationError()
			switch key {
			case readline.CharCtrlL, readline.CharPrev, readline.CharNext:
				switch key {
				case readline.CharPrev:
					state.selectPrev()
				case readline.CharNext:
					state.selectNext()
				}
				// Refresh without clearing the menu or queueing an extra readline read.
				editor.Refresh()
				return readline.CharBell, true
			case readline.CharEnter, readline.CharCtrlJ:
				return key, state.confirm()
			case readline.CharInterrupt:
				// Let readline handle interruption.
			case readline.CharDelete:
				// Ctrl+D must not edit a hidden draft or signal EOF from a choice row.
				return key, state.isEditing()
			default:
				if unicode.IsPrint(key) {
					state.selectEditable()
				} else if !state.isEditing() {
					return readline.CharBell, true
				}
			}
			return key, true
		},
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
		return promptState{}, err
	}
	defer func() {
		err = errors.Join(err, output.Close(), editor.Close())
	}()
	if _, err := fmt.Fprint(outputFile, strings.Repeat(lineBreak, len(prompt.Choices))); err != nil {
		return promptState{}, err
	}
	if state.editableText != "" {
		editor.Operation.SetBuffer(state.editableText)
	}
	state.editableText, err = editor.Readline()
	return state, err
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
	cursorDownRows          = "\x1b[%dB"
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

type promptPaintFunc func([]rune) []rune

func (paint promptPaintFunc) Paint(line []rune, _ int) []rune {
	return paint(line)
}

type promptPainter struct {
	choices       []Choice
	editableLabel string
	palette       Palette
	prefix        string
}

func (p *promptPainter) paint(editableText, hint string, selected, terminalWidth int, isFinalPaint bool) []rune {
	var output strings.Builder
	output.WriteString(p.cursorToPromptStart(terminalWidth))
	for i, choice := range p.choices {
		p.writeChoiceRow(&output, choice, i == selected)
		output.WriteString(lineBreak)
	}

	editing := selected == len(p.choices)
	column := p.writeEditableRow(&output, editableText, editing, terminalWidth, p.prefixWidth())
	if isFinalPaint {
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

func (p *promptPainter) cursorToPromptStart(terminalWidth int) string {
	rowsAbove := len(p.choices)
	if prefixWidth := p.prefixWidth(); terminalWidth > 0 && prefixWidth > 0 {
		// Readline emits its prefix before calling Paint, back up if it wrapped.
		rowsAbove += (prefixWidth - 1) / terminalWidth
	}
	if rowsAbove == 0 {
		return carriageReturn
	}
	return carriageReturn + fmt.Sprintf(cursorUpRows, rowsAbove)
}

func (p *promptPainter) writeChoiceRow(output *strings.Builder, choice Choice, selected bool) {
	// Keep choices to one physical row so readline's row stays fixed.
	value := choice.value
	if strings.IndexFunc(value, func(r rune) bool { return !unicode.IsGraphic(r) }) >= 0 {
		value = strconv.QuoteToGraphic(value)
	}
	output.WriteString(disableAutowrap + p.rowLabel(choice.label, selected) + value + enableAutowrap)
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

func (p *promptPainter) prefixWidth() int {
	runes := readline.Runes{}
	return runes.WidthAll(runes.ColorFilter([]rune(p.prefix)))
}

func (p *promptPainter) rowLabel(label string, selected bool) string {
	if len(p.choices) == 0 {
		return "   " + p.palette.Color(Magenta, label) + " "
	}
	if selected {
		return "   " + p.palette.Color(Magenta, "● "+label) + " "
	}
	return "   ○ " + label + " "
}

func (p *promptPainter) hint(state *promptState, format func(value, errorMsg string) string) string {
	if state.selectedPicker() != nil {
		return "   " + p.palette.Color(Dim, "Enter to open browser · ↑/↓ choose · Ctrl+C cancel")
	}
	var errorMsg string
	if state.validationError != nil {
		errorMsg = state.validationError.Error()
	}
	if format != nil {
		return format(state.selectedValue(), errorMsg)
	}
	return errorMsg
}
