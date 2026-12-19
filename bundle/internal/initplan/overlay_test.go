package initplan

import (
	"strings"
	"testing"

	"github.com/databricks/cli/internal/testutil"
	"github.com/databricks/cli/libs/dyn"
	"github.com/databricks/cli/libs/dyn/dynassert"
	"github.com/databricks/cli/libs/dyn/dynvar"
	"github.com/databricks/cli/libs/dyn/yamlloader"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func overlayInput(t *testing.T, name, yaml string) dyn.Value {
	t.Helper()
	v, err := yamlloader.LoadYAML(name, strings.NewReader(yaml))
	require.NoError(t, err)
	return v
}

func TestOverlayIssue2436(t *testing.T) {
	const path = "../../../acceptance/bundle/variables/issue_2436/databricks.yml"
	doc := overlayInput(t, path, testutil.ReadFile(t, path))
	before := doc.AsAny()
	shared := dyn.GetValue(doc, "variables.job_tasks.default")
	development := dyn.GetValue(doc, "targets.dev.resources")
	base := dyn.V(map[string]dyn.Value{"resources": doc.Get("resources")})
	patch := dyn.V(map[string]dyn.Value{"resources": development})
	lookup := dynvar.DefaultLookup(dyn.V(map[string]dyn.Value{
		"var": dyn.V(map[string]dyn.Value{"job_tasks": shared}),
	}))

	got, err := Overlay(base, patch, lookup)
	require.NoError(t, err)
	first := dyn.GetValue(got, "resources.jobs.job_one.tasks")
	second := dyn.GetValue(got, "resources.jobs.job_two.tasks")
	require.Len(t, first.MustSequence(), 2)
	assert.Equal(t, "Medium", first.Index(0).Get("job_cluster_key").MustString())
	dynassert.Equal(t, shared.Index(0).Get("spark_python_task"), first.Index(0).Get("spark_python_task"))
	dynassert.Equal(t, shared.Index(1), first.Index(1))
	assert.Equal(t, dyn.GetValue(development, "jobs.job_one.tasks[0].job_cluster_key").Location(),
		first.Index(0).Get("job_cluster_key").Location())
	dynassert.Equal(t, dyn.GetValue(development, "jobs.job_one.job_clusters"),
		dyn.GetValue(got, "resources.jobs.job_one.job_clusters"))
	assert.Equal(t, shared.AsAny(), second.AsAny())
	assert.Equal(t, before, doc.AsAny())
}

func TestOverlayOrderAndLateFields(t *testing.T) {
	base := overlayInput(t, "base.yml", `
resources:
  jobs:
    each:
      tasks:
        - task_key: z
          description: ${var.later}
      parameters: [{name: z, default: old}]
`)
	patch := overlayInput(t, "patch.yml", `
resources:
  jobs:
    each:
      tasks: [{task_key: a}]
      parameters: ${var.parameters}
`)
	values := overlayInput(t, "vars.yml", `
var:
  parameters: ${var.alias}
  alias: [{name: a, default: added}, {name: z, default: changed}]
`)
	out, err := Overlay(base, patch, dynvar.DefaultLookup(values))
	require.NoError(t, err)
	job := dyn.GetValue(out, "resources.jobs.each")
	assert.Equal(t, "a", dyn.GetValue(job, "tasks[0].task_key").MustString())
	assert.Equal(t, "${var.later}", dyn.GetValue(job, "tasks[1].description").MustString())
	assert.Equal(t, []any{
		map[string]any{"name": "z", "default": "changed"},
		map[string]any{"name": "a", "default": "added"},
	}, job.Get("parameters").AsAny())
}

func TestOverlayLookupOnlyRequiredForReferences(t *testing.T) {
	base := overlayInput(t, "base.yml", "resources: {jobs: {job: {tasks: [{task_key: a}]}}}")
	empty := dyn.V(dyn.NewMapping())
	_, err := Overlay(base, empty, nil)
	require.NoError(t, err)

	patch := overlayInput(t, "patch.yml", "resources: {jobs: {job: {tasks: '${var.tasks}'}}}")
	_, err = Overlay(base, patch, nil)
	require.ErrorIs(t, err, ErrLookupUnavailable)
	require.ErrorContains(t, err, "resources.jobs.job.tasks")
}

func TestOverlayRejectsExplicitNull(t *testing.T) {
	base := overlayInput(t, "base.yml", `
resources:
  jobs:
    job:
      max_concurrent_runs: 2
      tasks: [{task_key: a, description: old}]
`)
	patch := overlayInput(t, "patch.yml", "resources: {jobs: {job: {max_concurrent_runs: null}}}")
	_, err := Overlay(base, patch, nil)
	require.ErrorContains(t, err, "patch: resources.jobs.job.max_concurrent_runs: explicit null")

	patch = overlayInput(t, "patch.yml", "resources: {jobs: {job: {tasks: '${var.tasks}'}}}")
	values := overlayInput(t, "vars.yml", "var: {tasks: [{task_key: a, description: null}]}")
	_, err = Overlay(base, patch, dynvar.DefaultLookup(values))
	require.ErrorContains(t, err, "patch: resources.jobs.job.tasks[0].description: explicit null")
}

func TestOverlayRejectsInvalidLists(t *testing.T) {
	values := overlayInput(t, "vars.yml", "var: {cycle: '${var.cycle}', items: []}")
	for _, tc := range []struct {
		tasks string
		want  string
	}{
		{
			tasks: "[{task_key: a}, {task_key: a}]",
			want:  "duplicate task_key",
		},
		{
			tasks: "[{}]",
			want:  "tasks[0].task_key",
		},
		{
			tasks: "[{task_key: ''}]",
			want:  "tasks[0].task_key",
		},
		{
			tasks: "[{task_key: 42}]",
			want:  "tasks[0].task_key",
		},
		{
			tasks: "[{task_key: '${resources.jobs.later.id}'}]",
			want:  "tasks[0].task_key",
		},
		{
			tasks: "'prefix ${var.items}'",
			want:  "must resolve to a list",
		},
		{
			tasks: "'${var.cycle}'",
			want:  "cycle detected",
		},
		{
			tasks: "'${var.items[1]}'",
			want:  "index out of bounds",
		},
	} {
		t.Run(tc.tasks, func(t *testing.T) {
			bad := overlayInput(t, "bad.yml", "resources: {jobs: {job: {tasks: "+tc.tasks+"}}}")
			empty := dyn.V(dyn.NewMapping())
			_, err := Overlay(bad, empty, dynvar.DefaultLookup(values))
			require.ErrorContains(t, err, tc.want)
			_, err = Overlay(empty, bad, dynvar.DefaultLookup(values))
			require.ErrorContains(t, err, tc.want)
		})
	}
}
