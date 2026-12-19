{-# LANGUAGE DataKinds, GADTs #-}
module Language.Variables where

data Source = Flag | Env | File | Target | Base deriving (Eq, Ord, Enum, Bounded, Show)
data Failure = VariableMissing | LookupUnavailable | LookupCardinality deriving Show

-- Only a present value can be returned. A lookup can make one logical request.
data Input = Missing | Literal | Lookup
data Action (i :: Input) where
  Fail :: Failure -> Action i
  Yield :: Action 'Literal
  Ask :: { unavailable :: Action 'Missing
         , oneMatch    :: Action 'Literal
         , otherCount  :: Action 'Missing
         } -> Action 'Lookup

data BindingRule = First
  { priority :: [Source]
  , missing  :: Action 'Missing
  , literal  :: Action 'Literal
  , query    :: Action 'Lookup
  }
