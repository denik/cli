package initplan

import "errors"

var (
	ErrVariableMissing   = errors.New("no variable binding")
	ErrLookupUnavailable = errors.New("lookup unavailable")
	ErrLookupCardinality = errors.New("lookup requires exactly one match")
)

// Sources holds the candidates for one declared variable after input validation.
type Sources[T any] struct {
	Flag, Env, File, Target, Base Binding[T]
}

type bindingKind uint8

const (
	absent bindingKind = iota
	value
	lookup
)

// The zero Binding is absent, including when T's zero value is a valid override.
type Binding[T any] struct {
	kind  bindingKind
	value T
	key   string
}

func Value[T any](v T) Binding[T] {
	return Binding[T]{kind: value, value: v}
}

func Lookup[T any](key string) Binding[T] {
	return Binding[T]{kind: lookup, key: key}
}
