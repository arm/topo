//go:build linux || darwin

package term_test

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/arm/topo/internal/output/term"
	"github.com/chzyer/readline"
	"github.com/creack/pty"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	enter                = "\r"
	ctrlC                = "\x03"
	leftArrow            = "\x1b[D"
	upArrow              = "\x1b[A"
	downArrow            = "\x1b[B"
	requiredValueMessage = "value is required"
	promptTimeout        = 5 * time.Second
)

func TestReadPrompt(t *testing.T) {
	t.Setenv("NO_COLOR", "1")

	t.Run("first choice is selected for submission by default", func(t *testing.T) {
		prompt := term.Prompt{
			Choices: []term.Choice{
				term.NewFixedChoice("Red pill:", "See the truth"),
				term.NewFixedChoice("Blue pill:", "Wake up at home"),
			},
			EditableLabel: "Custom:",
		}
		promptDone := make(chan struct{})
		session := newPromptSession(t, promptDone)

		var got string
		var err error
		go func() {
			defer close(promptDone)
			got, err = term.ReadPrompt(t.Context(), session.terminal, session.terminal, prompt)
		}()

		session.expectOutput(t, "● Red pill: See the truth")
		session.expectOutput(t, "○ Blue pill: Wake up at home")
		session.expectOutput(t, "○ Custom: ")
		session.sendKeys(t, enter)
		<-promptDone

		require.NoError(t, err)
		assert.Equal(t, "See the truth", got)
	})

	t.Run("typing on a choice selects Custom and keeps the first character", func(t *testing.T) {
		prompt := term.Prompt{
			Choices: []term.Choice{
				term.NewFixedChoice("Red pill:", "See the truth"),
				term.NewFixedChoice("Blue pill:", "Wake up at home"),
			},
			EditableLabel: "Custom:",
		}
		promptDone := make(chan struct{})
		session := newPromptSession(t, promptDone)

		var got string
		var err error
		go func() {
			defer close(promptDone)
			got, err = term.ReadPrompt(t.Context(), session.terminal, session.terminal, prompt)
		}()

		session.expectOutput(t, "● Red pill: See the truth")

		session.sendKeys(t, "é")
		session.expectOutput(t, "● Custom: é")

		session.sendKeys(t, "clair"+enter)
		<-promptDone

		require.NoError(t, err)
		assert.Equal(t, "éclair", got)
	})

	t.Run("moves the filled circle to the focused row", func(t *testing.T) {
		prompt := term.Prompt{
			Choices: []term.Choice{
				term.NewFixedChoice("Red pill:", "See the truth"),
				term.NewFixedChoice("Blue pill:", "Wake up at home"),
			},
			EditableLabel: "Custom:",
		}
		promptDone := make(chan struct{})
		session := newPromptSession(t, promptDone)
		go func() {
			defer close(promptDone)
			_, _ = term.ReadPrompt(t.Context(), session.terminal, session.terminal, prompt)
		}()

		session.expectOutput(t, "● Red pill: See the truth")
		session.expectOutput(t, "○ Blue pill: Wake up at home")
		session.expectOutput(t, "○ Custom: ")

		session.sendKeys(t, downArrow)
		session.expectOutput(t, "○ Red pill: See the truth")
		session.expectOutput(t, "● Blue pill: Wake up at home")
		session.expectOutput(t, "○ Custom: ")

		session.sendKeys(t, downArrow)
		session.expectOutput(t, "○ Blue pill: Wake up at home")
		session.expectOutput(t, "● Custom: ")

		session.sendKeys(t, upArrow)
		session.expectOutput(t, "● Blue pill: Wake up at home")
		session.expectOutput(t, "○ Custom: ")
	})

	t.Run("preserves a draft while navigating to choices and back", func(t *testing.T) {
		prompt := term.Prompt{
			Choices: []term.Choice{
				term.NewFixedChoice("Red pill:", "See the truth"),
			},
			EditableLabel: "Custom:",
		}
		promptDone := make(chan struct{})
		session := newPromptSession(t, promptDone)

		var got string
		var err error
		go func() {
			defer close(promptDone)
			got, err = term.ReadPrompt(t.Context(), session.terminal, session.terminal, prompt)
		}()

		session.expectOutput(t, "● Red pill: See the truth")
		session.expectOutput(t, "○ Custom: ")

		session.sendKeys(t, downArrow+"Follow the white rabbt"+leftArrow)
		session.expectOutput(t, "● Custom: Follow the white rabbt")

		session.sendKeys(t, upArrow+leftArrow)
		session.expectOutput(t, "● Red pill: See the truth")
		session.expectOutput(t, "○ Custom: Follow the white rabbt")

		session.sendKeys(t, "i"+enter)
		<-promptDone

		require.NoError(t, err)
		assert.Equal(t, "Follow the white rabbit", got)
	})

	t.Run("accepts only valid values", func(t *testing.T) {
		prompt := term.Prompt{
			Validate:      requireValue,
			EditableLabel: "Value?",
		}
		promptDone := make(chan struct{})
		session := newPromptSession(t, promptDone)

		var got string
		var err error
		go func() {
			defer close(promptDone)
			got, err = term.ReadPrompt(t.Context(), session.terminal, session.terminal, prompt)
		}()

		session.expectOutput(t, "   Value? ")

		session.sendKeys(t, enter)
		session.expectOutput(t, requiredValueMessage)

		session.sendKeys(t, "hello"+enter)
		<-promptDone

		require.NoError(t, err)
		assert.Equal(t, "hello", got)
	})

	t.Run("shows a validation error in the hint and clears it on cursor movement", func(t *testing.T) {
		const readyHint = "Enter a value"
		prompt := term.Prompt{
			Validate:      requireValue,
			EditableLabel: ">",
			Hint: func(_ string, errorMessage string) string {
				if errorMessage != "" {
					return errorMessage
				}
				return readyHint
			},
		}
		promptDone := make(chan struct{})
		session := newPromptSession(t, promptDone)

		var err error
		go func() {
			defer close(promptDone)
			_, err = term.ReadPrompt(t.Context(), session.terminal, session.terminal, prompt)
		}()

		session.expectOutput(t, readyHint)

		session.sendKeys(t, enter)
		session.expectOutput(t, requiredValueMessage)

		session.sendKeys(t, leftArrow)
		session.expectOutput(t, readyHint)

		session.sendKeys(t, "hello"+enter)
		<-promptDone

		require.NoError(t, err)
	})

	t.Run("returns an interrupt on cancellation", func(t *testing.T) {
		prompt := term.Prompt{
			EditableLabel: ">",
		}
		promptDone := make(chan struct{})
		session := newPromptSession(t, promptDone)

		var err error
		go func() {
			defer close(promptDone)
			_, err = term.ReadPrompt(t.Context(), session.terminal, session.terminal, prompt)
		}()

		session.expectOutput(t, "   > ")
		session.sendKeys(t, ctrlC)
		<-promptDone

		assert.ErrorIs(t, err, readline.ErrInterrupt)
	})

	t.Run("picker result remains editable even after Enter during the wait", func(t *testing.T) {
		started := make(chan struct{})
		selection := make(chan string)
		prompt := term.Prompt{
			EditableLabel: "Custom:",
			Validate:      requireValue,
			Choices: []term.Choice{
				term.NewPickerChoice("Choose in browser…", func(ctx context.Context) (string, error) {
					close(started)
					select {
					case value := <-selection:
						return value, nil
					case <-ctx.Done():
						return "", ctx.Err()
					}
				}),
				term.NewFixedChoice("Current:", "Shelbyville"),
			},
		}
		promptDone := make(chan struct{})
		session := newPromptSession(t, promptDone)
		var got string
		var err error
		go func() {
			defer close(promptDone)
			got, err = term.ReadPrompt(t.Context(), session.terminal, session.terminal, prompt)
		}()

		session.expectOutput(t, "● Choose in browser…")
		session.expectOutput(t, "○ Current: Shelbyville")
		session.expectOutput(t, "○ Custom: ")
		select {
		case <-started:
			t.Fatal("picker launched without Enter")
		default:
		}
		session.sendKeys(t, enter)
		session.expectOutput(t, "Waiting for browser selection…")
		session.sendKeys(t, enter)
		select {
		case selection <- "Springfeld":
		case <-time.After(promptTimeout):
			t.Fatal("picker did not launch")
		}
		session.expectOutput(t, "● Custom: Springfeld")
		session.sendKeys(t, leftArrow+leftArrow+leftArrow+"i")
		session.expectOutput(t, "● Custom: Springfield")
		session.sendKeys(t, enter)
		<-promptDone

		require.NoError(t, err)
		assert.Equal(t, "Springfield", got)
	})

	t.Run("interrupting the browser wait returns to the previous Custom draft", func(t *testing.T) {
		prompt := term.Prompt{
			EditableLabel: "Custom:",
			Choices: []term.Choice{
				term.NewPickerChoice("Choose in browser…", func(ctx context.Context) (string, error) {
					<-ctx.Done()
					return "Late selection", nil
				}),
			},
		}
		promptDone := make(chan struct{})
		session := newPromptSession(t, promptDone)
		var got string
		var err error
		go func() {
			defer close(promptDone)
			got, err = term.ReadPrompt(t.Context(), session.terminal, session.terminal, prompt)
		}()

		session.expectOutput(t, "● Choose in browser…")
		session.sendKeys(t, "my draf"+upArrow+enter)
		session.expectOutput(t, "Ctrl+C to go back")
		// This PTY is not our controlling terminal. Deliver the signal that
		// a real terminal sends for Ctrl+C after readline exits raw mode.
		process, signalErr := os.FindProcess(os.Getpid())
		require.NoError(t, signalErr)
		require.NoError(t, process.Signal(os.Interrupt))
		session.expectOutput(t, "● Custom: my draf")
		session.sendKeys(t, "t"+enter)
		<-promptDone

		require.NoError(t, err)
		assert.Equal(t, "my draft", got)
	})

	t.Run("picker failure shows an error and keeps the previous Custom draft", func(t *testing.T) {
		prompt := term.Prompt{
			EditableLabel: "Custom:",
			Choices: []term.Choice{
				term.NewPickerChoice("Choose in browser…", func(context.Context) (string, error) {
					return "", errors.New("could not open browser")
				}),
			},
		}
		promptDone := make(chan struct{})
		session := newPromptSession(t, promptDone)
		var got string
		var err error
		go func() {
			defer close(promptDone)
			got, err = term.ReadPrompt(t.Context(), session.terminal, session.terminal, prompt)
		}()

		session.expectOutput(t, "● Choose in browser…")
		session.sendKeys(t, "manual"+upArrow+enter)
		session.expectOutput(t, "● Custom: manual")
		session.expectOutput(t, "browser picker failed: could not open browser")
		session.sendKeys(t, enter)
		<-promptDone

		require.NoError(t, err)
		assert.Equal(t, "manual", got)
	})
}

