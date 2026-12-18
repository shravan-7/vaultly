package cli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
)

// openBrowser opens url in the default browser, without waiting. url is
// the server's verification page, from the server the person chose.
func openBrowser(url string) error {
	if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") {
		return errors.New("not a web address")
	}
	var name string
	var args []string
	switch runtime.GOOS {
	case "darwin":
		name, args = "open", []string{url}
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", url}
	default:
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return errors.New("no display")
		}
		name, args = "xdg-open", []string{url}
	}
	// Started, not waited for: the browser outlives this command.
	return exec.CommandContext(context.Background(), name, args...).Start() //nolint:gosec // a fixed opener with an http(s) URL argument
}

// execCommand runs argv with env, wired to this terminal, and returns its
// exit code. An interrupt reaches the child from the terminal (they share
// its process group); vaultly lets it pass and waits, so the child decides
// when to stop and its exit code is passed on.
func execCommand(argv, env []string) (int, error) {
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return 0, err
	}
	// Not CommandContext: the child must not be killed by vaultly's own
	// interrupt handling.
	cmd := exec.CommandContext(context.WithoutCancel(context.Background()), path, argv[1:]...) //nolint:gosec // running the person's own command is the point
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	// Caught, not ignored: an ignored signal stays ignored across exec, so
	// the child couldn't be interrupted either. A caught one is reset to
	// the default in the child.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt)
	defer signal.Stop(signals)
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			select {
			case <-signals:
			case <-done:
				return
			}
		}
	}()
	if startErr := cmd.Start(); startErr != nil {
		return 0, startErr
	}
	var exitErr *exec.ExitError
	switch waitErr := cmd.Wait(); {
	case errors.As(waitErr, &exitErr):
		return exitErr.ExitCode(), nil
	default:
		return 0, waitErr
	}
}
