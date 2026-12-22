//go:build linux || darwin

package parameter_test

import (
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/arm/topo/internal/fact"
	"github.com/arm/topo/internal/parameter"
	"github.com/chzyer/readline"
	"github.com/creack/pty"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	terminalWaitTimeout      = 5 * time.Second
	promptOutputPollInterval = 10 * time.Millisecond
	readyHint                = "Enter to confirm"
	enter                    = "\r"
	upArrow                  = "\x1b[A"
	downArrow                = "\x1b[B"
)

func TestNewInteractiveResolver(t *testing.T) {
	t.Run("prompts for parameters in order", func(t *testing.T) {
		toResolve := parameter.ProjectParameters{
			Parameters: []parameter.Parameter{
				{
					Name:          "CHARACTER",
					ExistingValue: new("Bart"),
				},
				{Name: "HANGOUT"},
			},
		}
		resolverDone := make(chan struct{})
		session := newTerminalSession(t, resolverDone)
		resolver := parameter.NewInteractiveResolver(t.Context(), session.terminal, session.terminal, nil, true)

		var got parameter.Changes
		var err error
		go func() {
			defer close(resolverDone)
			got, err = resolver.Resolve(toResolve)
		}()

		requirePromptContainsFragments(t, session, "1/2 CHARACTER", "● Current: Bart", "○ Custom: ", readyHint)
		session.SendKeys(t, downArrow+"Lisa"+enter)
		requirePromptContainsFragments(t, session, "2/2 HANGOUT")
		session.SendKeys(t, "Kwik-E-Mart"+enter)
		<-resolverDone

		require.NoError(t, err)
		assert.Equal(t, parameter.Changes{"CHARACTER": new("Lisa"), "HANGOUT": new("Kwik-E-Mart")}, got)
	})

	t.Run("accepting the existing value leaves it unchanged", func(t *testing.T) {
		toResolve := parameter.ProjectParameters{
			Parameters: []parameter.Parameter{
				{
					Name:          "CHARACTER",
					ExistingValue: new("Marge"),
				},
			},
		}
		resolverDone := make(chan struct{})
		session := newTerminalSession(t, resolverDone)
		resolver := parameter.NewInteractiveResolver(t.Context(), session.terminal, session.terminal, nil, true)

		var got parameter.Changes
		var err error
		go func() {
			defer close(resolverDone)
			got, err = resolver.Resolve(toResolve)
		}()

		requirePromptContainsFragments(t, session, "● Current: Marge", "○ Custom: ", readyHint)
		session.SendKeys(t, enter)
		<-resolverDone

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("submitting blank input unsets an empty existing value", func(t *testing.T) {
		toResolve := parameter.ProjectParameters{
			Parameters: []parameter.Parameter{
				{
					Name:          "CHARACTER",
					ExistingValue: new(""),
				},
			},
		}
		resolverDone := make(chan struct{})
		session := newTerminalSession(t, resolverDone)
		resolver := parameter.NewInteractiveResolver(t.Context(), session.terminal, session.terminal, nil, true)

		var got parameter.Changes
		var err error
		go func() {
			defer close(resolverDone)
			got, err = resolver.Resolve(toResolve)
		}()

		requirePromptContainsFragments(t, session, "   > ", readyHint)
		session.SendKeys(t, enter)
		<-resolverDone

		require.NoError(t, err)
		assert.Equal(t, parameter.Changes{"CHARACTER": nil}, got)
	})

	t.Run("submitting blank Custom instead of Current unsets it", func(t *testing.T) {
		toResolve := parameter.ProjectParameters{
			Parameters: []parameter.Parameter{
				{
					Name:          "CHARACTER",
					ExistingValue: new("Homer"),
				},
			},
		}
		resolverDone := make(chan struct{})
		session := newTerminalSession(t, resolverDone)
		resolver := parameter.NewInteractiveResolver(t.Context(), session.terminal, session.terminal, nil, true)

		var got parameter.Changes
		var err error
		go func() {
			defer close(resolverDone)
			got, err = resolver.Resolve(toResolve)
		}()

		requirePromptContainsFragments(t, session, "● Current: Homer", "○ Custom: ", readyHint)
		session.SendKeys(t, downArrow+enter)
		<-resolverDone

		require.NoError(t, err)
		assert.Equal(t, parameter.Changes{"CHARACTER": nil}, got)
	})

	t.Run("shows details and references before accepting a value", func(t *testing.T) {
		toResolve := parameter.ProjectParameters{
			Parameters: []parameter.Parameter{
				{
					Name:        "CHARACTER",
					Description: "Who’s coming along?",
					Example:     "Milhouse",
					References: []parameter.Reference{
						{
							Path:       "springfield-roster",
							Expression: "${CHARACTER:-Bart}/${CHARACTER:-Lisa}",
						},
					},
				},
			},
		}
		resolverDone := make(chan struct{})
		session := newTerminalSession(t, resolverDone)
		resolver := parameter.NewInteractiveResolver(t.Context(), session.terminal, session.terminal, nil, true)

		var got parameter.Changes
		var err error
		go func() {
			defer close(resolverDone)
			got, err = resolver.Resolve(toResolve)
		}()

		requirePromptContainsFragments(
			t, session,
			"1/1 CHARACTER",
			"Who’s coming along?",
			`Example: "Milhouse"`,
			`springfield-roster: "${CHARACTER:-Bart}/${CHARACTER:-Lisa}"`,
			readyHint,
		)
		session.SendKeys(t, "Milhouse"+enter)
		<-resolverDone

		require.NoError(t, err)
		assert.Equal(t, parameter.Changes{"CHARACTER": new("Milhouse")}, got)
	})

	t.Run("rejects blank required input before accepting a value", func(t *testing.T) {
		toResolve := parameter.ProjectParameters{
			Parameters: []parameter.Parameter{
				{
					Name: "CHARACTER",
					References: []parameter.Reference{
						{Expression: "${CHARACTER:?required}"},
					},
				},
			},
		}
		resolverDone := make(chan struct{})
		session := newTerminalSession(t, resolverDone)
		resolver := parameter.NewInteractiveResolver(t.Context(), session.terminal, session.terminal, nil, true)

		var got parameter.Changes
		var err error
		go func() {
			defer close(resolverDone)
			got, err = resolver.Resolve(toResolve)
		}()

		requirePromptContainsFragments(t, session, "Enter a value to continue · Ctrl+C cancel")
		session.SendKeys(t, enter)
		requirePromptContainsFragments(t, session, "CHARACTER is required, enter a value to continue")
		session.SendKeys(t, "Ned Flanders")
		requirePromptContainsFragments(t, session, "   > Ned Flanders", readyHint)
		session.SendKeys(t, enter)
		<-resolverDone

		require.NoError(t, err)
		assert.Equal(t, parameter.Changes{"CHARACTER": new("Ned Flanders")}, got)
	})

	t.Run("accepts blank input when the nested requirement is for another parameter", func(t *testing.T) {
		toResolve := parameter.ProjectParameters{
			Parameters: []parameter.Parameter{
				{
					Name: "HANGOUT",
					References: []parameter.Reference{
						{Expression: "${HANGOUT:-Kwik-E-Mart}/${HANGOUT:-${CHARACTER:?required}}"},
					},
				},
			},
		}
		resolverDone := make(chan struct{})
		session := newTerminalSession(t, resolverDone)
		resolver := parameter.NewInteractiveResolver(t.Context(), session.terminal, session.terminal, nil, true)

		var got parameter.Changes
		var err error
		go func() {
			defer close(resolverDone)
			got, err = resolver.Resolve(toResolve)
		}()

		requirePromptContainsFragments(t, session, readyHint)
		session.SendKeys(t, enter)
		<-resolverDone

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("Current is first choice when Suggested is also available", func(t *testing.T) {
		toResolve := parameter.ProjectParameters{
			Parameters: []parameter.Parameter{
				{Name: "TOWN", ExistingValue: new("Shelbyville"), Suggested: new("Springfield")},
			},
		}
		resolverDone := make(chan struct{})
		session := newTerminalSession(t, resolverDone)
		resolver := parameter.NewInteractiveResolver(t.Context(), session.terminal, session.terminal, fact.FormatScalar(fact.NoTargetEvaluator), true)

		var got parameter.Changes
		var err error
		go func() {
			defer close(resolverDone)
			got, err = resolver.Resolve(toResolve)
		}()

		requirePromptContainsFragments(
			t, session,
			"● Current: Shelbyville",
			"○ Suggested: Springfield",
			"○ Custom: ",
			readyHint,
		)
		session.SendKeys(t, enter)
		<-resolverDone

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("expression feedback", func(t *testing.T) {
		for _, test := range []struct {
			name          string
			suggested     *string
			browserPicker *string
			evaluate      fact.ScalarEvaluator
			fragments     []string
			want          parameter.Changes
		}{
			{
				name:      "offers a resolved expression as Suggested",
				suggested: new("{{ target.cpu[0].name }}"),
				evaluate:  fact.FormatScalar(fact.NewReportEvaluator(&fact.TargetReport{CPU: []fact.CPU{{Name: "Cortex-A76"}}})),
				fragments: []string{"● Suggested: Cortex-A76", "○ Custom: "},
				want:      parameter.Changes{"MODEL": new("Cortex-A76")},
			},
			{
				name:      "source needs a target",
				suggested: new("{{ target.cpu[0].name }}"),
				evaluate:  fact.FormatScalar(fact.NoTargetEvaluator),
				fragments: []string{"Select a target to detect a value automatically."},
				want:      parameter.Changes{},
			},
			{
				name:          "browser picker needs a target",
				browserPicker: new("https://picker.example/{{ target.cpu[0].name }}"),
				evaluate:      fact.FormatScalar(fact.NoTargetEvaluator),
				fragments:     []string{"Select a target to use the browser picker.", "   > "},
				want:          parameter.Changes{},
			},
			{
				name:          "browser picker evaluation fails",
				browserPicker: new("https://picker.example/{{ target.cpu[0].name }}"),
				evaluate:      fact.FormatScalar(fact.NewReportEvaluator(&fact.TargetReport{})),
				fragments:     []string{"Browser picker unavailable:", "   > "},
				want:          parameter.Changes{},
			},
			{
				name:      "source evaluation fails",
				suggested: new("{{ target.cpu[0].name }}"),
				evaluate:  fact.FormatScalar(fact.NewReportEvaluator(&fact.TargetReport{})),
				fragments: []string{"Unable to detect a value from the target:"},
				want:      parameter.Changes{},
			},
		} {
			t.Run(test.name, func(t *testing.T) {
				toResolve := parameter.ProjectParameters{
					Parameters: []parameter.Parameter{
						{Name: "MODEL", Suggested: test.suggested, BrowserPicker: test.browserPicker},
					},
				}
				resolverDone := make(chan struct{})
				session := newTerminalSession(t, resolverDone)
				resolver := parameter.NewInteractiveResolver(t.Context(), session.terminal, session.terminal, test.evaluate, true)

				var got parameter.Changes
				var err error
				go func() {
					defer close(resolverDone)
					got, err = resolver.Resolve(toResolve)
				}()

				requirePromptContainsFragments(t, session, append(test.fragments, readyHint)...)
				session.SendKeys(t, enter)
				<-resolverDone

				require.NoError(t, err)
				assert.Equal(t, test.want, got)
			})
		}
	})
}

func requirePromptContainsFragments(t *testing.T, session *terminalSession, fragments ...string) {
	t.Helper()
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		output := session.CapturedOutput()
		for _, fragment := range fragments {
			assert.Contains(c, output, fragment)
		}
	}, terminalWaitTimeout, promptOutputPollInterval)
}

type terminalSession struct {
	terminal *os.File
	testEnd  *os.File
	mu       sync.Mutex
	output   strings.Builder
}

func newTerminalSession(t *testing.T, resolverDone <-chan struct{}) *terminalSession {
	t.Helper()
	t.Setenv("NO_COLOR", "1")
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
	// Input must also stay raw during cleanup so Ctrl+C is delivered as a key.
	_, err = readline.MakeRaw(int(terminal.Fd()))
	require.NoError(t, err)
	require.NoError(t, pty.Setsize(terminal, &pty.Winsize{Rows: 24, Cols: 80}))

	session := &terminalSession{terminal: terminal, testEnd: testEnd}
	readerDone = make(chan error, 1)
	go func() {
		_, err := io.Copy(session, testEnd)
		readerDone <- err
	}()
	t.Cleanup(func() {
		select {
		case <-resolverDone:
		default:
			// Cleanup when a test exits early: send Ctrl+C before closing the PTY,
			// since closing it alone may not interrupt a pending read on macOS.
			const ctrlC = "\x03"
			_, err := io.WriteString(testEnd, ctrlC)
			assert.NoError(t, err)
			select {
			case <-resolverDone:
			case <-time.After(terminalWaitTimeout):
				t.Error("resolver did not exit after Ctrl+C")
			}
		}
	})
	return session
}

func (s *terminalSession) Write(data []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.output.Write(data)
}

func (s *terminalSession) CapturedOutput() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.output.String()
}

func (s *terminalSession) SendKeys(t *testing.T, keys string) {
	t.Helper()
	_, err := io.WriteString(s.testEnd, keys)
	require.NoError(t, err)
}
