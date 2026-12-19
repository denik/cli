package initplan

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/databricks/cli/libs/dyn"
	"github.com/databricks/cli/libs/dyn/jsonloader"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Also called by the independent Haskell evaluator's temporary test cases.
func checkDefaultCase(t *testing.T, input, expected string) {
	t.Helper()
	root, err := jsonloader.LoadJSON([]byte(input), "fixture.json")
	require.NoError(t, err)
	before := root.AsAny()
	out, err := Apply(root)
	require.NoError(t, err)
	assert.Equal(t, before, root.AsAny())
	body, err := json.Marshal(out.AsAny())
	require.NoError(t, err)
	assert.JSONEq(t, expected, string(body), "input %s", input)
	again, err := Apply(out)
	require.NoError(t, err)
	assert.Equal(t, out.AsAny(), again.AsAny())
}

func TestDefaultPresence(t *testing.T) {
	checkDefaultCase(t, `{}`, `{}`)
	const explicit = `{"resources":{"jobs":{"a.b":{
		"name":"","max_concurrent_runs":0,"queue":{"enabled":false},"schedule":"${var.schedule}"
	}}}}`
	checkDefaultCase(t, explicit, explicit)
	checkDefaultCase(t, `{"resources":{"jobs":{"each":{"triggers":[]}}}}`,
		`{"resources":{"jobs":{"each":{"name":"Untitled","max_concurrent_runs":1,"queue":{"enabled":true},"triggers":[]}}}}`)
}

func TestDefaultRejectsInvalidInput(t *testing.T) {
	for _, bad := range []string{
		`{"max_concurrent_runs":null}`, `{"max_concurrent_runs":"zero"}`,
		`{"triggers":null}`, `{"triggers":"not a list"}`, `{"schedule":false}`,
	} {
		in, err := jsonloader.LoadJSON([]byte(`{"resources":{"jobs":{"good":{},"bad":`+bad+`}}}`), "fixture.json")
		require.NoError(t, err)
		out, err := Apply(in)
		require.ErrorContains(t, err, "resources.jobs.bad")
		assert.False(t, out.IsValid())
		assert.False(t, dyn.GetValue(in, "resources.jobs.good.name").IsValid())
	}
}

func BenchmarkApply(b *testing.B) {
	for _, n := range []int{1, 100, 1000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			jobs := dyn.NewMapping()
			for i := range n {
				jobs.SetLoc(strconv.Itoa(i), nil, dyn.V(dyn.NewMapping()))
			}
			root := dyn.V(map[string]dyn.Value{
				"bundle":    dyn.V(map[string]dyn.Value{"mode": dyn.V("development")}),
				"resources": dyn.V(map[string]dyn.Value{"jobs": dyn.V(jobs)}),
			})
			b.ReportAllocs()
			for b.Loop() {
				if _, err := Apply(root); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
