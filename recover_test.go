package callmeback

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestAPanicInBackgroundWorkIsLoggedWithItsStackAndStopped(t *testing.T) {
	var logs bytes.Buffer
	func() {
		defer Recover(slog.New(slog.NewTextHandler(&logs, nil)), "cleanup")
		panic("boom")
	}()
	if out := logs.String(); !strings.Contains(out, "work=cleanup") || !strings.Contains(out, "panic=boom") || !strings.Contains(out, "recover_test.go") {
		t.Errorf("log = %s", out)
	}
}
