{-# LANGUAGE OverloadedLabels #-}
module Checks (check) where

import Prelude hiding ((.))
import Control.Monad (unless)
import Compiler.Plan (plan)
import Language
import Rules.Defaults (defaults)
import Rules.Merge (merges)

-- Small adversarial specs. These errors are well typed in Haskell.
check :: Either String ()
check = do
  let rules = defaults ++ merges
      limit = #resources . #jobs . each . #max_concurrent_runs
      preset = #presets . #jobs_max_concurrent_runs
  forward <- plan rules
  backward <- plan (reverse rules)
  unless (forward == backward) (Left "rule order affected the plan")
  reject "duplicate destination" [limit `defaultsTo` lit 1, limit `defaultsTo` lit 2]
  reject "wildcard overlap"
    [limit `defaultsTo` lit 1, #resources . #jobs . key "each" . #max_concurrent_runs `defaultsTo` lit 2]
  reject "parent overwrite"
    [#resources . #jobs . each . #queue `defaultsTo` object #enabled True,
     #resources . #jobs . each . #queue . #enabled `defaultsTo` lit False]
  reject "cycle" [preset `defaultsTo` from preset]
  reject "unreachable branch" [limit `defaultsTo` lit 1 `orElse` lit 2]
  _ <- plan [#resources . #jobs . key "each" . #max_concurrent_runs `defaultsTo` lit 1,
             #resources . #jobs . key "a.b" . #max_concurrent_runs `defaultsTo` lit 2]
  pure ()
  where
    reject label rules = case plan rules of
      Left _ -> Right ()
      Right _ -> Left ("accepted " ++ label)
