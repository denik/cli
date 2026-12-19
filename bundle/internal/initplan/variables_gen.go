// Code generated from bundle/spec/Rules/Variables.hs. DO NOT EDIT.
package initplan

import "github.com/databricks/cli/bundle/config/variable"

// Variable reports the winning source even if its lookup fails.
// A nil ask means the lookup provider is unavailable.
func Variable[T any](v Sources[T], ask func(string) ([]T, error)) (T, variable.OriginKind, error) {
	var zero T
	for _, s := range [...]struct {
		source  variable.OriginKind
		binding Binding[T]
	}{
		{source: variable.OriginFlag, binding: v.Flag},
		{source: variable.OriginEnvironment, binding: v.Env},
		{source: variable.OriginOverridesFile, binding: v.File},
		{source: variable.OriginTargetOverride, binding: v.Target},
		{source: variable.OriginBundleDefault, binding: v.Base},
	} {
		b := s.binding
		switch b.kind {
		case absent:
			continue
		case value:
			return b.value, s.source, nil
		case lookup:
			if ask == nil {
				return zero, s.source, ErrLookupUnavailable
			}
			matches, err := ask(b.key)
			if err != nil {
				return zero, s.source, ErrLookupUnavailable
			}
			if len(matches) == 1 {
				return matches[0], s.source, nil
			}
			return zero, s.source, ErrLookupCardinality
		}
	}
	return zero, "", ErrVariableMissing
}