func requireValue(value string) error {
	if value == "" {
		return errors.New(requiredValueMessage)
	}
	return nil
}

type promptSession struct {
	terminal *os.File
	testEnd  *os.File

	mu           sync.Mutex
	output       strings.Builder
	matchedBytes int
}

func newPromptSession(t *testing.T, done <-chan struct{}) *promptSession {
	t.Helper()
	testEnd, terminal, err := pty.Open()
	require.NoError(t, err)
	var readerDone chan error
	t.Cleanup(func() {
		assert.NoError(t, terminal.Close())
		assert.NoError(t, testEnd.Close())
		if readerDone != nil {
			if err := <-readerDone; !errors.Is(err, syscall.EIO) && !errors.Is(err, os.ErrClosed) {
				assert.NoError(t, err)
			}
		}
	})
	// Keep input raw during cleanup so Ctrl+C is delivered as a key.
	_, err = readline.MakeRaw(int(terminal.Fd()))
	require.NoError(t, err)
	require.NoError(t, pty.Setsize(terminal, &pty.Winsize{Rows: 24, Cols: 80}))

	session := &promptSession{terminal: terminal, testEnd: testEnd}
	readerDone = make(chan error, 1)
	go func() {
		_, err := io.Copy(session, testEnd)
		readerDone <- err
	}()
	t.Cleanup(func() {
		select {
		case <-done:
			return
		default:
		}
		// Closing the PTY alone may not interrupt a pending read on macOS.
		_, err := io.WriteString(testEnd, ctrlC)
		assert.NoError(t, err)
		select {
		case <-done:
		case <-time.After(promptTimeout):
			t.Error("prompt did not exit after Ctrl+C")
		}
	})
	return session
}

func (s *promptSession) Write(data []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.output.Write(data)
}

func (s *promptSession) sendKeys(t *testing.T, keys string) {
	t.Helper()
	_, err := io.WriteString(s.testEnd, keys)
	require.NoError(t, err)
}

// expectOutput looks for a fresh occurrence after the previous match.
func (s *promptSession) expectOutput(t *testing.T, fragment string) {
	t.Helper()
	timeout := time.NewTimer(promptTimeout)
	defer timeout.Stop()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()

	for {
		s.mu.Lock()
		output := s.output.String()[s.matchedBytes:]
		s.mu.Unlock()
		if index := strings.Index(output, fragment); index >= 0 {
			s.matchedBytes += index + len(fragment)
			return
		}
		select {
		case <-ticker.C:
		case <-timeout.C:
			t.Fatalf("terminal output did not contain %q after the previous match; got %q", fragment, output)
		}
	}
}
