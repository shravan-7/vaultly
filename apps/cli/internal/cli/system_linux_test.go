package cli

import (
	"os"
	"syscall"
	"testing"
	"time"
)

// The command vaultly run starts must still be interruptible: SIGINT
// (bit 2 of SigIgn) must not be ignored in it.
func TestRunLeavesInterruptsToTheCommand(t *testing.T) {
	script := `mask=$(sed -n 's/^SigIgn:[[:space:]]*//p' /proc/self/status); [ $(( 0x$mask & 2 )) -eq 0 ]`
	code, err := execCommand([]string{"sh", "-c", script}, []string{"PATH=/usr/bin:/bin"})
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 {
		t.Fatal("SIGINT is ignored in the command vaultly run starts")
	}
	code, err = execCommand([]string{"sh", "-c", "exit 4"}, nil)
	if err != nil || code != 4 {
		t.Fatalf("exit code = %d, %v; want 4", code, err)
	}
}

func TestRunPassesSignalsAndReportsThem(t *testing.T) {
	// The command stops itself with SIGTERM: a shell would report 143.
	code, err := execCommand([]string{"sh", "-c", "kill -TERM $$"}, []string{"PATH=/usr/bin:/bin"})
	if err != nil || code != 143 {
		t.Fatalf("exit code = %d, %v; want 143", code, err)
	}
}

func TestRunForwardsATermSentToVaultly(t *testing.T) {
	type result struct {
		code int
		err  error
	}
	res := make(chan result, 1)
	go func() {
		code, err := execCommand([]string{"sh", "-c", `trap 'exit 7' TERM; sleep 5 & wait`}, []string{"PATH=/usr/bin:/bin"})
		res <- result{code, err}
	}()
	time.Sleep(300 * time.Millisecond) // let the command start and set its trap
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case r := <-res:
		if r.err != nil || r.code != 7 {
			t.Fatalf("exit code = %d, %v; want 7 from the command's TERM trap", r.code, r.err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("the TERM sent to vaultly never reached the command")
	}
}
