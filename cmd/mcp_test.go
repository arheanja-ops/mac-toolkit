package cmd

import (
	"testing"

	"github.com/arheanja-ops/mac-toolkit/internal/reporter"
)

func TestMCPImplementationFollowsBinaryVersion(t *testing.T) {
	old := reporter.ToolVersion
	reporter.ToolVersion = "9.9.9"
	t.Cleanup(func() { reporter.ToolVersion = old })

	impl := mcpImplementation()
	if impl.Name != "mac-toolkit" || impl.Version != "9.9.9" {
		t.Fatalf("got %s %s, want mac-toolkit 9.9.9", impl.Name, impl.Version)
	}
}
