package phases

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/databricks/cli/bundle"
	"github.com/databricks/cli/bundle/config"
	"github.com/databricks/cli/bundle/config/mutator"
	"github.com/databricks/cli/bundle/config/mutator/resourcemutator"
	"github.com/databricks/cli/bundle/config/variable"
	"github.com/databricks/cli/bundle/internal/initplan"
	"github.com/databricks/cli/internal/testutil"
	"github.com/databricks/cli/libs/diag"
	"github.com/databricks/cli/libs/dyn"
	"github.com/databricks/cli/libs/dyn/yamlloader"
	"github.com/databricks/cli/libs/env"
	"github.com/databricks/cli/libs/logdiag"
	"github.com/databricks/cli/libs/tags"
	sdkconfig "github.com/databricks/databricks-sdk-go/config"
	"github.com/databricks/databricks-sdk-go/service/iam"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func initPlanDocument(t *testing.T, path string) dyn.Value {
	t.Helper()
	v, err := yamlloader.LoadYAML(path, strings.NewReader(testutil.ReadFile(t, path)))
	require.NoError(t, err)
	return v
}

// Resolve resource references on a separate config. The legacy path must run
// ApplyTargetMode before ProcessStaticResources resolves those references.
func initPlanInput(t *testing.T, ctx context.Context, selected dyn.Value) dyn.Value {
	t.Helper()
	candidate := &bundle.Bundle{}
	err := candidate.Config.Mutate(func(dyn.Value) (dyn.Value, error) {
		return selected, nil
	})
	require.NoError(t, err)
	diags := bundle.Apply(ctx, candidate, mutator.ResolveVariableReferencesOnlyResources())
	require.Empty(t, diags)
	return candidate.Config.Value()
}

