{-# LANGUAGE DataKinds, RoleAnnotations, TypeFamilies, UndecidableInstances #-}

-- Path and Expr constructors stay private. The backends see only the closed
-- representation below, never user callbacks or untyped selector strings.
module Language
  ( Path, Count(..), (.), each, key, index
  , Expr, lit, object, whenEq, from, orElse
  , Rule, defaultsTo, singleton, mergeBy, Order(..)
  , Step(..), Atom(..), Kind(..), Term(..), Statement(..), inspect
  ) where

import Prelude hiding ((.))
import Data.Proxy (Proxy(..))
import GHC.OverloadedLabels (IsLabel(..))
import GHC.TypeLits (KnownSymbol, symbolVal)
import Schema (Config, Has, MapOf, ListOf)
import Numeric.Natural (Natural)

data Step = Field String | AllKeys | Key String | AllIndices | Index Natural
  deriving (Eq, Ord, Show)

data Count = One | Optional | Many
type family Join (m :: Count) (n :: Count) where
  Join 'One n = n
  Join m 'One = m
  Join 'Optional 'Optional = 'Optional
  Join _ _ = 'Many

newtype Path (n :: Count) a b = Path [Step]
type role Path nominal nominal nominal

instance (n ~ 'One, KnownSymbol name, Has name a b) => IsLabel name (Path n a b) where
  fromLabel = Path [Field (symbolVal (Proxy @name))]

infixr 9 .
(.) :: Path m a b -> Path n b c -> Path (Join m n) a c
Path a . Path b = Path (a ++ b)

class Elements collection where
  each :: Path 'Many (collection a) a
instance Elements MapOf where each = Path [AllKeys]
instance Elements ListOf where each = Path [AllIndices]

key :: String -> Path 'Optional (MapOf a) a
key k = Path [Key k]

index :: Natural -> Path 'Optional (ListOf a) a
index i = Path [Index i]

data Kind = Text | Number | Boolean | Record deriving (Eq, Show)
data Atom = Str String | Num Int | Bit Bool | Obj [Step] Atom deriving (Eq, Show)
data Term = Lit Atom | Read [Step] Kind | When [Step] Atom Term | Or Term Term
  deriving (Eq, Show)

class Scalar a where
  atom :: a -> Atom
  kind :: Proxy a -> Kind
instance Scalar Int where
  atom = Num
  kind _ = Number
instance Scalar String where
  atom = Str
  kind _ = Text
instance Scalar Bool where
  atom = Bit
  kind _ = Boolean

newtype Expr a = Expr Term
type role Expr nominal

lit :: Scalar a => a -> Expr a
lit a = Expr (Lit (atom a))

object :: Scalar a => Path 'One r a -> a -> Expr r
object (Path path) value = Expr (Lit (Obj path (atom value)))

from :: forall a. Scalar a => Path 'One Config a -> Expr a
from (Path path) = Expr (Read path (kind (Proxy @a)))

whenEq :: Scalar a => Path 'One Config a -> a -> Expr b -> Expr b
whenEq (Path path) value (Expr branch) = Expr (When path (atom value) branch)

infixr 3 `orElse`
orElse :: Expr a -> Expr a -> Expr a
orElse (Expr a) (Expr b) = Expr (Or a b)

data Order = Sorted | KeepFirst deriving (Eq, Ord, Show)
data Statement = Default [Step] Term | Singleton [Step] | Merge [Step] [Step] Order
  deriving (Eq, Show)

newtype Rule = Rule Statement

inspect :: Rule -> Statement
inspect (Rule r) = r

infix 1 `defaultsTo`
defaultsTo :: Path n Config a -> Expr a -> Rule
defaultsTo (Path p) (Expr e) = Rule (Default p e)

-- A virtual record is materialized only if one of its fields receives a value.
singleton :: Path 'One Config a -> Rule
singleton (Path p) = Rule (Singleton p)

mergeBy :: Path n Config (ListOf a) -> Path 'One a String -> Order -> Rule
mergeBy (Path path) (Path identity) order = Rule (Merge path identity order)
