package browser_picker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStartCallbackServer(t *testing.T) {
	t.Run("accepts only one selection", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		server, err := startLoopbackServer(ctx)
		require.NoError(t, err)
		t.Cleanup(func() { assert.NoError(t, server.Close()) })
		wantValue := "owner/repo"
		err = httpGET(ctx, server.CallbackURL()+"?value="+url.QueryEscape(wantValue))
		require.NoError(t, err)

		got, err := server.WaitForValue(ctx)

		require.NoError(t, err)
		assert.Equal(t, wantValue, got)
		err = httpGET(ctx, server.CallbackURL()+"?value=another")
		assert.ErrorIs(t, err, httpErr(http.StatusConflict))
	})

	t.Run("rejects invalid callbacks", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		server, err := startLoopbackServer(ctx)
		require.NoError(t, err)
		t.Cleanup(func() { assert.NoError(t, server.Close()) })

		err = httpGET(ctx, server.CallbackURL()+"/wrong?value=ignore")
		require.ErrorIs(t, err, httpErr(http.StatusNotFound))
		err = httpGET(ctx, server.CallbackURL()+"?value=%ZZ")
		require.ErrorIs(t, err, httpErr(http.StatusBadRequest))
	})

	t.Run("stops waiting when canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		server, err := startLoopbackServer(ctx)
		require.NoError(t, err)
		t.Cleanup(func() { assert.NoError(t, server.Close()) })
		cancel()

		_, err = server.WaitForValue(ctx)

		assert.ErrorIs(t, err, context.Canceled)
	})
}

type httpErr int

func (status httpErr) Error() string {
	return fmt.Sprintf("GET returned HTTP %d", status)
}

func httpGET(ctx context.Context, address string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	_, readErr := io.Copy(io.Discard, response.Body)
	if err := errors.Join(readErr, response.Body.Close()); err != nil {
		return err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return httpErr(response.StatusCode)
	}
	return nil
}
