{-# LANGUAGE GADTs #-}
module Reference.Variables (variableCases) where

import Data.List (find, intercalate)
import Language.Variables
import Rules.Variables (variable)

-- Enumerate normalized slot shapes, including some unreachable from the CLI.
-- The resulting Go test is run through an overlay and never checked in.
variableCases :: String
variableCases = unlines $
  [ "package initplan"
  , "import \"testing\""
  , "func TestVariableReference(t *testing.T) {"
  ] ++ [row shape count | shape <- sequence (replicate 5 "-vq"), count <- [-1..2]] ++
  [ "}" ]

row :: String -> Int -> String
row shape count = "checkVariableCase(t, " ++ intercalate ", " args ++ ")"
  where
    args = [show shape, show count, show source, show value, code] ++ map show calls
    (source, (value, code, calls)) =
      case find (\s -> shape !! fromEnum s /= '-') (priority variable) of
        Nothing -> ("", observe (missing variable) "" count)
        Just s
          | shape !! fromEnum s == 'v' -> (origin s, observe (literal variable) ("value-" ++ show s) count)
          | otherwise -> (origin s, observe (query variable) (show s) count)
    origin Flag = "flag"
    origin Env = "environment"
    origin File = "overrides_file"
    origin Target = "target_override"
    origin Base = "bundle_default"

observe :: Action i -> String -> Int -> (String, String, [String])
observe (Fail code) _ _ = ("", "Err" ++ show code, [])
observe Yield x _ = (x, "nil", [])
observe (Ask down one other) key count = (value, code, [key])
  where
    (value, code, _) = case count of
      -1 -> observe down "" count
      1 -> observe one ("id-" ++ key) count
      _ -> observe other "" count
