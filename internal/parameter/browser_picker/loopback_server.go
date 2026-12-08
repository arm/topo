package browser_picker

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sync/atomic"
	"time"
)

type loopbackServer struct {
	address  string
	server   *http.Server
	values   <-chan string
	serveErr <-chan error
}

func startLoopbackServer(ctx context.Context) (callbackServer, error) {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen for browser callback: %w", err)
	}

	// The unguessable path prevents unrelated local requests from selecting a value.
	path := "/callback/" + rand.Text()
	values := make(chan string, 1)
	server := &http.Server{
		Handler: callbackHandler(path, values),
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()
	return &loopbackServer{
		address:  "http://" + listener.Addr().String() + path,
		server:   server,
		values:   values,
		serveErr: serveErr,
	}, nil
}

func (s *loopbackServer) CallbackURL() string {
	return s.address
}

func (s *loopbackServer) WaitForValue(ctx context.Context) (string, error) {
	select {
	case value := <-s.values:
		return value, nil
	case err := <-s.serveErr:
		return "", fmt.Errorf("serve browser callback: %w", err)
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (s *loopbackServer) Close() error {
	// The selection can reach the terminal before net/http flushes the browser response.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	err := s.server.Shutdown(ctx)
	if errors.Is(err, context.DeadlineExceeded) {
		return s.server.Close()
	}
	return err
}

func callbackHandler(path string, values chan<- string) http.HandlerFunc {
	var selected atomic.Bool
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "Use GET for the callback.", http.StatusMethodNotAllowed)
			return
		}
		query, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			http.Error(w, "Invalid callback query.", http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if !selected.CompareAndSwap(false, true) {
			http.Error(w, "Selection already returned.", http.StatusConflict)
			return
		}
		_, _ = w.Write([]byte("Selection returned. Continue in your terminal.\n"))
		values <- query.Get("value")
	}
}
