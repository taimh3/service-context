package sctx

import "fmt"

// GetAs returns the component registered under id as T. T is usually the
// exported component type (e.g. *redisc.Component) or an interface it
// implements.
func GetAs[T any](sc ServiceContext, id string) (T, error) {
	var zero T
	c, ok := sc.Get(id)
	if !ok {
		return zero, fmt.Errorf("sctx: component %q not found", id)
	}
	t, ok := c.(T)
	if !ok {
		return zero, fmt.Errorf("sctx: component %q is %T, not %T", id, c, zero)
	}
	return t, nil
}

// MustGetAs is like GetAs but panics on error. Use it while wiring the
// application, after Load.
func MustGetAs[T any](sc ServiceContext, id string) T {
	t, err := GetAs[T](sc, id)
	if err != nil {
		panic(err)
	}
	return t
}
