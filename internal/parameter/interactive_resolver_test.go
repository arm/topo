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
	"github.com/arm/topo/internal/output/term"
	"github.com/arm/topo/internal/parameter"
	"github.com/chzyer/readline"
	"github.com/creack/pty"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	terminalWaitTimeout      = 5 * time.Second
	promptOutputPollInterval = 10 * time.Millisecond
	readyHint                = "Press Enter to continue · Ctrl+C to cancel"
	enter                    = "\r"
	clearInput               = "\x15" // Ctrl+U
)

func TestNewInteractiveResolver(t *testing.T) {
	t.Run("prompts for parameters in order", func(t *testing.T) {
		input := parameter.ProjectParameters{
			Parameters: []parameter.Parameter{
				{
					Name:          "CHARACTER",
					ExistingValue: new("Bart"),
				},
				{Name: "HANGOUT"},
			},
		}
		session := startTerminalResolver(t, input, nil, false)

		requirePromptContainsFragments(t, session, "1/2 CHARACTER", "> Bart", readyHint)
		session.SendKeys(t, clearInput+"Lisa"+enter)
		requirePromptContainsFragments(t, session, "2/2 HANGOUT")
		session.SendKeys(t, "Kwik-E-Mart"+enter)
		got, err := session.WaitForResult(t)

		require.NoError(t, err)
		assert.Equal(t, parameter.Changes{"CHARACTER": new("Lisa"), "HANGOUT": new("Kwik-E-Mart")}, got)
	})

	t.Run("accepting the existing value leaves it unchanged", func(t *testing.T) {
		input := parameter.ProjectParameters{
			Parameters: []parameter.Parameter{
				{
					Name:          "CHARACTER",
					ExistingValue: new("Marge"),
				},
			},
		}
		session := startTerminalResolver(t, input, nil, false)

		requirePromptContainsFragments(t, session, "> Marge", readyHint)
		session.SendKeys(t, enter)
		got, err := session.WaitForResult(t)

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("accepting an existing empty value leaves it unchanged", func(t *testing.T) {
		input := parameter.ProjectParameters{
			Parameters: []parameter.Parameter{
				{
					Name:          "CHARACTER",
					ExistingValue: new(""),
				},
			},
		}
		session := startTerminalResolver(t, input, nil, false)

		requirePromptContainsFragments(t, session, readyHint)
		session.SendKeys(t, enter)
		got, err := session.WaitForResult(t)

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("clearing an existing nonempty value unsets it", func(t *testing.T) {
		input := parameter.ProjectParameters{
			Parameters: []parameter.Parameter{
				{
					Name:          "CHARACTER",
					ExistingValue: new("Homer"),
				},
			},
		}
		session := startTerminalResolver(t, input, nil, false)

		requirePromptContainsFragments(t, session, "> Homer", readyHint)
		session.SendKeys(t, clearInput+enter)
		got, err := session.WaitForResult(t)

		require.NoError(t, err)
		assert.Equal(t, parameter.Changes{"CHARACTER": nil}, got)
	})

	t.Run("shows details and references before accepting a value", func(t *testing.T) {
		input := parameter.ProjectParameters{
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
		session := startTerminalResolver(t, input, nil, false)

		requirePromptContainsFragments(t, session,
			"1/1 CHARACTER",
			"Who’s coming along?",
			`Example: "Milhouse"`,
			`springfield-roster: "${CHARACTER:-Bart}/${CHARACTER:-Lisa}"`,
			readyHint,
		)
		session.SendKeys(t, "Milhouse"+enter)
		got, err := session.WaitForResult(t)

		require.NoError(t, err)
		assert.Equal(t, parameter.Changes{"CHARACTER": new("Milhouse")}, got)
	})

	t.Run("rejects blank required input before accepting a value", func(t *testing.T) {
		input := parameter.ProjectParameters{
			Parameters: []parameter.Parameter{
				{
					Name: "CHARACTER",
					References: []parameter.Reference{
						{Expression: "${CHARACTER:?required}"},
					},
				},
			},
		}
		session := startTerminalResolver(t, input, nil, false)

		requirePromptContainsFragments(t, session, "Enter a value to continue · Ctrl+C to cancel")
		session.SendKeys(t, enter)
		requirePromptContainsFragments(t, session, "CHARACTER is required, enter a value to continue")
		session.SendKeys(t, "Ned Flanders")
		requirePromptContainsFragments(t, session, "> Ned Flanders", readyHint)
		session.SendKeys(t, enter)
		got, err := session.WaitForResult(t)

		require.NoError(t, err)
		assert.Equal(t, parameter.Changes{"CHARACTER": new("Ned Flanders")}, got)
	})

	t.Run("accepts blank input when the nested requirement is for another parameter", func(t *testing.T) {
		input := parameter.ProjectParameters{
			Parameters: []parameter.Parameter{
				{
					Name: "HANGOUT",
					References: []parameter.Reference{
						{Expression: "${HANGOUT:-Kwik-E-Mart}/${HANGOUT:-${CHARACTER:?required}}"},
					},
				},
			},
		}
		session := startTerminalResolver(t, input, nil, false)

		requirePromptContainsFragments(t, session, readyHint)
		session.SendKeys(t, enter)
		got, err := session.WaitForResult(t)

		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("prefills the detected value when no value exists", func(t *testing.T) {
		input := parameter.ProjectParameters{
			Parameters: []parameter.Parameter{
				{
					Name:   "TOWN",
					Source: new("Springfield"),
				},
			},
		}
		session := startTerminalResolver(t, input, nil, true)

		requirePromptContainsFragments(t, session,
			"Detected on target: Springfield",
			"> Springfield",
			readyHint,
		)
		session.SendKeys(t, enter)
		got, err := session.WaitForResult(t)

		require.NoError(t, err)
		assert.Equal(t, parameter.Changes{"TOWN": new("Springfield")}, got)
	})

	t.Run("restoring the initial value with Ctrl+R", func(t *testing.T) {
		const restoreHint = "Ctrl+R to restore initial value · Ctrl+C to cancel"

		t.Run("restores the configured value", func(t *testing.T) {
			input := parameter.ProjectParameters{
				Parameters: []parameter.Parameter{
					{
						Name:          "TOWN",
						ExistingValue: new("Shelbyville"),
					},
				},
			}
			session := startTerminalResolver(t, input, nil, false)

			requirePromptContainsFragments(t, session, readyHint)
			session.SendKeys(t, clearInput+"edited")
			requirePromptContainsFragments(t, session, restoreHint)
			session.SendKeys(t, string(term.CtrlR)+" Heights"+enter)
			got, err := session.WaitForResult(t)

			require.NoError(t, err)
			assert.Equal(t, parameter.Changes{"TOWN": new("Shelbyville Heights")}, got)
		})

		t.Run("restores the detected value when none is configured", func(t *testing.T) {
			input := parameter.ProjectParameters{
				Parameters: []parameter.Parameter{
					{
						Name:   "TOWN",
						Source: new("Springfield"),
					},
				},
			}
			session := startTerminalResolver(t, input, nil, true)

			requirePromptContainsFragments(t, session, "Detected on target: Springfield", readyHint)
			session.SendKeys(t, clearInput+"edited")
			requirePromptContainsFragments(t, session, restoreHint)
			session.SendKeys(t, string(term.CtrlR)+" Heights"+enter)
			got, err := session.WaitForResult(t)

			require.NoError(t, err)
			assert.Equal(t, parameter.Changes{"TOWN": new("Springfield Heights")}, got)
		})

		t.Run("restores the configured value over the detected alternative", func(t *testing.T) {
			input := parameter.ProjectParameters{
				Parameters: []parameter.Parameter{
					{
						Name:          "TOWN",
						ExistingValue: new("Shelbyville"),
						Source:        new("Springfield"),
					},
				},
			}
			session := startTerminalResolver(t, input, nil, true)

			requirePromptContainsFragments(t, session, "Detected on target: Springfield", readyHint)
			session.SendKeys(t, clearInput+"edited")
			requirePromptContainsFragments(t, session, restoreHint)
			session.SendKeys(t, string(term.CtrlR)+" Heights"+enter)
			got, err := session.WaitForResult(t)

			require.NoError(t, err)
			assert.Equal(t, parameter.Changes{"TOWN": new("Shelbyville Heights")}, got)
		})

		t.Run("restores a configured empty value", func(t *testing.T) {
			input := parameter.ProjectParameters{
				Parameters: []parameter.Parameter{
					{
						Name:          "TOWN",
						ExistingValue: new(""),
					},
				},
			}
			session := startTerminalResolver(t, input, nil, false)

			requirePromptContainsFragments(t, session, readyHint)
			session.SendKeys(t, "edited")
			requirePromptContainsFragments(t, session, restoreHint)
			session.SendKeys(t, string(term.CtrlR)+"Heights"+enter)
			got, err := session.WaitForResult(t)

			require.NoError(t, err)
			assert.Equal(t, parameter.Changes{"TOWN": new("Heights")}, got)
		})
	})

	t.Run("accepts an empty detected value for a presence-only requirement", func(t *testing.T) {
		input := parameter.ProjectParameters{
			Parameters: []parameter.Parameter{
				{
					Name:   "CATCHPHRASE",
					Source: new(""),
					References: []parameter.Reference{
						{Expression: "${CATCHPHRASE?required}"},
					},
				},
			},
		}
		session := startTerminalResolver(t, input, nil, true)

		requirePromptContainsFragments(t, session, readyHint)
		session.SendKeys(t, enter)
		got, err := session.WaitForResult(t)

		require.NoError(t, err)
		assert.Equal(t, parameter.Changes{"CATCHPHRASE": new("")}, got)
	})

	t.Run("browser picker", func(t *testing.T) {
		for _, test := range []struct {
			name string
			url  string
			hint string
		}{
			{
				name: "offers Ctrl+O for a browser picker",
				url:  "https://picker.example/snacks",
				hint: "Press Enter to continue · Ctrl+O to choose in browser · Ctrl+C to cancel",
			},
			{
				name: "omits Ctrl+O when the URL can't be evaluated without a target",
				url:  "https://picker.example/snacks?memory={{ target.memory.total_kib }}",
				hint: readyHint,
			},
		} {
			t.Run(test.name, func(t *testing.T) {
				input := parameter.ProjectParameters{
					Parameters: []parameter.Parameter{
						{
							Name:          "SNACK",
							BrowserPicker: &test.url,
						},
					},
				}
				session := startTerminalResolver(t, input, fact.FormatScalar(fact.NoTargetEvaluator), true)

				requirePromptContainsFragments(t, session, test.hint)
				session.SendKeys(t, "Pink frosted donut"+enter)
				got, err := session.WaitForResult(t)

				require.NoError(t, err)
				assert.Equal(t, parameter.Changes{"SNACK": new("Pink frosted donut")}, got)
			})
		}
	})

	t.Run("expression feedback", func(t *testing.T) {
		for _, test := range []struct {
			name     string
			source   *string
			picker   *string
			evaluate fact.ScalarEvaluator
			message  string
		}{
			{
				name:     "source needs a target",
				source:   new("{{ target.cpu[0].name }}"),
				evaluate: fact.FormatScalar(fact.NoTargetEvaluator),
				message:  "Select a target to detect a value automatically.",
			},
			{
				name:     "browser picker needs a target",
				picker:   new("https://picker.example/?ram={{ target.memory.total_kib }}"),
				evaluate: fact.FormatScalar(fact.NoTargetEvaluator),
				message:  "Select a target to use the browser picker.",
			},
			{
				name:     "source and browser picker both need a target",
				source:   new("{{ target.cpu[0].name }}"),
				picker:   new("https://picker.example/?ram={{ target.memory.total_kib }}"),
				evaluate: fact.FormatScalar(fact.NoTargetEvaluator),
				message:  "Select a target to detect a value automatically or use the browser picker.",
			},
			{
				name:     "source evaluation fails",
				source:   new("{{ target.cpu[0].name }}"),
				evaluate: fact.FormatScalar(fact.NewReportEvaluator(&fact.TargetReport{})),
				message:  "Unable to detect a value from the target:",
			},
			{
				name:     "browser picker evaluation fails",
				picker:   new("https://picker.example/?ram={{ target.memory.typo }}"),
				evaluate: fact.FormatScalar(fact.NewReportEvaluator(&fact.TargetReport{})),
				message:  "Browser picker unavailable:",
			},
		} {
			t.Run(test.name, func(t *testing.T) {
				toResolve := parameter.ProjectParameters{
					Parameters: []parameter.Parameter{
						{Name: "MODEL", Source: test.source, BrowserPicker: test.picker},
					},
				}
				session := startTerminalResolver(t, toResolve, test.evaluate, true)

				requirePromptContainsFragments(t, session, test.message, readyHint)
				session.SendKeys(t, enter)
				got, err := session.WaitForResult(t)

				require.NoError(t, err)
				assert.Empty(t, got)
			})
		}
	})
}

func requirePromptContainsFragments(t *testing.T, session *terminalResolverSession, fragments ...string) {
	t.Helper()
	require.EventuallyWithT(t, func(c *assert.CollectT) {
		output := session.CapturedOutput()
		for _, fragment := range fragments {
			assert.Contains(c, output, fragment)
		}
	}, terminalWaitTimeout, promptOutputPollInterval)
}

type terminalResolverSession struct {
	testEnd *os.File
	mu      sync.Mutex
	output  strings.Builder
	done    chan struct{}
	values  parameter.Changes
	err     error
}

func startTerminalResolver(
	t *testing.T, input parameter.ProjectParameters, evaluate fact.ScalarEvaluator, experimental bool,
) *terminalResolverSession {
	t.Helper()
	t.Setenv("NO_COLOR", "1")
	testEnd, resolverEnd, err := pty.Open()
	require.NoError(t, err)
	var readerDone chan error
	t.Cleanup(func() {
		assert.NoError(t, resolverEnd.Close())
		assert.NoError(t, testEnd.Close())
		if readerDone != nil {
			if err := <-readerDone; !errors.Is(err, syscall.EIO) && !errors.Is(err, os.ErrClosed) {
				assert.NoError(t, err)
			}
		}
	})
	// Input must also stay raw during cleanup so Ctrl+C is delivered as a key.
	_, err = readline.MakeRaw(int(resolverEnd.Fd()))
	require.NoError(t, err)
	require.NoError(t, pty.Setsize(resolverEnd, &pty.Winsize{Rows: 24, Cols: 80}))

	session := &terminalResolverSession{testEnd: testEnd, done: make(chan struct{})}
	readerDone = make(chan error, 1)
	go func() {
		_, err := io.Copy(session, testEnd)
		readerDone <- err
	}()
	resolver := parameter.NewInteractiveResolver(t.Context(), resolverEnd, resolverEnd, evaluate, experimental)
	go func() {
		defer close(session.done)
		session.values, session.err = resolver.Resolve(input)
	}()
	t.Cleanup(func() {
		select {
		case <-session.done:
		default:
			// Closing a PTY alone may not interrupt a pending read on macOS.
			const ctrlC = "\x03"
			_, err := io.WriteString(testEnd, ctrlC)
			assert.NoError(t, err)
			select {
			case <-session.done:
			case <-time.After(terminalWaitTimeout):
				t.Error("resolver did not exit after Ctrl+C")
			}
		}
	})
	return session
}

func (s *terminalResolverSession) Write(data []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.output.Write(data)
}

func (s *terminalResolverSession) CapturedOutput() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.output.String()
}

func (s *terminalResolverSession) SendKeys(t *testing.T, keys string) {
	t.Helper()
	_, err := io.WriteString(s.testEnd, keys)
	require.NoError(t, err)
}

func (s *terminalResolverSession) WaitForResult(t *testing.T) (parameter.Changes, error) {
	t.Helper()
	select {
	case <-s.done:
		return s.values, s.err
	case <-time.After(terminalWaitTimeout):
		t.Fatalf("resolver did not finish; output: %q", s.CapturedOutput())
		return nil, nil
	}
}
