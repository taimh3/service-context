package sctx

import (
	"flag"
	"fmt"
	"io"
	"reflect"

	"github.com/taimaifika/service-context/v2/flagenv"
)

type secretValue struct {
	p *string
}

func (v *secretValue) String() string { return "" }

func (v *secretValue) Set(s string) error {
	*v.p = s
	return nil
}

// SecretVar registers a string flag whose value is never printed as a default
// in usage text or OutEnv templates. Use it for secrets, passwords, and DSNs.
func SecretVar(fs *flag.FlagSet, p *string, name, value, usage string) {
	*p = value
	fs.Var(&secretValue{p: p}, name, usage)
}

func isZeroValue(f *flag.Flag, value string) bool {
	typ := reflect.TypeOf(f.Value)
	var z reflect.Value
	if typ.Kind() == reflect.Ptr {
		z = reflect.New(typ.Elem())
	} else {
		z = reflect.Zero(typ)
	}
	if value == z.Interface().(flag.Value).String() {
		return true
	}

	switch value {
	case "false", "", "0":
		return true
	}
	return false
}

func formatDefault(f *flag.Flag) string {
	if fmt.Sprintf("%T", f.Value) == "*flag.stringValue" {
		return fmt.Sprintf("%q", f.DefValue)
	}
	return f.DefValue
}

// writeSampleEnvs writes a commented .env template for every flag in fs.
func writeSampleEnvs(w io.Writer, fs *flag.FlagSet, envPrefix string) {
	fs.VisitAll(func(f *flag.Flag) {
		s := fmt.Sprintf("## %s (-%s)\n#%s=", f.Usage, f.Name, flagenv.EnvName(envPrefix, f.Name))
		if !isZeroValue(f, f.DefValue) {
			s += formatDefault(f)
		}
		_, _ = fmt.Fprint(w, s, "\n\n")
	})
}

// usageFunc prints flags together with their environment variable names.
func usageFunc(name string, fs *flag.FlagSet, envPrefix string) func() {
	return func() {
		out := fs.Output()
		_, _ = fmt.Fprintf(out, "Usage of %s:\n", name)

		fs.VisitAll(func(f *flag.Flag) {
			s := fmt.Sprintf("  -%s", f.Name)
			argName, usage := flag.UnquoteUsage(f)
			if len(argName) > 0 {
				s += " " + argName
			}
			if len(s) <= 4 {
				s += "\t"
			} else {
				s += "\n    \t"
			}
			s += usage
			if !isZeroValue(f, f.DefValue) {
				s += fmt.Sprintf(" (default %s)", formatDefault(f))
			}
			s += fmt.Sprintf(" [$%s]", flagenv.EnvName(envPrefix, f.Name))
			_, _ = fmt.Fprint(out, s, "\n")
		})
	}
}
