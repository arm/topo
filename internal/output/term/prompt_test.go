//go:build linux || darwin

package term_test

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/arm/topo/internal/output/term"
	"github.com/chzyer/readline"
	"github.com/creack/pty"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadPrompt(t *testing.T) {
	requireValue := func(input string) error {
		if input == "" {
			return errors.New("value is required")
		}
		return nil
	}

	t.Run("edits a prefilled value", func(t *testing.T) {
		terminal := newTestPTY(t, "!\r")
		prompt := term.Prompt{Initial: "hello"}

		got, err := term.ReadPrompt(terminal, terminal, prompt)

		require.NoError(t, err)
		assert.Equal(t, "hello!", got)
	})

	t.Run("accepts a prefilled required value without editing", func(t *testing.T) {
		terminal := newTestPTY(t, "\r\x03")
		prompt := term.Prompt{Initial: "hello", Validate: requireValue}

		got, err := term.ReadPrompt(terminal, terminal, prompt)

		require.NoError(t, err)
		assert.Equal(t, "hello", got)
	})

	t.Run("rejects invalid input before accepting a valid value", func(t *testing.T) {
		terminal := newTestPTY(t, "\rhello\r")
		var validated []string
		prompt := term.Prompt{Content: []string{"Value:"}, Validate: func(input string) error {
			validated = append(validated, input)
			return requireValue(input)
		}}

		got, err := term.ReadPrompt(terminal, terminal, prompt)

		require.NoError(t, err)
		assert.Equal(t, "hello", got)
		assert.Equal(t, []string{"", "hello"}, validated)
	})

	t.Run("shows errors only after invalid Enter and clears them on cursor movement", func(t *testing.T) {
		terminal := newTestPTY(t, "\r\x1b[Dhello\r")
		var errorsShown []string
		prompt := term.Prompt{
			Validate: requireValue,
			Hint: func(input, errorMsg string) string {
				if input == "" {
					errorsShown = append(errorsShown, errorMsg)
				}
				return "   Hint"
			},
		}

		got, err := term.ReadPrompt(terminal, terminal, prompt)

		require.NoError(t, err)
		assert.Equal(t, "hello", got)
		assert.Equal(t, []string{"", "value is required", ""}, slices.Compact(errorsShown))
	})

	t.Run("foreground actions", func(t *testing.T) {
		t.Run("Ctrl+R restores the default value without submitting", func(t *testing.T) {
			initial := "sour"
			defaultValue := "sweet"
			inputAfterCtrlR := "yellow"
			enter := "\r"
			terminal := newTestPTY(t, initial+string(term.CtrlR)+inputAfterCtrlR+enter)
			prompt := term.Prompt{Actions: []term.PromptAction{term.NewForegroundAction(term.CtrlR, defaultValue)}}

			got, err := term.ReadPrompt(terminal, terminal, prompt)

			require.NoError(t, err)
			assert.Equal(t, defaultValue+inputAfterCtrlR, got)
		})
	})

	t.Run("background actions", func(t *testing.T) {
		const actionShortcut = '\x14' // Ctrl+T

		t.Run("background action fills the prompt without submitting", func(t *testing.T) {
			var readerDone chan error
			// Register before opening so cleanup closes the PTY before waiting for its reader.
			t.Cleanup(func() {
				if readerDone != nil {
					assert.NoError(t, <-readerDone)
				}
			})
			master, terminal := openTestPTY(t)
			readerDone = make(chan error, 1)
			choose := func(context.Context) (string, error) { return "I am your father", nil }
			prompt := term.Prompt{
				Initial: "original",
				Actions: []term.PromptAction{term.NewBackgroundAction(actionShortcut, choose)},
			}
			go func() {
				output := bufio.NewReader(master)
				if err := waitForPTYOutput(output, "I am your father"); err != nil {
					readerDone <- err
					return
				}
				if _, err := io.WriteString(master, " Luke!\r"); err != nil {
					readerDone <- err
					return
				}
				readerDone <- drainPTYOutput(output)
			}()
			_, err := io.WriteString(master, string(actionShortcut))
			require.NoError(t, err)

			got, err := term.ReadPrompt(terminal, terminal, prompt)

			require.NoError(t, err)
			assert.Equal(t, "I am your father Luke!", got)
		})

		t.Run("shows feedback when a background action is already running", func(t *testing.T) {
			terminal := newTestPTY(t, strings.Repeat(string(actionShortcut), 2)+"\x03")
			shown := make(chan struct{}, 1)
			choose := func(ctx context.Context) (string, error) {
				<-ctx.Done()
				return "", ctx.Err()
			}
			prompt := term.Prompt{
				Actions: []term.PromptAction{term.NewBackgroundAction(actionShortcut, choose)},
				Hint: func(_, errorMsg string) string {
					if errorMsg == "Action already running" {
						select {
						case shown <- struct{}{}:
						default:
						}
					}
					return errorMsg
				},
			}

			_, err := term.ReadPrompt(terminal, terminal, prompt)

			require.ErrorIs(t, err, readline.ErrInterrupt)
			assert.Len(t, shown, 1)
		})

		t.Run("Enter submits edits and discards the late result", func(t *testing.T) {
			terminal := newTestPTY(t, "!"+string(actionShortcut)+"typed\r")
			cancellation := make(chan error, 1)
			action := term.NewBackgroundAction(actionShortcut, func(ctx context.Context) (string, error) {
				<-ctx.Done()
				cancellation <- ctx.Err()
				return "discard this", nil
			})
			prompt := term.Prompt{Initial: "original", Actions: []term.PromptAction{action}}

			got, err := term.ReadPrompt(terminal, terminal, prompt)

			require.NoError(t, err)
			assert.Equal(t, "original!typed", got)
			select {
			case err := <-cancellation:
				assert.ErrorIs(t, err, context.Canceled)
			case <-time.After(5 * time.Second):
				t.Fatal("background action did not observe cancellation")
			}
		})

		t.Run("Ctrl+C interrupts the prompt and cancels the action", func(t *testing.T) {
			terminal := newTestPTY(t, string(actionShortcut)+"\x03")
			cancellation := make(chan error, 1)
			action := term.NewBackgroundAction(actionShortcut, func(ctx context.Context) (string, error) {
				<-ctx.Done()
				cancellation <- ctx.Err()
				return "discard this", nil
			})
			prompt := term.Prompt{Actions: []term.PromptAction{action}}

			_, err := term.ReadPrompt(terminal, terminal, prompt)

			require.ErrorIs(t, err, readline.ErrInterrupt)
			select {
			case err := <-cancellation:
				assert.ErrorIs(t, err, context.Canceled)
			case <-time.After(5 * time.Second):
				t.Fatal("background action did not observe cancellation")
			}
		})
	})

	t.Run("returns an interrupt on cancellation", func(t *testing.T) {
		terminal := newTestPTY(t, "\x03")
		prompt := term.Prompt{Content: []string{"Value:"}}

		_, err := term.ReadPrompt(terminal, terminal, prompt)

		assert.ErrorIs(t, err, readline.ErrInterrupt)
	})
}

