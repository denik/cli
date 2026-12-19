package initplan

import (
	"testing"

	"github.com/databricks/cli/libs/dyn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Keep this independent of the generator. A deleted rule can disappear from
// both the reference evaluator and generated Go without making them disagree.
func TestDefaultDestinations(t *testing.T) {
	// Exercise all optional parents together, including mutually exclusive job schedules.
	input := overlayInput(t, "coverage.yml", `
bundle: {mode: development}
workspace: {resource_path: /Workspace/resources}
resources:
  jobs:
    each:
      continuous: {}
      schedule: {}
      trigger: {}
      triggers: [{}, {}]
      job_clusters: [{}, {new_cluster: {workload_type: {clients: {}}}}]
  clusters: {c: {workload_type: {clients: {}}}}
  pipelines: {p: {}}
  sql_warehouses: {w: {}}
  dashboards: {d: {}}
  genie_agents: {a: {}}
  genie_spaces: {s: {}}
  alerts: {a: {}}
  volumes: {v: {}}
  apps: {a: {}}
`)
	got, err := Apply(input)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{
		"jobs_max_concurrent_runs",
		"trigger_pause_status",
	}, dyn.CollectLeafPaths(got.Get("presets")))
	assert.ElementsMatch(t, []string{
		"jobs.each.name",
		"jobs.each.max_concurrent_runs",
		"jobs.each.queue.enabled",
		"jobs.each.continuous.pause_status",
		"jobs.each.schedule.pause_status",
		"jobs.each.trigger.pause_status",
		"jobs.each.triggers[0].pause_status",
		"jobs.each.triggers[1].pause_status",
		"jobs.each.job_clusters[1].new_cluster.workload_type.clients.jobs",
		"jobs.each.job_clusters[1].new_cluster.workload_type.clients.notebooks",
		"clusters.c.autotermination_minutes",
		"clusters.c.workload_type.clients.jobs",
		"clusters.c.workload_type.clients.notebooks",
		"pipelines.p.channel",
		"pipelines.p.edition",
		"sql_warehouses.w.auto_stop_mins",
		"sql_warehouses.w.enable_photon",
		"sql_warehouses.w.max_num_clusters",
		"sql_warehouses.w.spot_instance_policy",
		"dashboards.d.parent_path",
		"dashboards.d.embed_credentials",
		"genie_agents.a.parent_path",
		"genie_spaces.s.parent_path",
		"alerts.a.parent_path",
		"volumes.v.volume_type",
		"apps.a.description",
	}, dyn.CollectLeafPaths(got.Get("resources")))
}
