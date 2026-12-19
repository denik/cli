// Package initplan evaluates the generated DAB policy on immutable input snapshots.
// It has no workspace client, environment access or mutator callbacks.
package initplan

import (
	"fmt"
	"strings"

	"github.com/databricks/cli/libs/dyn"
	"github.com/databricks/cli/libs/dyn/dynvar"
)

// InvalidValue is absence. A supplied null is an error, never a fallback.
type expression func(dyn.Value) (dyn.Value, error)

func constant(value dyn.Value) expression {
	return func(dyn.Value) (dyn.Value, error) { return value, nil }
}

func readField(kind dyn.Kind, fields ...string) expression {
	return func(v dyn.Value) (dyn.Value, error) {
		for _, name := range fields {
			if v.Kind() != dyn.KindMap {
				return dyn.InvalidValue, fmt.Errorf("cannot read %s through %s", strings.Join(fields, "."), v.Kind())
			}
			v = v.Get(name)
			if !v.IsValid() {
				return v, nil
			}
		}
		if v.Kind() != kind {
			return dyn.InvalidValue, fmt.Errorf("%s: expected %s, got %s", strings.Join(fields, "."), kind, v.Kind())
		}
		return v, nil
	}
}

func orElse(first, second expression) expression {
	return func(root dyn.Value) (dyn.Value, error) {
		value, err := first(root)
		if err != nil || value.IsValid() {
			return value, err
		}
		return second(root)
	}
}

func whenEqual(source expression, expected dyn.Value, branch expression) expression {
	return func(root dyn.Value) (dyn.Value, error) {
		v, err := source(root)
		if err != nil || !v.IsValid() {
			return v, err
		}
		equal := v.Value() == expected.Value()
		if expected.Kind() == dyn.KindInt {
			equal = v.MustInt() == expected.MustInt()
		}
		if !equal {
			return dyn.InvalidValue, nil
		}
		return branch(root)
	}
}

type group struct {
	path      dyn.Pattern
	singleton string
	fields    []field
}

type field struct {
	first  string
	parent dyn.Pattern
	name   string
	kind   dyn.Kind
	value  expression
}

func (f field) fill(root dyn.Value, prefix dyn.Path) dyn.MapFunc {
	return func(p dyn.Path, parent dyn.Value) (dyn.Value, error) {
		// A referenced block gets its own defaults when it becomes concrete.
		if text, ok := parent.AsString(); ok && dynvar.IsPureVariableReference(text) {
			return parent, nil
		}
		if parent.Kind() != dyn.KindMap {
			return dyn.InvalidValue, fmt.Errorf("%s: expected a record, got %s", prefix.Append(p...), parent.Kind())
		}
		if value := parent.Get(f.name); value.IsValid() {
			if value.Kind() != f.kind {
				if text, ok := value.AsString(); ok && dynvar.IsPureVariableReference(text) {
					return parent, nil
				}
				return dyn.InvalidValue, fmt.Errorf("%s: expected %s, got %s", prefix.Append(p...).Append(dyn.Key(f.name)), f.kind, value.Kind())
			}
			return parent, nil
		}
		value, err := f.value(root)
		if err != nil || !value.IsValid() {
			return parent, err
		}
		return dyn.SetByPath(parent, dyn.NewPath(dyn.Key(f.name)), value)
	}
}

func (g group) visit(root dyn.Value) dyn.MapFunc {
	return func(p dyn.Path, v dyn.Value) (dyn.Value, error) {
		for _, f := range g.fields {
			// Missing optional parents are common. MapByPattern otherwise
			// computes spelling suggestions for each one on every resource.
			if f.first != "" && v.Kind() == dyn.KindMap && !v.Get(f.first).IsValid() {
				continue
			}
			var err error
			v, err = dyn.MapByPattern(v, f.parent, f.fill(root, p))
			if err != nil {
				// Don't let the outer wildcard mistake a malformed nested
				// collection for a missing job and silently drop its defaults.
				return dyn.InvalidValue, fmt.Errorf("applying defaults at %s: %v", p, err) //nolint:errorlint
			}
		}
		return v, nil
	}
}

func (g group) apply(root dyn.Value) (dyn.Value, error) {
	if g.singleton == "" {
		return dyn.MapByPattern(root, g.path, g.visit(root))
	}
	p := dyn.NewPath(dyn.Key(g.singleton))
	if root.Get(g.singleton).IsValid() {
		return dyn.MapByPath(root, p, g.visit(root))
	}
	// A missing logical singleton must stay absent if every guard was false.
	record, err := g.visit(root)(p, dyn.V(dyn.NewMapping()))
	if err != nil {
		return dyn.InvalidValue, err
	}
	if record.MustMap().Len() == 0 {
		return root, nil
	}
	return dyn.SetByPath(root, p, record)
}

func apply(root dyn.Value, groups []group) (dyn.Value, error) {
	for _, g := range groups {
		var err error
		root, err = g.apply(root)
		if err != nil {
			return dyn.InvalidValue, err
		}
	}
	return root, nil
}
