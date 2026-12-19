module Compiler.Plan (Plan(..), Layer, plan, atomKind, termKind) where

import Prelude hiding ((.))
import Control.Monad (unless, when)
import Data.List (partition, sort, sortOn, tails)
import Language

-- A layer reads only earlier layers. Its destinations are disjoint, so it
-- can be grouped by collection without changing which values are visible.
type Layer = [([Step], Term)]
data Plan = Plan { virtual :: [String], layers :: [Layer], lists :: [([Step], String, Order)] }
  deriving (Eq, Show)

atomKind :: Atom -> Kind
atomKind (Str _) = Text
atomKind (Num _) = Number
atomKind (Bit _) = Boolean
atomKind (Obj _ _) = Record

termKind :: Term -> Kind
termKind (Read _ k) = k
termKind (Lit a) = atomKind a
termKind (Or a _) = termKind a
termKind (When _ _ t) = termKind t

inputs :: Term -> [[Step]]
inputs (Read p _) = [p]
inputs (Lit _) = []
inputs (Or a b) = inputs a ++ inputs b
inputs (When p _ t) = p : inputs t

-- A record replacement also owns all descendants. Key "each" and AllKeys
-- have distinct identities but intersect on that particular entry.
overlap :: [Step] -> [Step] -> Bool
overlap a b = and (zipWith matches a b)
  where
    matches AllKeys (Key _) = True
    matches (Key _) AllKeys = True
    matches AllIndices (Index _) = True
    matches (Index _) AllIndices = True
    matches x y = x == y

unique :: [[Step]] -> Either String ()
unique paths = case [(x,y) | x:rest <- tails paths, y <- rest, overlap x y] of
  [] -> Right ()
  (x,y):_ -> Left ("overlapping writers " ++ show x ++ " and " ++ show y)

validate :: Term -> Either String ()
validate (Lit (Obj [Field _] _)) = Right ()
validate (Lit (Obj _ _)) = Left "object expects one direct field"
validate (When _ _ t) = validate t
validate (Or a b) = do
  when (total a) (Left "unreachable orElse branch after unconditional literal")
  validate a
  validate b
  where
    total (Lit _) = True
    total (Or x y) = total x || total y
    total _ = False
validate _ = Right ()

schedule :: Layer -> Either String [Layer]
schedule targets = go direct
  where
    -- Scalar reads cannot select a collection element. Finish root
    -- dependencies first so all defaults on one collection share a walk.
    (direct,collections) = partition (\(p,_) -> all isField p) targets
    isField (Field _) = True
    isField _ = False
    go [] = Right [collections | not (null collections)]
    go pending = do
      let ready (_,t) = not (or [overlap p q | p <- inputs t, (q,_) <- pending])
          (now,later) = partition ready pending
      when (null now) (Left ("cyclic default dependencies " ++ show (map fst pending)))
      (now :) <$> go later

plan :: [Rule] -> Either String Plan
plan rules = do
  let statements = map inspect rules
      targets = sortOn fst [(p,t) | Default p t <- statements]
      records = [p | Singleton p <- statements]
      merges = [(p,k,o) | Merge p k o <- statements]
      paths = map fst targets ++ [p | (p,_,_) <- merges]
  unique (map fst targets)
  unique [p | (p,_,_) <- merges]
  unique records
  mapM_ checkPath paths
  mapM_ (\(_,t) -> validate t) targets
  names <- mapM singletonName records
  keyed <- mapM keyedList merges
  ordered <- schedule targets
  pure (Plan (sort names) ordered (sort keyed))
  where
    checkPath path = do
      when (Key "" `elem` path) (Left "empty map key cannot be encoded as a dyn path")
      case reverse path of
        Field _ : _ -> Right ()
        _ -> Left ("expected a field destination " ++ show path)
    singletonName [Field name] = do
      unless (any (child name) (map inspect rules)) (Left ("unused singleton " ++ name))
      Right name
    singletonName _ = Left "singleton expects a root field"
    child name (Default [Field parent, Field _] _) = name == parent
    child _ _ = False
    keyedList (p,[Field k],o) = Right (p,k,o)
    keyedList _ = Left "mergeBy expects one direct identity field"
