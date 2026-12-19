module Main where

import System.Environment (getArgs)
import System.Exit (die)
import Checks (check)
import Reference.Defaults (defaultCases)
import Compiler.Go (emit)
import Compiler.Plan (plan)
import Compiler.Variables (emitVariables)
import Reference.Variables (variableCases)
import Rules.Defaults (defaults)
import Rules.Merge (merges)

main :: IO ()
main = do
  [out] <- getArgs
  either die pure check
  p <- either die pure (plan (defaults ++ merges))
  variables <- either die pure emitVariables
  writeFile (out ++ "/defaults_gen.go") (emit p)
  writeFile (out ++ "/variables_gen.go") variables
  writeFile (out ++ "/variables_ref_test.go") variableCases
  writeFile (out ++ "/defaults_ref_test.go") defaultCases
