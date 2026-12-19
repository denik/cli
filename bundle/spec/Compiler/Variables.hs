{-# LANGUAGE DataKinds, GADTs #-}
module Compiler.Variables (emitVariables) where

import Data.List (sort)
import Language.Variables
import Rules.Variables (variable)

emitVariables :: Either String String
emitVariables
  | sort (priority variable) /= [minBound .. maxBound] =
      Left "each variable source must occur exactly once"
  | otherwise = Right $ unlines $
      [ "// Code generated from bundle/spec/Rules/Variables.hs. DO NOT EDIT."
      , "package initplan"
      , ""
      , "import \"github.com/databricks/cli/bundle/config/variable\""
      , ""
      , "// Variable reports the winning source even if its lookup fails."
      , "// A nil ask means the lookup provider is unavailable."
      , "func Variable[T any](v Sources[T], ask func(string) ([]T, error)) (T, variable.OriginKind, error) {"
      , "var zero T"
      , "for _, s := range [...]struct { source variable.OriginKind; binding Binding[T] } {"
      ] ++ map candidate (priority variable) ++
      [ "} {"
      , "b := s.binding"
      , "switch b.kind {"
      , "case absent: continue"
      , "case value: " ++ result "b.value" (literal variable)
      , "case lookup:"
      ] ++ emitQuery (query variable) ++
      [ "}"
      , "}"
      , "return zero, \"\", " ++ failure (missing variable)
      , "}"
      ]

candidate :: Source -> String
candidate s = "{source:variable.Origin" ++ origin s ++ ", binding:v." ++ show s ++ "},"
  where
    origin Flag = "Flag"
    origin Env = "Environment"
    origin File = "OverridesFile"
    origin Target = "TargetOverride"
    origin Base = "BundleDefault"

failure :: Action 'Missing -> String
failure (Fail code) = "Err" ++ show code

result :: String -> Action 'Literal -> String
result expr Yield = "return " ++ expr ++ ", s.source, nil"
result _ (Fail code) = "return zero, s.source, Err" ++ show code

emitQuery :: Action 'Lookup -> [String]
emitQuery (Fail code) = ["return zero, s.source, Err" ++ show code]
emitQuery (Ask down one other) =
  [ "if ask == nil {return zero, s.source, " ++ failure down ++ "}"
  , "matches, err := ask(b.key)"
  , "if err != nil {return zero, s.source, " ++ failure down ++ "}"
  , "if len(matches) == 1 {" ++ result "matches[0]" one ++ "}"
  , "return zero, s.source, " ++ failure other
  ]
