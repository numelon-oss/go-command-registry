package commandregistry

import (
	"bytes"
	"context"
	"flag"
	"io"
	"slices"
	"testing"
)

func TestHelpSeparator(t *testing.T) {
	var output bytes.Buffer
	registry := New(Config[struct{}]{
		Program: "worker",
		Output:  func(struct{}) io.Writer { return &output },
	})
	var received []string
	registry.Register(&Command[struct{}]{
		Name: "run",
		Configure: func(flags *flag.FlagSet) Handler[struct{}] {
			flags.Bool("detach", false, "Detach")
			return func(_ context.Context, _ struct{}, args []string) error {
				received = args
				return nil
			}
		},
	})

	for _, option := range []string{"-h", "--help"} {
		output.Reset()
		received = nil
		args := []string{"run", "--detach", "--", "child", option}
		if registry.Execute(t.Context(), struct{}{}, args) != ResultSuccess || !slices.Equal(received, args[3:]) || output.Len() != 0 {
			t.Fatalf("expected literal child arguments, got %q and output %q", received, output.String())
		}
		received = nil
		if registry.Execute(t.Context(), struct{}{}, []string{"run", option, "--", "child"}) != ResultSuccess || received != nil || output.Len() == 0 {
			t.Fatalf("expected command help for %s before separator", option)
		}
	}
}
