package initplan

import (
	"errors"
	"testing"

	"github.com/databricks/cli/bundle/config/variable"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVariablePrecedence(t *testing.T) {
	// An override wins by presence, even if a shadowed lookup would fail.
	in := Sources[string]{File: Value(""), Target: Lookup[string]("masked")}
	got, source, err := Variable(in, func(string) ([]string, error) {
		require.FailNow(t, "unexpected lookup")
		return nil, nil
	})
	require.NoError(t, err)
	assert.Empty(t, got)
	assert.Equal(t, variable.OriginOverridesFile, source)

	// The five slots are flag, environment, overrides file, target and base.
	checkVariableCase(t, "vvvvv", 1, variable.OriginFlag, "value-Flag", nil)
	checkVariableCase(t, "---qv", 0, variable.OriginTargetOverride, "", ErrLookupCardinality, "Target")
	checkVariableCase(t, "---qq", -1, variable.OriginTargetOverride, "", ErrLookupUnavailable, "Target")
	checkVariableCase(t, "----q", 1, variable.OriginBundleDefault, "id-Base", nil, "Base")
	checkVariableCase(t, "-----", 1, "", "", ErrVariableMissing)
}

func TestVariableWithoutLookupProvider(t *testing.T) {
	in := Sources[bool]{Target: Lookup[bool]("job"), Base: Value(true)}
	got, source, err := Variable(in, nil)
	require.ErrorIs(t, err, ErrLookupUnavailable)
	assert.Equal(t, variable.OriginTargetOverride, source)
	assert.False(t, got)

	in.File = Value(false)
	got, source, err = Variable(in, nil)
	require.NoError(t, err)
	assert.Equal(t, variable.OriginOverridesFile, source)
	assert.False(t, got)
}

// The Haskell reference also invokes this observer with every combination of
// absent (-), literal (v) and lookup (q). No-match and unavailable are distinct.
func checkVariableCase(t *testing.T, shape string, count int, winner variable.OriginKind, want string, failure error, trace ...string) {
	t.Helper()
	v := Sources[string]{
		Flag:   bindingSlot(shape[0], "Flag"),
		Env:    bindingSlot(shape[1], "Env"),
		File:   bindingSlot(shape[2], "File"),
		Target: bindingSlot(shape[3], "Target"),
		Base:   bindingSlot(shape[4], "Base"),
	}
	var calls []string
	got, source, err := Variable(v, func(key string) ([]string, error) {
		calls = append(calls, key)
		if count < 0 {
			return nil, errors.New("provider unavailable")
		}
		matches := make([]string, count)
		for i := range matches {
			matches[i] = "id-" + key
		}
		return matches, nil
	})
	assert.Equalf(t, trace, calls, "%s count=%d", shape, count)
	assert.Equalf(t, winner, source, "%s count=%d", shape, count)
	assert.Equalf(t, want, got, "%s count=%d", shape, count)
	assert.ErrorIsf(t, err, failure, "%s count=%d", shape, count)
}

func bindingSlot(slot byte, name string) Binding[string] {
	switch slot {
	case 'v':
		return Value("value-" + name)
	case 'q':
		return Lookup[string](name)
	default:
		return Binding[string]{}
	}
}
