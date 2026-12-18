//go:build linux || darwin

package term_test

import (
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
	requiredValueMessage = "value is required"
	promptTimeout        = 5 * time.Second
)

func TestReadPrompt(t *testing.T) {
	t.Run("edits a prefilled value", func(t *testing.T) {
		prompt := term.Prompt{Prefix: "> ", Initial: "hello"}
		promptDone := make(chan struct{})
		session := newPromptSession(t, promptDone)

		var got string
		var err error
		go func() {
			defer close(promptDone)
			got, err = term.ReadPrompt(session.terminal, session.terminal, prompt)
		}()

		session.expectOutput(t, "> hello")
		session.sendKeys(t, "!"+enter)
		<-promptDone

		require.NoError(t, err)
		assert.Equal(t, "hello!", got)
	})

	t.Run("accepts a prefilled required value without editing", func(t *testing.T) {
		prompt := term.Prompt{Prefix: "> ", Initial: "hello", Validate: requireValue}
		promptDone := make(chan struct{})
		session := newPromptSession(t, promptDone)

		var got string
		var err error
		go func() {
			defer close(promptDone)
			got, err = term.ReadPrompt(session.terminal, session.terminal, prompt)
		}()

		session.expectOutput(t, "> hello")
		session.sendKeys(t, enter)
		<-promptDone

		require.NoError(t, err)
		assert.Equal(t, "hello", got)
	})

	t.Run("rejects invalid input before accepting a valid value", func(t *testing.T) {
		prompt := term.Prompt{Prefix: "> ", Validate: requireValue}
		promptDone := make(chan struct{})
		session := newPromptSession(t, promptDone)

		var got string
		var err error
		go func() {
			defer close(promptDone)
			got, err = term.ReadPrompt(session.terminal, session.terminal, prompt)
		}()

		session.expectOutput(t, "> ")
		session.sendKeys(t, enter)
		session.expectOutput(t, requiredValueMessage)
		session.sendKeys(t, "hello"+enter)
		<-promptDone

		require.NoError(t, err)
		assert.Equal(t, "hello", got)
	})

	t.Run("shows a validation error in the hint only after invalid Enter and clears it on cursor movement", func(t *testing.T) {
		const readyHint = "Enter a value"
		prompt := term.Prompt{
			Validate: requireValue,
			Hint: func(_, errorMessage string) string {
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
			_, err = term.ReadPrompt(session.terminal, session.terminal, prompt)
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
		prompt := term.Prompt{Prefix: "> "}
		promptDone := make(chan struct{})
		session := newPromptSession(t, promptDone)

		var err error
		go func() {
			defer close(promptDone)
			_, err = term.ReadPrompt(session.terminal, session.terminal, prompt)
		}()

		session.expectOutput(t, "> ")
		session.sendKeys(t, ctrlC)
		<-promptDone

		assert.ErrorIs(t, err, readline.ErrInterrupt)
	})
}

func requireValue(input string) error {
	if input == "" {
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
