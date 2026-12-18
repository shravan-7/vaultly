package cli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"slices"
	"strings"
	"syscall"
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

// forwarded are the signals vaultly run passes to its command. An
// interrupt from the terminal reaches the command directly (they share
// its process group), so it isn't sent twice; one sent to vaultly alone
// (kill -INT) is lost to that rule, which is the lesser evil. A stop
// (docker stop, systemd, timeout) or a hangup sent to vaultly is passed
// on, so the command isn't left running without it.
var forwarded = []os.Signal{syscall.SIGTERM, syscall.SIGHUP}

// execCommand runs argv with env, wired to this terminal, waits for it and
// returns its exit code; a command killed by a signal gives 128 plus the
// signal's number, as a shell reports it.
func execCommand(argv, env []string) (int, error) {
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return 0, err
	}
	// Not canceled with vaultly's context: the command decides when to stop.
	cmd := exec.CommandContext(context.WithoutCancel(context.Background()), path, argv[1:]...) //nolint:gosec // running the person's own command is the point
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	// Caught, not ignored: an ignored signal stays ignored across exec, so
	// the command couldn't be interrupted either.
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, append([]os.Signal{os.Interrupt}, forwarded...)...)
	defer signal.Stop(signals)
	if startErr := cmd.Start(); startErr != nil {
		return 0, startErr
	}
	done := make(chan struct{})
	defer close(done)
	go relay(cmd.Process, signals, done)
	var exitErr *exec.ExitError
	switch waitErr := cmd.Wait(); {
	case errors.As(waitErr, &exitErr):
		if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return 128 + int(status.Signal()), nil
		}
		return exitErr.ExitCode(), nil
	default:
		return 0, waitErr
	}
}

// relay passes forwarded signals to p until done.
func relay(p *os.Process, signals <-chan os.Signal, done <-chan struct{}) {
	for {
		select {
		case sig := <-signals:
			if slices.Contains(forwarded, sig) {
				_ = p.Signal(sig) //nolint:errcheck // it may have just exited
			}
		case <-done:
			return
		}
	}
}
