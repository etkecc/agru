package installer

import (
	"strings"
	"time"
)

// runCloneArgs runs git clone via RunArgs with exponential-backoff retry on network failures.
func (i *Installer) runCloneArgs(args []string, attempt int) (string, error) {
	out, err := i.runner.RunArgs(args, "")
	if err == nil {
		return out, nil
	}

	if strings.Contains(out, "Couldn't connect to server") && attempt < RetriesMax {
		delay := RetryStepDelay * time.Duration(attempt)
		time.Sleep(delay)
		return i.runCloneArgs(args, attempt+1)
	}

	return out, err
}