func TestInitPlanSelectedTargets(t *testing.T) {
	dir, err := filepath.Abs("testdata/initplan")
	require.NoError(t, err)
	root := initPlanDocument(t, filepath.Join(dir, "databricks.yml"))
	include := initPlanDocument(t, filepath.Join(dir, "resources.yml"))
	const (
		each      = "resources.jobs.each.max_concurrent_runs"
		derived   = "resources.jobs.derived.max_concurrent_runs"
		inherited = "resources.jobs.inherited.max_concurrent_runs"
		preset    = "presets.jobs_max_concurrent_runs"
	)
	base := dyn.GetValue(include, each)
	override := dyn.GetValue(root, "targets.dev."+each)
	ref := dyn.GetValue(include, derived)
	require.EqualValues(t, 7, base.Value())
	require.EqualValues(t, 0, override.Value())
	require.Equal(t, "${var.concurrency}", ref.Value())

	for _, target := range []string{"dev", "preset", "prod"} {
		t.Run(target, func(t *testing.T) {
			ctx := logdiag.InitContext(t.Context())
			logdiag.SetCollect(ctx, true)
			ctx = env.Set(ctx, "BUNDLE_VAR_concurrency", "0")
			ctx = env.Set(ctx, "DATABRICKS_CLUSTER_ID", "")
			b, err := bundle.Load(ctx, dir)
			require.NoError(t, err)
			LoadNamedTarget(ctx, b, target)
			require.Empty(t, logdiag.FlushCollected(ctx))
			bundle.ApplyFuncContext(ctx, b, func(_ context.Context, b *bundle.Bundle) {
				b.Config.Workspace.CurrentUser = &config.User{ShortName: "sam", User: &iam.User{UserName: "sam@example.test"}}
				b.Tagging = tags.ForCloud(&sdkconfig.Config{Host: "https://workspace.test"})
			})
			bundle.ApplySeqContext(ctx, b, mutator.SetVariables(), mutator.ResolveVariableReferencesWithoutResources())
			require.Empty(t, logdiag.FlushCollected(ctx))
			assert.Equal(t, variable.OriginEnvironment, b.Config.VariableProvenance()["concurrency"].Winner.Kind)

			selected := b.Config.Value()
			assert.Equal(t, ref.Value(), dyn.GetValue(selected, derived).Value())
			input := initPlanInput(t, ctx, selected)
			assert.Equal(t, dyn.KindInvalid, dyn.GetValue(input, inherited).Kind())
			assert.EqualValues(t, 0, dyn.GetValue(input, derived).Value())
			assert.Equal(t, ref.Location(), dyn.GetValue(input, derived).Location())
			rawPreset := dyn.GetValue(root.Get("targets").Get(target), preset)
			assert.Equal(t, rawPreset.Kind(), dyn.GetValue(input, preset).Kind())
			assert.Equal(t, rawPreset.Locations(), dyn.GetValue(input, preset).Locations())

			before := input.AsAny()
			out, err := initplan.Apply(input)
			require.NoError(t, err)
			assert.Equal(t, before, input.AsAny())
			assert.Equal(t, dyn.GetValue(input, each), dyn.GetValue(out, each))
			assert.Equal(t, dyn.GetValue(input, derived), dyn.GetValue(out, derived))
			assert.False(t, dyn.GetValue(out, "resources.jobs.each.queue.enabled").MustBool())
			assert.True(t, dyn.GetValue(out, "resources.jobs.inherited.queue.enabled").MustBool())
			assert.Equal(t, "CURRENT", dyn.GetValue(out, "resources.pipelines.pipe.channel").Value())

			diags := bundle.ApplySeq(ctx, b, resourcemutator.ApplyTargetMode(), resourcemutator.ProcessStaticResources())
			require.Empty(t, diags)
			legacy := b.Config.Value()
			const pause = "resources.jobs.inherited.schedule.pause_status"
			assert.Equal(t, dyn.GetValue(legacy, pause).Value(), dyn.GetValue(out, pause).Value())
			newPreset := dyn.GetValue(out, preset)
			newLimit := dyn.GetValue(out, inherited)
			t.Logf("observe config/%s preset=%v inherited=%v each=%v derived=%v",
				target, newPreset.Value(), newLimit.Value(), dyn.GetValue(out, each).Value(), dyn.GetValue(out, derived).Value())
			switch target {
			case "dev":
				assert.Equal(t, []diag.Location{override.Location(), base.Location()}, dyn.GetValue(input, each).Locations())
				assert.EqualValues(t, 0, dyn.GetValue(out, each).Value())
				assert.Positive(t, newPreset.Value())
				assert.Equal(t, newPreset, newLimit)
				assert.EqualValues(t, 4, dyn.GetValue(legacy, each).Value())
				assert.EqualValues(t, 4, dyn.GetValue(legacy, derived).Value())
			case "preset":
				assert.Equal(t, base.Locations(), dyn.GetValue(out, each).Locations())
				assert.EqualValues(t, 7, dyn.GetValue(out, each).Value())
				assert.EqualValues(t, 0, newPreset.Value())
				assert.Equal(t, dyn.GetValue(input, preset), newLimit)
				assert.EqualValues(t, 4, dyn.GetValue(legacy, preset).Value())
				assert.EqualValues(t, 4, dyn.GetValue(legacy, inherited).Value())
			case "prod":
				assert.Equal(t, dyn.KindInvalid, newPreset.Kind())
				assert.EqualValues(t, 1, newLimit.Value())
				assert.Equal(t, newLimit.Value(), dyn.GetValue(legacy, inherited).Value())
			}
		})
	}
}

// Normalization drops a null integer. Only the original document can tell
// whether applying a default would hide an invalid input.
func TestInitPlanRawNull(t *testing.T) {
	const document = `
resources:
  jobs:
    invalid: {max_concurrent_runs: null}
    missing: {}
    explicit: {max_concurrent_runs: 0}
`
	const field = "resources.jobs.invalid.max_concurrent_runs"
	raw, err := yamlloader.LoadYAML("null.yml", strings.NewReader(document))
	require.NoError(t, err)
	null := dyn.GetValue(raw, field)
	assert.Equal(t, dyn.KindNil, null.Kind())
	assert.Equal(t, dyn.KindInvalid, dyn.GetValue(raw, "resources.jobs.missing.max_concurrent_runs").Kind())
	assert.EqualValues(t, 0, dyn.GetValue(raw, "resources.jobs.explicit.max_concurrent_runs").Value())
	out, err := initplan.Apply(raw)
	require.ErrorContains(t, err, field)
	assert.False(t, out.IsValid())

	legacy, diags := config.LoadFromBytes("null.yml", []byte(document))
	require.Len(t, diags, 1)
	require.Equal(t, diag.Warning, diags[0].Severity)
	assert.Equal(t, null.Locations(), diags[0].Locations)
	assert.Equal(t, dyn.KindInvalid, dyn.GetValue(legacy.Value(), field).Kind())
}
