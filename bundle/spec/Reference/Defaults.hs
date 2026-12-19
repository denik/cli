module Reference.Defaults (defaultCases) where

import Data.List (foldl', intercalate)
import Control.Applicative ((<|>))
import Language hiding ((.))
import Rules.Defaults (defaults)

-- Independent of compiler scheduling and Go's dyn traversal. Every round applies
-- the equations to the original input, reading the previous approximation.
data Tree = Object [(String,Tree)] | Array [Tree] | Scalar Atom deriving (Eq, Show)

value :: Atom -> Tree
value (Obj [Field k] x) = Object [(k,value x)]
value a = Scalar a

get :: [Step] -> Tree -> Maybe Tree
get [] node = Just node
get (Field k:rest) (Object fields) = lookup k fields >>= get rest
get _ _ = Nothing

eval :: Tree -> Term -> Maybe Tree
eval _ (Lit a) = Just (value a)
eval root (Read p _) = get p root
eval root (When p a yes)
  | get p root == Just (value a) = eval root yes
  | otherwise = Nothing
eval root (Or x y) = eval root x <|> eval root y

fill :: [Step] -> Tree -> Tree -> Tree
fill [Field k] x (Object fields)
  | Nothing <- lookup k fields = Object ((k,x):fields)
fill (s:rest) x (Object fields) =
  Object [(k, if s `elem` [Field k, Key k, AllKeys] then fill rest x child else child)
         | (k,child) <- fields]
fill (s:rest) x (Array items) =
  Array [if s == AllIndices || s == Index i then fill rest x child else child
        | (i,child) <- zip [0..] items]
fill _ _ node = node

evaluate :: Tree -> Tree
evaluate input = settle (length defaults + 1) input
  where
    virtual = [k | Singleton [Field k] <- map inspect defaults]
    settle 0 _ = error "non-convergent reference"
    settle n prev =
      let next = foldl' (step prev) input (map inspect defaults)
      in if next == prev then next else settle (n-1) next
    step prev root (Default path e)
      | Just x <- eval prev e =
          case path of
            [Field k,Field name] | k `elem` virtual, Nothing <- get [Field k] root ->
              fill [Field k] (Object [(name,x)]) root
            _ -> fill path x root
    step _ root _ = root

json :: Tree -> String
json (Object fields) = "{" ++ intercalate "," [show k ++ ":" ++ json v | (k,v) <- fields] ++ "}"
json (Array xs) = "[" ++ intercalate "," (map json xs) ++ "]"
json (Scalar (Str s)) = show s
json (Scalar (Num n)) = show n
json (Scalar (Bit b)) = if b then "true" else "false"
json (Scalar (Obj _ _)) = error "object must be expanded first"

-- Literal policy values come exclusively from the rule under test.
examples :: [Tree]
examples =
  [ Object [("bundle",Object (opt "mode" mode)),("presets",Object (opt "jobs_max_concurrent_runs" preset)),
            ("resources",Object [("jobs",Object [("each",Object (opt "max_concurrent_runs" job))])])]
  | mode <- [Nothing,Just (Str "production"),Just (Str "development")]
  , preset <- Nothing : map (Just . Num) [0,1,7]
  , job <- Nothing : map (Just . Num) [0,1,9]
  ] ++ [Object [], Object [("bundle",dev)], full]
  where
    opt k x = [(k,Scalar a) | Just a <- [x]]
    dev = Object [("mode",Scalar (Str "development"))]
    empty = Object []
    clients = Object [("workload_type",Object [("clients",empty)])]
    sampleJob = Object [("schedule",empty),("trigger",empty),("continuous",empty),("triggers",Array [empty]),
                  ("job_clusters",Array [Object [("new_cluster", clients)]])]
    full = Object [("bundle",dev),("workspace",Object [("resource_path",Scalar (Str "/Workspace/example"))]),
                   ("resources",Object [(name,Object [("a.b",node)]) | (name,node) <-
                     [("jobs",sampleJob),("clusters",clients)] ++ [(k,empty) | k <-
                     ["alerts","apps","dashboards","genie_agents","genie_spaces","pipelines","sql_warehouses","volumes"]]])]

defaultCases :: String
defaultCases = unlines $
  ["package initplan", "import \"testing\"", "func TestDefaultReference(t *testing.T) {"] ++
  ["checkDefaultCase(t," ++ show (json x) ++ "," ++ show (json (evaluate x)) ++ ")" | x <- examples] ++ ["}"]
