{-# LANGUAGE OverloadedLabels #-}
module Rules.Defaults (defaults) where

import Prelude hiding ((.))
import Language

defaults :: [Rule]
defaults =
  [ singleton #presets
  , #presets . #jobs_max_concurrent_runs
      `defaultsTo` whenEq (#bundle . #mode) "development" (lit 4)
  , #presets . #trigger_pause_status
      `defaultsTo` whenEq (#bundle . #mode) "development" (lit "PAUSED")

  , #resources . #jobs . each . #max_concurrent_runs
      `defaultsTo` from (#presets . #jobs_max_concurrent_runs) `orElse` lit 1
  , #resources . #jobs . each . #name                   `defaultsTo` lit "Untitled"
  , #resources . #jobs . each . #queue                  `defaultsTo` object #enabled True
  , #resources . #jobs . each . #schedule . #pause_status   `defaultsTo` pause
  , #resources . #jobs . each . #trigger . #pause_status    `defaultsTo` pause
  , #resources . #jobs . each . #continuous . #pause_status `defaultsTo` pause
  , #resources . #jobs . each . #triggers . each . #pause_status `defaultsTo` pause

  , #resources . #pipelines . each . #channel           `defaultsTo` lit "CURRENT"
  , #resources . #pipelines . each . #edition           `defaultsTo` lit "ADVANCED"
  , #resources . #sql_warehouses . each . #auto_stop_mins       `defaultsTo` lit 120
  , #resources . #sql_warehouses . each . #enable_photon        `defaultsTo` lit True
  , #resources . #sql_warehouses . each . #max_num_clusters     `defaultsTo` lit 1
  , #resources . #sql_warehouses . each . #spot_instance_policy `defaultsTo` lit "COST_OPTIMIZED"

  , #resources . #dashboards . each . #parent_path      `defaultsTo` resourceDir
  , #resources . #genie_spaces . each . #parent_path    `defaultsTo` resourceDir
  , #resources . #genie_agents . each . #parent_path    `defaultsTo` resourceDir
  , #resources . #alerts . each . #parent_path          `defaultsTo` resourceDir
  , #resources . #dashboards . each . #embed_credentials `defaultsTo` lit False
  , #resources . #volumes . each . #volume_type         `defaultsTo` lit "MANAGED"
  , #resources . #apps . each . #description            `defaultsTo` lit ""

  , #resources . #clusters . each . #autotermination_minutes `defaultsTo` lit 60
  , #resources . #clusters . each . #workload_type . #clients . #notebooks `defaultsTo` lit True
  , #resources . #clusters . each . #workload_type . #clients . #jobs      `defaultsTo` lit True
  , #resources . #jobs . each . #job_clusters . each . #new_cluster
      . #workload_type . #clients . #notebooks `defaultsTo` lit True
  , #resources . #jobs . each . #job_clusters . each . #new_cluster
      . #workload_type . #clients . #jobs      `defaultsTo` lit True
  ]
  where
    pause = from (#presets . #trigger_pause_status) `orElse` lit "UNPAUSED"
    resourceDir = from (#workspace . #resource_path)
