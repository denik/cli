{-# LANGUAGE OverloadedLabels #-}
module Rules.Merge (merges) where

import Prelude hiding ((.))
import Language

merges :: [Rule]
merges =
  [ mergeBy (#resources . #jobs . each . #tasks)        #task_key        Sorted
  , mergeBy (#resources . #jobs . each . #job_clusters) #job_cluster_key KeepFirst
  , mergeBy (#resources . #jobs . each . #parameters)   #name            KeepFirst
  ]
