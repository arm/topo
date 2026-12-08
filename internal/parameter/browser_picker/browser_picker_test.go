package browser_picker

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPick(t *testing.T) {
	t.Run("returns the value selected in the browser", func(t *testing.T) {
		wantSelectedValue := "homer"
		launchBrowser := func(ctx context.Context, urlToOpen string) error {
			u, err := url.Parse(urlToOpen)
			if err != nil {
				return err
			}
			callbackURL := u.Query().Get("topoCallback") + "?value=" + wantSelectedValue
			return httpGET(ctx, callbackURL)
		}

		got, err := pick(t.Context(), "https://foo-bar", "model-demo", startFakeServer, launchBrowser)

		require.NoError(t, err)
		assert.Equal(t, wantSelectedValue, got)
	})

	t.Run("completes the browser response", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		browserResult := make(chan error, 1)
		launchBrowser := func(ctx context.Context, urlToOpen string) (err error) {
			defer func() { browserResult <- err }()
			u, err := url.Parse(urlToOpen)
			if err != nil {
				return err
			}
			return httpGET(ctx, u.Query().Get("topoCallback")+"?value=homer")
		}

		_, err := pick(ctx, "https://example.com", "model-demo", startLoopbackServer, launchBrowser)

		require.NoError(t, err)
		select {
		case err := <-browserResult:
			assert.NoError(t, err)
		case <-ctx.Done():
			t.Fatal("browser callback did not complete")
		}
	})

	t.Run("adds the Topo project name while preserving picker filters", func(t *testing.T) {
		destination := "https://picker.example/models?format=gguf&topoProjectName=stale"
		projectName := "Model demo & chat"
		stop := errors.New("stop after checking the browser URL")
		launchBrowser := func(ctx context.Context, urlToOpen string) error {
			u, err := url.Parse(urlToOpen)
			if err != nil {
				return err
			}
			q := u.Query()
			assert.Equal(t, "gguf", q.Get("format"))
			assert.Equal(t, []string{"Model demo & chat"}, q["topoProjectName"])
			return stop
		}

		_, err := pick(t.Context(), destination, projectName, startFakeServer, launchBrowser)

		assert.ErrorIs(t, err, stop)
	})

	t.Run("reports browser launch failures", func(t *testing.T) {
		wantErr := errors.New("I don't care about your callbacks")
		errLaunchBrowser := func(ctx context.Context, urlToOpen string) error {
			return wantErr
		}

		_, err := pick(t.Context(), "https://example.com", "model-demo", startFakeServer, errLaunchBrowser)

		assert.ErrorIs(t, err, wantErr)
	})

	t.Run("rejects invalid picker URLs before starting a callback server", func(t *testing.T) {
		for _, address := range []string{"file:///models", "/models", "https:///models"} {
			t.Run(address, func(t *testing.T) {
				startServer := func(context.Context) (callbackServer, error) {
					t.Error("callback server should not start for an invalid picker URL")
					return nil, errors.New("unexpected callback server start")
				}
				launchBrowser := func(context.Context, string) error { return nil }

				_, err := pick(t.Context(), address, "model-demo", startServer, launchBrowser)

				assert.ErrorContains(t, err, "picker URL must be an absolute HTTP(S) URL")
			})
		}
	})

	t.Run("rejects a malformed query instead of dropping the invalid filter", func(t *testing.T) {
		address := "https://picker.example/models?format=gguf&filter=%ZZ"
		noopLaunchBrowser := func(ctx context.Context, urlToOpen string) error {
			return nil
		}

		_, err := pick(t.Context(), address, "model-demo", startFakeServer, noopLaunchBrowser)

		assert.ErrorContains(t, err, "%ZZ")
	})

	t.Run("preserves both callback server wait and close errors", func(t *testing.T) {
		waitErr := errors.New("callback server stopped")
		closeErr := errors.New("callback server failed to close")
		startServer := func(context.Context) (callbackServer, error) {
			return failingCallbackServer{waitErr: waitErr, closeErr: closeErr}, nil
		}
		launchBrowser := func(context.Context, string) error { return nil }

		_, err := pick(t.Context(), "https://example.com", "model-demo", startServer, launchBrowser)

		assert.ErrorIs(t, err, waitErr)
		assert.ErrorIs(t, err, closeErr)
	})
}

type fakeServer struct {
	server *httptest.Server
	values chan string
}

func startFakeServer(ctx context.Context) (callbackServer, error) {
	values := make(chan string, 1)
	f := &fakeServer{values: values}
	handler := func(w http.ResponseWriter, r *http.Request) {
		values <- r.URL.Query().Get("value")
	}
	f.server = httptest.NewServer(http.HandlerFunc(handler))
	return f, nil
}

func (f *fakeServer) CallbackURL() string { return f.server.URL }

func (f *fakeServer) Close() error {
	if f.server != nil {
		f.server.Close()
	}
	return nil
}

func (f *fakeServer) WaitForValue(ctx context.Context) (string, error) {
	select {
	case value := <-f.values:
		return value, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

type failingCallbackServer struct {
	waitErr  error
	closeErr error
}

func (s failingCallbackServer) CallbackURL() string { return "http://127.0.0.1/callback" }
func (s failingCallbackServer) Close() error        { return s.closeErr }
func (s failingCallbackServer) WaitForValue(context.Context) (string, error) {
	return "", s.waitErr
}
