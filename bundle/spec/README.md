# DAB initialization pilot

Edit [defaults](Rules/Defaults.hs), [merge keys](Rules/Merge.hs) or [variable priority](Rules/Variables.hs). The CLI still runs its existing initializer. The candidate runs on separate snapshots in tests. No workspace credentials, network lookups or LLM are needed for evaluation.

```sh
./task review-init -- -demo   # try 4 → 8 without editing the checkout
./task review-init            # compare edited rules with the Go currently on disk
./task generate-init          # test the candidate, then write the two Go files
./task check-init             # reject stale Go and run the reference checks
```

Run from the repo root with Go and GHC (tested with 9.6.6, bundled libraries only). The `generate` and `generate-check` tasks include the pilot. Ordinary Go builds and Go tests use the checked-in files.

## Read a rule

```haskell
#presets . #jobs_max_concurrent_runs
  `defaultsTo` whenEq (#bundle . #mode) "development" (lit 4)

#resources . #jobs . each . #max_concurrent_runs
  `defaultsTo` from (#presets . #jobs_max_concurrent_runs) `orElse` lit 1
```

- A destination is its own identity. `each` walks existing members. `key "each"` selects one map entry. `#each` selects a field. `index 0` selects a list element. Dots in keys are literal.
- Fill absent leaves only. Preserve `0`, `false`, `""` and empty collections. Never invent a job or schedule. `singleton #presets` allows the missing record to appear when a child gets a value.
- `from` reads the effective scalar. `orElse` falls through on absence. Wrong kinds and explicit null at the leaf fail. Whole-block references such as an unresolved schedule stay deferred until the block is concrete.
- `mergeBy` matches two resource layers by a concrete string key. Reject duplicates within one layer. Resolve list references at the consumer. `Sorted` orders by key. `KeepFirst` preserves first occurrence order.
- Variable source order is explicit. Only the winning lookup can request a reply. Zero matches, multiple matches or an unavailable provider fail with the winning origin. An empty file value masks a target lookup.

## Review a change

```diff
- config/dev preset=4 inherited=4 each=0 derived=0
+ config/dev preset=8 inherited=8 each=0 derived=0
- api/dev create=4 reset=4 posts=2
+ api/dev create=8 reset=8 posts=2
```

The [loader fixture](../phases/initplan_test.go) uses an include, a selected target, an explicit zero and an interpolated zero. Legacy development mode overwrites both zeros with 4. The candidate preserves both. [Jobs tests](../direct/dresources/initplan_test.go) inspect actual SDK requests to the local test server, including explicit job and preset zeros. The report covers those fixtures and fields only.

## Enforcement

1. [Schema](schema/main.go) reflects `config.Root` into temporary Haskell field instances. GHC checks names, collection shape and scalar types. [Negative cases](typecheck.go) include a misspelling, a wrong type, a missing selector and a wildcard scalar read.
2. [Planner](Compiler/Plan.hs) checks intersecting writers, parent replacement, cycles and unreachable fallbacks. Declaration order is irrelevant. Root dependencies run before collection walks.
3. [Code generation](Compiler/Go.hs) lowers the checked tree to [Go](../internal/initplan). The reference evaluator solves defaults by repeated substitution. A temporary Go overlay checks 51 trees and 972 variable cases, including lookup traces. An [independent test](../internal/initplan/coverage_test.go) catches deleted destinations.
4. [Issue 2436](../internal/initplan/overlay_test.go) reuses the original bundle. Patching the first shared task produces Medium/Small and Small/Small. Neither the variable nor the other consumer changes.

```sh
go test ./bundle/internal/initplan -run '^$' -bench BenchmarkApply -benchmem
go test ./bundle/phases ./bundle/direct/dresources -run '^TestInitPlan' -v
```

## Boundary

`Apply` takes a selected, resolved `dyn.Value`. It covers the 24 resource defaults, two development presets and plural trigger pause status. `Overlay` takes resource projections only and rejects nulls before merging. `Variable` takes five validated slots. Each entry point is independently callable.

The pilot reuses the loader and interpolation machinery. Raw nulls must be caught before normalization drops them. Enum strings, permissions, identity resolution, secrets, hooks, prefixes, validation and deployment remain outside the pilot. The local SDK tests establish request encoding only.
