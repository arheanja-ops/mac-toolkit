package chat

import (
	"errors"
	"os"
	"testing"

	"github.com/arheanja-ops/mac-toolkit/internal/reporter"
)

// TestMain disables the system opener: no chat test may open a file.
func TestMain(m *testing.M) {
	reporter.OpenFn = func(string) error { return errors.New("opener disabled in tests") }
	os.Exit(m.Run())
}
