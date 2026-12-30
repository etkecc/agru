package installer

import (
	"errors"
	"testing"
)

func cloneArgs(repo string) []string {
	return []string{"git", "clone", "-q", "--depth", "1", "-b", "v1.0.0", "--", repo, "/tmp/dir"}
}

func TestRunCloneArgsSuccess(t *testing.T) {
	fr := newFakeRunner()
	fr.outputs["git clone"] = ""

	inst := &Installer{runner: fr}
	_, err := inst.runCloneArgs(cloneArgs("https://github.com/org/role"), 0)
	if err != nil {
		t.Errorf("runCloneArgs() unexpected error = %v", err)
	}
	if !fr.called("git clone") {
		t.Error("runCloneArgs() should have called git clone")
	}
}

func TestRunCloneArgsRetryOnNetworkError(t *testing.T) {
	callCount := 0
	inst := &Installer{runner: &callbackRunner{
		fn: func(_, _ string) (string, error) {
			callCount++
			if callCount == 1 {
				return "Couldn't connect to server", errors.New("exit status 128")
			}
			return "", nil
		},
	}}

	_, err := inst.runCloneArgs(cloneArgs("https://example.com/role"), 0)
	if err != nil {
		t.Errorf("runCloneArgs() should succeed after retry, got error = %v", err)
	}
	if callCount != 2 {
		t.Errorf("runCloneArgs() call count = %d, want 2 (1 failure + 1 retry)", callCount)
	}
}

func TestRunCloneArgsMaxRetries(t *testing.T) {
	callCount := 0
	inst := &Installer{runner: &callbackRunner{
		fn: func(_, _ string) (string, error) {
			callCount++
			return "Couldn't connect to server", errors.New("exit status 128")
		},
	}}

	_, err := inst.runCloneArgs(cloneArgs("https://example.com/role"), 0)
	if err == nil {
		t.Error("runCloneArgs() should return error when max retries exceeded")
	}
	// initial call + RetriesMax retries
	if callCount != RetriesMax+1 {
		t.Errorf("runCloneArgs() call count = %d, want %d (1 initial + %d retries)", callCount, RetriesMax+1, RetriesMax)
	}
}

func TestRunCloneArgsNoRetryOnOtherError(t *testing.T) {
	callCount := 0
	inst := &Installer{runner: &callbackRunner{
		fn: func(_, _ string) (string, error) {
			callCount++
			return "some other error", errors.New("exit status 128")
		},
	}}

	_, err := inst.runCloneArgs(cloneArgs("https://example.com/role"), 0)
	if err == nil {
		t.Error("runCloneArgs() should return error for non-network failures")
	}
	if callCount != 1 {
		t.Errorf("runCloneArgs() should not retry non-network errors, call count = %d, want 1", callCount)
	}
}
