// Package flagenv populates flags from environment variables.
package flagenv

import (
	"flag"
	"fmt"
	"os"
	"strings"
)

// EnvName returns the environment variable name for a flag: dots and dashes
// become underscores, prefix is prepended and the result is upper-cased.
// Example: EnvName("APP_", "redis-url") == "APP_REDIS_URL".
func EnvName(prefix, flagName string) string {
	name := strings.NewReplacer(".", "_", "-", "_").Replace(flagName)
	return strings.ToUpper(prefix + name)
}

// ParseSet sets every flag of set that was not given explicitly on the command
// line from its environment variable (see EnvName). Empty values are ignored.
func ParseSet(prefix string, set *flag.FlagSet) error {
	return ParseSetWithLookup(prefix, set, os.Getenv)
}

// ParseSetWithLookup is like ParseSet but resolves environment variable names
// via lookup instead of os.Getenv directly.
func ParseSetWithLookup(prefix string, set *flag.FlagSet, lookup func(string) string) error {
	explicit := map[string]bool{}
	set.Visit(func(f *flag.Flag) { explicit[f.Name] = true })

	var err error
	set.VisitAll(func(f *flag.Flag) {
		if err != nil || explicit[f.Name] {
			return
		}
		name := EnvName(prefix, f.Name)
		if val := lookup(name); val != "" {
			if ferr := f.Value.Set(val); ferr != nil {
				err = fmt.Errorf("flagenv: invalid value for %s (flag -%s): %w", name, f.Name, ferr)
			}
		}
	})
	return err
}
