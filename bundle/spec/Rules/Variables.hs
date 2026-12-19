module Rules.Variables (variable) where

import Language.Variables

variable :: BindingRule
variable = First
  { priority = [Flag, Env, File, Target, Base]
  , missing  = Fail VariableMissing
  , literal  = Yield
  , query    = Ask
      { unavailable = Fail LookupUnavailable
      , oneMatch    = Yield
      , otherCount  = Fail LookupCardinality
      }
  }
