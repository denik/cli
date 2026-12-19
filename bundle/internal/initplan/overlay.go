package initplan

import (
	"fmt"

	"github.com/databricks/cli/libs/dyn"
	"github.com/databricks/cli/libs/dyn/dynvar"
	"github.com/databricks/cli/libs/dyn/merge"
)

type keyedList struct {
	path   dyn.Pattern
	key    string
	sorted bool
}

// Resolve a list at the consumer before merging its two layers. Resolving the
// entire tree here would also evaluate values unrelated to the merge.
func (r keyedList) prepare(lookup dynvar.Lookup) dyn.MapFunc {
	return func(p dyn.Path, v dyn.Value) (dyn.Value, error) {
		if s, ok := v.AsString(); ok && dynvar.IsPureVariableReference(s) {
			if lookup == nil {
				return dyn.InvalidValue, fmt.Errorf("resolving list at %s: %w", p, ErrLookupUnavailable)
			}
			resolved, err := dynvar.Resolve(v, lookup)
			if err != nil {
				// MapByPattern would swallow a wrapped lookup error such as a
				// bad index as a missing optional field in the selector.
				return dyn.InvalidValue, fmt.Errorf("resolving list at %s: %v", p, err) //nolint:errorlint
			}
			v = resolved
		}

		items, ok := v.AsSequence()
		if !ok {
			return dyn.InvalidValue, fmt.Errorf("%s must resolve to a list, found %s", p, v.Kind())
		}
		// After concatenation a duplicate within one layer would look like
		// a legitimate override across layers.
		seen := make(map[string]int, len(items))
		for i, item := range items {
			key, ok := item.Get(r.key).AsString()
			if !ok || key == "" || dynvar.ContainsVariableReference(key) {
				return dyn.InvalidValue, fmt.Errorf("%s[%d].%s must be a non-empty concrete string", p, i, r.key)
			}
			if j, exists := seen[key]; exists {
				return dyn.InvalidValue, fmt.Errorf("duplicate %s in %s at indices %d and %d", r.key, p, j, i)
			}
			seen[key] = i
		}
		return v, nil
	}
}

func prepareLayer(layer dyn.Value, lookup dynvar.Lookup, lists []keyedList) (dyn.Value, error) {
	for _, rule := range lists {
		var err error
		layer, err = dyn.MapByPattern(layer, rule.path, rule.prepare(lookup))
		if err != nil {
			return dyn.InvalidValue, err
		}
	}
	// merge.Merge treats null as absent. Reject it in the resource layer,
	// including inside resolved lists, before that distinction is lost.
	err := dyn.WalkReadOnly(layer, func(p dyn.Path, v dyn.Value) error {
		if v.Kind() == dyn.KindNil {
			return fmt.Errorf("%s: explicit null is not allowed", p)
		}
		return nil
	})
	return layer, err
}

func overlay(base, patch dyn.Value, lookup dynvar.Lookup, lists []keyedList) (dyn.Value, error) {
	base, err := prepareLayer(base, lookup, lists)
	if err != nil {
		return dyn.InvalidValue, fmt.Errorf("base: %w", err)
	}
	patch, err = prepareLayer(patch, lookup, lists)
	if err != nil {
		return dyn.InvalidValue, fmt.Errorf("patch: %w", err)
	}
	out, err := merge.Merge(base, patch)
	if err != nil {
		return dyn.InvalidValue, err
	}
	for _, rule := range lists {
		group := merge.ElementsByKey
		if rule.sorted {
			group = merge.ElementsBySortedKey
		}
		out, err = dyn.MapByPattern(out, rule.path, group(rule.key, dyn.Value.MustString))
		if err != nil {
			return dyn.InvalidValue, fmt.Errorf("merging %s by %s: %w", rule.path, rule.key, err)
		}
	}
	return out, nil
}
