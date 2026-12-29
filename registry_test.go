package commandregistry

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"io"
	"strings"
	"testing"
)

type testEnvironment struct {
	output      *bytes.Buffer
	errors      []error
	interactive bool
}

func newTestRegistry() *Registry[*testEnvironment] {
	return New(Config[*testEnvironment]{
		Program:       "example",
		RootArguments: "[--json] <command> [arguments]",
		GlobalOptions: []Option{
			{Usage: "--json", Description: "Write JSON"},
			{Usage: "--help, -h", Description: "Show command help"},
		},
		Output: func(env *testEnvironment) io.Writer {
			return env.output
		},
		ReportError: func(env *testEnvironment, err error) {
			env.errors = append(env.errors, err)
		},
	})
}

func TestNestedHelpIsDeterministic(t *testing.T) {
	env := &testEnvironment{output: &bytes.Buffer{}}
	registry := newTestRegistry()
	parent := &Command[*testEnvironment]{Name: "resource", Description: "Manage resources"}
	parent.Add(
		&Command[*testEnvironment]{Name: "show", Description: "Show a resource"},
		&Command[*testEnvironment]{Name: "create", Description: "Create a resource"},
	)
	registry.Register(parent)

	result := registry.Execute(context.Background(), env, []string{"help", "resource"})

	if result != ResultSuccess {
		t.Fatalf("expected success, got %d", result)
	}
	help := env.output.String()
	if !strings.Contains(help, "example resource") {
		t.Fatalf("missing nested usage:\n%s", help)
	}
	if strings.Index(help, "create") > strings.Index(help, "show") {
		t.Fatalf("commands are not sorted:\n%s", help)
	}
}

func TestHelpPrintsEveryExample(t *testing.T) {
	env := &testEnvironment{output: &bytes.Buffer{}}
	registry := newTestRegistry()
	registry.Register(&Command[*testEnvironment]{
		Name:     "run",
		Examples: []string{"example run first", "example run second"},
	})

	result := registry.Execute(context.Background(), env, []string{"help", "run"})

	if result != ResultSuccess {
		t.Fatalf("expected success, got %d", result)
	}
	help := env.output.String()
	if !strings.Contains(help, "Examples:\n") ||
		!strings.Contains(help, "  example run first\n") ||
		!strings.Contains(help, "  example run second\n") {
		t.Fatalf("missing examples:\n%s", help)
	}
}

func TestFlagsAreFreshForEveryExecution(t *testing.T) {
	env := &testEnvironment{output: &bytes.Buffer{}}
	registry := newTestRegistry()
	values := make([]string, 0, 2)
	registry.Register(&Command[*testEnvironment]{
		Name: "run",
		Configure: func(flags *flag.FlagSet) Handler[*testEnvironment] {
			value := flags.String("value", "default", "Value")

			return func(_ context.Context, _ *testEnvironment, _ []string) error {
				values = append(values, *value)
				return nil
			}
		},
	})

	registry.Execute(context.Background(), env, []string{"run", "--value", "first"})
	registry.Execute(context.Background(), env, []string{"run"})

	if len(values) != 2 || values[0] != "first" || values[1] != "default" {
		t.Fatalf("unexpected values: %#v", values)
	}
}

func TestUnavailableCommandIsHiddenAndRejected(t *testing.T) {
	env := &testEnvironment{output: &bytes.Buffer{}}
	registry := newTestRegistry()
	registry.Register(&Command[*testEnvironment]{
		Name:        "interactive",
		Description: "Interactive only",
		Available: func(env *testEnvironment) bool {
			return env.interactive
		},
	})

	registry.Execute(context.Background(), env, nil)
	if strings.Contains(env.output.String(), "interactive") {
		t.Fatalf("unavailable command appeared in help:\n%s", env.output.String())
	}

	env.output.Reset()
	result := registry.Execute(context.Background(), env, []string{"interactive"})
	if result != ResultUsage || len(env.errors) != 1 {
		t.Fatalf("expected one usage error, got result %d and %d errors", result, len(env.errors))
	}
}

func TestCustomErrorClassification(t *testing.T) {
	stop := errors.New("stop")
	env := &testEnvironment{output: &bytes.Buffer{}}
	registry := New(Config[*testEnvironment]{
		Program: "example",
		Output: func(env *testEnvironment) io.Writer {
			return env.output
		},
		ClassifyError: func(err error) Result {
			if errors.Is(err, stop) {
				return Result(-1)
			}
			return ResultFailure
		},
	})
	registry.Register(&Command[*testEnvironment]{
		Name: "stop",
		Configure: Simple(func(_ context.Context, _ *testEnvironment, _ []string) error {
			return stop
		}),
	})

	if result := registry.Execute(context.Background(), env, []string{"stop"}); result != Result(-1) {
		t.Fatalf("expected custom result, got %d", result)
	}
}

func TestUsageErrorsAreReportedWithCommandHelp(t *testing.T) {
	env := &testEnvironment{output: &bytes.Buffer{}}
	registry := newTestRegistry()
	registry.Register(&Command[*testEnvironment]{
		Name: "run",
		Configure: Simple(func(_ context.Context, _ *testEnvironment, _ []string) error {
			return UsageErrorf("invalid input")
		}),
	})

	result := registry.Execute(context.Background(), env, []string{"run"})

	if result != ResultUsage || len(env.errors) != 1 || env.errors[0].Error() != "invalid input" {
		t.Fatalf("unexpected result %d or errors %#v", result, env.errors)
	}
	if !strings.Contains(env.output.String(), "example run") {
		t.Fatalf("missing command help:\n%s", env.output.String())
	}
}
