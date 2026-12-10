package browser_picker

import (
	"context"
	"errors"
	"fmt"
	"net/url"
)

// Pick starts a callback server, launches the browser, and returns the selected value.
// The picker receives topoCallback and topoProjectName as query parameters and
// submits its selection with GET <callback URL>?value=<URL-encoded selection>.
func Pick(ctx context.Context, address, projectName string) (string, error) {
	return pick(ctx, address, projectName, startLoopbackServer, openBrowser)
}

type callbackServer interface {
	CallbackURL() string
	WaitForValue(context.Context) (string, error)
	Close() error
}

type (
	serverStarter   func(context.Context) (callbackServer, error)
	browserLauncher func(context.Context, string) error
)

func pick(
	ctx context.Context,
	destination, projectName string,
	startServer serverStarter,
	launchBrowser browserLauncher,
) (value string, err error) {
	urlToOpen, err := url.Parse(destination)
	if err != nil {
		return "", err
	}
	if (urlToOpen.Scheme != "http" && urlToOpen.Scheme != "https") || urlToOpen.Hostname() == "" {
		return "", fmt.Errorf("picker URL must be an absolute HTTP(S) URL")
	}
	q, err := url.ParseQuery(urlToOpen.RawQuery)
	if err != nil {
		return "", err
	}

	server, err := startServer(ctx)
	if err != nil {
		return "", fmt.Errorf("start server: %w", err)
	}
	defer func() {
		if closeErr := server.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close callback server: %w", closeErr))
		}
	}()

	q.Set("topoCallback", server.CallbackURL())
	q.Set("topoProjectName", projectName)
	urlToOpen.RawQuery = q.Encode()

	ctx, cancel := context.WithCancelCause(ctx)

	go func() {
		err := launchBrowser(ctx, urlToOpen.String())
		if err != nil {
			cancel(err)
		}
	}()

	value, err = server.WaitForValue(ctx)
	if ctx.Err() != nil {
		return "", context.Cause(ctx)
	}
	return value, err
}