func waitForPTYOutput(output *bufio.Reader, want string) error {
	if want == "" {
		return nil
	}
	window := make([]byte, len(want))
	for {
		next, err := output.ReadByte()
		if err != nil {
			return err
		}
		copy(window, window[1:])
		window[len(window)-1] = next
		if string(window) == want {
			return nil
		}
	}
}

func drainPTYOutput(output io.Reader) error {
	_, err := io.Copy(io.Discard, output)
	if errors.Is(err, syscall.EIO) || errors.Is(err, os.ErrClosed) {
		return nil
	}
	return err
}

func newTestPTY(t *testing.T, keys string) *os.File {
	t.Helper()
	var readerDone chan error
	t.Cleanup(func() {
		if readerDone != nil {
			assert.NoError(t, <-readerDone)
		}
	})
	master, terminal := openTestPTY(t)
	readerDone = make(chan error, 1)
	go func() { readerDone <- drainPTYOutput(master) }()
	_, err := io.WriteString(master, keys)
	require.NoError(t, err)
	return terminal
}

func openTestPTY(t *testing.T) (*os.File, *os.File) {
	t.Helper()
	testPty, testTty, err := pty.Open()
	require.NoError(t, err)
	closeFiles := func() {
		for _, file := range []*os.File{testTty, testPty} {
			if err := file.Close(); !errors.Is(err, os.ErrClosed) {
				assert.NoError(t, err)
			}
		}
	}
	timeout := time.AfterFunc(5*time.Second, func() {
		t.Error("timed out waiting for prompt")
		closeFiles()
	})
	t.Cleanup(func() {
		timeout.Stop()
		closeFiles()
	})
	// Queue keys without canonical buffering or Ctrl+C generating a signal.
	_, err = readline.MakeRaw(int(testTty.Fd()))
	require.NoError(t, err)
	require.NoError(t, pty.Setsize(testTty, &pty.Winsize{Rows: 24, Cols: 80}))
	return testPty, testTty
}
