package cli

import "testing"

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
