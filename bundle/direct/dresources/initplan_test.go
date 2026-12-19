package dresources

import (
	"encoding/json"
	"net/http"
	"sync"
	"testing"

	"github.com/databricks/cli/bundle/config"
	"github.com/databricks/cli/bundle/internal/initplan"
	"github.com/databricks/cli/libs/testserver"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The generated rules run on a selected config before the legacy defaults.
// Inspect both request bodies because the Go zero value cannot distinguish a
// missing limit from an explicit instruction to disable all runs.
func TestInitPlanJobRequests(t *testing.T) {
	const document = `
bundle:
  name: limits
resources:
  jobs:
    each:
      name: example
targets:
  dev:
    mode: development
    resources:
      jobs:
        each:
          schedule: {quartz_cron_expression: '0 0 0 * * ?', timezone_id: UTC}
  prod:
    mode: production
  preset:
    mode: development
    presets: {jobs_max_concurrent_runs: 7}
  zero_preset:
    mode: development
    presets: {jobs_max_concurrent_runs: 0}
  zero_job:
    mode: development
    presets: {jobs_max_concurrent_runs: 7}
    resources:
      jobs:
        each: {max_concurrent_runs: 0}
  explicit_job:
    mode: development
    presets: {jobs_max_concurrent_runs: 7}
    resources:
      jobs:
        each:
          max_concurrent_runs: 9
          queue: {enabled: false}
          schedule: {quartz_cron_expression: '0 0 0 * * ?', timezone_id: UTC, pause_status: UNPAUSED}
`
	for _, tc := range []struct {
		target       string
		limit        int
		disableQueue bool
		pause        string
	}{
		{
			target: "dev",
			pause:  "PAUSED",
		},
		{
			target: "prod",
			limit:  1,
		},
		{
			target: "preset",
			limit:  7,
		},
		{
			target: "zero_preset",
		},
		{
			target: "zero_job",
		},
		{
			target:       "explicit_job",
			limit:        9,
			disableQueue: true,
			pause:        "UNPAUSED",
		},
	} {
		t.Run(tc.target, func(t *testing.T) {
			cfg, diags := config.LoadFromBytes("databricks.yml", []byte(document))
			require.Empty(t, diags)
			require.NoError(t, cfg.MergeTargetOverrides(tc.target))
			require.NoError(t, cfg.Mutate(initplan.Apply))

			want := tc.limit
			if tc.target == "dev" {
				// Changing the development default in the spec should reach both endpoints.
				want = cfg.Presets.JobsMaxConcurrentRuns
				require.Positive(t, want)
			}
			server, client := setupTestServerClient(t)
			var mu sync.Mutex
			var posts []testserver.Request
			server.RequestCallback = func(req *testserver.Request) {
				if req.Method == http.MethodPost {
					mu.Lock()
					posts = append(posts, *req)
					mu.Unlock()
				}
			}

			resource := (&ResourceJob{}).New(client)
			settings := resource.PrepareState(cfg.Resources.Jobs["each"])
			assert.Equal(t, want, settings.MaxConcurrentRuns)
			if want == 0 {
				assert.Contains(t, settings.ForceSendFields, "MaxConcurrentRuns")
			}

			id, _, err := resource.DoCreate(t.Context(), settings)
			require.NoError(t, err)
			_, err = resource.DoUpdate(t.Context(), id, settings, &PlanEntry{})
			require.NoError(t, err)

			mu.Lock()
			defer mu.Unlock()
			require.Len(t, posts, 2)
			assert.Equal(t, "/api/2.2/jobs/create", posts[0].URL.Path)
			assert.Equal(t, "/api/2.2/jobs/reset", posts[1].URL.Path)
			type request struct {
				MaxConcurrentRuns *int              `json:"max_concurrent_runs"`
				Queue             map[string]bool   `json:"queue"`
				Schedule          map[string]string `json:"schedule"`
			}
			var create request
			var reset struct {
				NewSettings request `json:"new_settings"`
			}
			require.NoError(t, json.Unmarshal(posts[0].Body, &create))
			require.NoError(t, json.Unmarshal(posts[1].Body, &reset))
			for _, body := range []request{create, reset.NewSettings} {
				require.NotNil(t, body.MaxConcurrentRuns)
				assert.Equal(t, want, *body.MaxConcurrentRuns)
				assert.Equal(t, map[string]bool{"enabled": !tc.disableQueue}, body.Queue)
				if tc.pause == "" {
					assert.Nil(t, body.Schedule)
				} else {
					assert.Equal(t, map[string]string{
						"quartz_cron_expression": "0 0 0 * * ?",
						"timezone_id":            "UTC",
						"pause_status":           tc.pause,
					}, body.Schedule)
				}
			}
			t.Logf("observe api/%s create=%d reset=%d posts=%d", tc.target, *create.MaxConcurrentRuns, *reset.NewSettings.MaxConcurrentRuns, len(posts))
		})
	}
}
