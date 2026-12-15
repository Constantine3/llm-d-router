# llm-d-router v1.1.0 upgrade: base branch notes

Branch `upgrade/v1.1.0`, one merge commit of upstream `v1.1.0` (commit
`16d145f3078621f2ed4a7b795259be4692c58505`) into `llm-d-r` at `v1.0.0-blis.7`
(`fcc98f77f54ec41a28a8c2aaa1b0fd38d69fa67d`). Plan: inference-sim/inference-sim#3049.

This base resolves the conflicts and builds. It does not re-apply the hosting hooks that the
conflicted files carried. Each dropped hook has a `TODO(v1.1.0-hosting)` comment that names the
hook and its `v1.0.0-blis.7` file:line. The follow-up commits re-apply them as minimal in-place
edits in upstream's code (no hosted copies of upstream logic).

## How the base was made

```sh
cd /tmp/llmd-base                      # worktree of /tmp/llmd-fork, branch upgrade/v1.1.0 at fcc98f77
git -c merge.conflictstyle=diff3 merge --no-ff --no-commit v1.1.0
#  -> "Automatic merge failed; fix conflicts and then commit the result."  33 conflicts (MERGE_MSG)
```

Resolution rules:

- Trivial: keep both sides of an import-only conflict; take upstream for data-only conflicts.
- Moved: follow upstream's moves (`plugins/requestcontrol` -> `plugins/requesthandling`,
  `interface/requestcontrol` -> `interface/requesthandling`). Fork-only files land at the new
  path. An old-path file that upstream deleted and rewrote at the new path takes upstream's new
  file, as a semantic conflict does.
- Semantic: the file is upstream's v1.1.0 file byte for byte, plus `TODO(v1.1.0-hosting)`
  comments. This also drops the fork hunks that git merged cleanly in these files, so each file
  has one consistent state. Proof: for each of the 16 semantic files and the 3 rewritten moved
  files, `git diff -U0 v1.1.0 -- <file>` has 0 changed lines that are not comments (the one
  exception is a blank line before the TODO at the end of `requestcontrol/candidates.go`).
- Fork code that upstream's code broke: the smallest change that compiles, with a TODO.

Checks on the merged tree (all from `/tmp/llmd-base`, go1.27.4 darwin/arm64):

```text
$ go mod tidy -diff && echo TIDY_OK
TIDY_OK
$ go build ./... && echo BUILD_OK
BUILD_OK
$ go vet ./...; echo vet_exit=$?
vet_exit=0
$ go run ./hack/fork-policy toolchain
the go command is go1.27.4, not hack/fork-policy/toolchain go1.27.2: install exactly that version and set GOTOOLCHAIN=local (LIF-2)
exit status 1
```

`go vet ./...` covers every package, so no package is excluded. The toolchain check fails
because upstream v1.1.0 needs `go 1.27.4` (go.mod) and the fork pins go1.27.2. Area E owns that.

## The 33 conflicts

| # | File | Class | What was done | TODO left |
|---|---|---|---|---|
| 1 | `.github/workflows/ci-signed-commits.yaml` | trivial (delete/modify) | Kept deleted (`git rm`), as the fork deletes it | none |
| 2 | `go.mod` | trivial | Took upstream's versions (otel 1.47, x/crypto 0.58, x/net 0.62 direct, x/sys 0.50, ...). Kept the fork's addition: `golang.org/x/tools` as a direct dependency, at upstream's v0.51.0. Ran `go mod tidy` (go.sum). `go 1.27.4` is upstream's | none in code; toolchain is area E |
| 3 | `pkg/kvcache/backend.go` | trivial | Took upstream (adds `cpu_pinned`, `disk`, `external` tiers; the fork's `storage` line is in it) | none |
| 4 | `pkg/kvcache/prefix_match_test.go` | trivial | Took upstream (a superset of the fork's case) | none |
| 5 | `pkg/epp/handlers/response.go` | trivial (imports) | Kept both imports (`hosting`, `grpcframe`); gofmt order | none |
| 6 | `pkg/epp/requestcontrol/director.go` | trivial (imports) | Kept both imports. The cleanly merged hosted-inline hook in `HandleResponseBody` no longer compiled (v1.1.0 `runResponseBodyPlugins` takes scoped plugins): now passes `d.scopeResponseStreamingPlugins(...)` | `director.go:1065` |
| 7 | `.../requesthandling/dataproducer/tokenizer/vllm_http.go` | trivial (imports) | Kept both import sets. Second region: `hosting.Transport(&renderTraceTransport{base: transport})`, the fork hook around upstream's new wrapper | none |
| 8 | `.../requesthandling/dataproducer/approximateprefix/index_shape.go` | moved | Fork file kept at the new path, unchanged | none |
| 9 | `.../approximateprefix/index_shape_test.go` | moved | Fork test kept at the new path, unchanged | none |
| 10 | `.../requesthandling/dataproducer/preciseprefixcache/hosted.go` | moved | Kept at the new path; import path changed. Its ttlcache speculative store no longer fits v1.1.0's `kvcache.SpeculativeIndex`: removed it and the duplicate `parseSpeculativeTTL` (upstream has its own); `newHostedProducer` refuses `speculativeIndexing`; `expireSpeculative` is a no-op | `hosted.go:99`, `hosted.go:222` |
| 11 | `.../preciseprefixcache/hosted_test.go` | moved | Kept verbatim at the new path, excluded with `//go:build blis_v110_todo` (it tests the removed store and New's dropped hosted branch) | `hosted_test.go:1` |
| 12 | `.../requesthandling/screener/disaggregatedsetrollout/hosted.go` | moved | Fork file kept at the new path, unchanged | none |
| 13 | `.../disaggregatedsetrollout/sortedtotal.go` | moved | Fork file kept at the new path, unchanged; unused until the screener hook returns | covered by `screener.go:151` |
| 14 | `.../preciseprefixcache/prerequest_test.go` | moved (content) | Took upstream: its tests read v1.1.0's `p.speculative`; the fork's `specGet` adaptation (blis.7 `prerequest_test.go:112,137,171,197`) has nothing to read | covered by `hosted_test.go:1` |
| 15 | `plugins/requestcontrol/dataproducer/approximateprefix/plugin.go` | moved (modify/delete) | Old path removed; upstream rewrote the file at `requesthandling/.../plugin.go`, taken as is | `plugin.go:273`, `:321`, `:667` |
| 16 | `plugins/requestcontrol/dataproducer/preciseprefixcache/prerequest.go` | moved (modify/delete) | Same; new file taken as is | `prerequest.go:262` |
| 17 | `plugins/requestcontrol/dataproducer/preciseprefixcache/producer.go` | moved (modify/delete) | Same; new file taken as is | `producer.go:224`, `:412` |
| 18 | `cmd/epp/runner/runner.go` | semantic | Upstream file. `assemble_director.go` adjusted to compile (pool name and cross-replica scope args) | `runner.go:1276`, `:1464`; `assemble_director.go:63` |
| 19 | `pkg/epp/datalayer/collector.go` | semantic | Upstream file | `collector.go:156`; `collect_once.go:33` |
| 20 | `pkg/epp/datalayer/runtime.go` | semantic | Upstream file | `runtime.go:507` |
| 21 | `pkg/epp/datastore/datastore.go` | semantic | Upstream file | `datastore.go:375` |
| 22 | `pkg/epp/flowcontrol/controller/internal/processor.go` | semantic | Upstream file. Fork file `processor_hosted.go` (`waitForCleanup`) removed: it needs the dropped `cleanupDone` field, and hosting-lint refuses a build-tagged non-test file | `processor.go:72`, `:243`, `:775`, `:970` |
| 23 | `pkg/epp/flowcontrol/eviction/request_evictor.go` | semantic | Upstream file (`context.AfterFunc`) | `request_evictor.go:121`, `:139` |
| 24 | `.../datalayer/extractor/metrics/extractor.go` | semantic | Upstream file (`scrapeTime`) | `extractor.go:157` |
| 25 | `.../disaggregatedsetrollout/screener.go` | semantic | Upstream file. The fork's tests of the hook moved from `plugin_test.go` (now upstream's) to `hosted_pick_test.go`, build-tagged out | `screener.go:151`; `hosted_pick_test.go:1` |
| 26 | `.../scheduling/picker/common.go` | semantic | Upstream file (per-pool counters) | `common.go:50` |
| 27 | `.../scheduling/picker/maxscore/picker.go` | semantic | Upstream file | `picker.go:111` |
| 28 | `.../scheduling/picker/random/picker.go` | semantic | Upstream file (`p.rng`) | `picker.go:106` |
| 29 | `.../scheduling/picker/weightedrandom/picker.go` | semantic | Upstream file (`p.rng`, temperature) | `picker.go:196` |
| 30 | `pkg/epp/handlers/request.go` | semantic | Upstream file | `request.go:47`, `:149` |
| 31 | `pkg/epp/requestcontrol/candidates.go` | semantic | Upstream file; upstream deleted `CachedEndpointCandidates` | `candidates.go:168` |
| 32 | `pkg/epp/requestcontrol/plugin_executor.go` | semantic | Upstream file | `plugin_executor.go:103` |
| 33 | `pkg/epp/scheduling/scheduler_profile.go` | semantic | Upstream file (`datalayer.Scope` around the picker) | `scheduler_profile.go:380` |

Count: 7 trivial (1-7), 10 moved or renamed (8-17), 16 semantic (18-33).

### Other changes in the merge commit

- Path change in 12 fork files (`plugins/requestcontrol/` -> `plugins/requesthandling/`,
  `interface/requestcontrol` -> `interface/requesthandling`): `hack/hosting-lint/main.go`,
  `hack/hosting-lint/baseline.txt`, `pkg/embed/{approx_index.go,approx_index_test.go,config.go,constants_test.go,kvevents.go,route.go,router.go,support.go,support_test.go}`,
  `.../preciseprefixcache/hosted.go`. `reference-configs/policies.json` keeps its old paths: it
  cites upstream v1.0.0 sources and says so (area E).
- `cmd/epp/runner/assemble_director.go`: passes v1.1.0's new `crossReplicaScope` and pool-name
  arguments, read from `ds.PoolGet()`. TODO at line 63.
- `pkg/epp/framework/plugins/scheduling/filter/prefixcacheaffinity/hosted_test.go`: v1.1.0's
  `makeEndpoint` test helper gained an `uncached` argument; the fork test passes `-1` (not set),
  which is the v1.0.0 behavior. The assertions are unchanged.
- `pkg/epp/datalayer/collect_once.go`: TODO only (line 33).
- `hack/hosting-lint/budget.txt`: `upstream_base` moves to `16d145f3...` (policy step 3). The
  limit stays 610; area F decides.

### Fork code that is now dead until its hook returns

Checked with `grep` for non-test callers: `startHosted` (collector_hosted.go) 0, `sortedTotal`
(sortedtotal.go) 0, `newHostedProducer` (preciseprefixcache/hosted.go) 0, `picker.RandFor` removed
with upstream's common.go. `collectOnce` has 1 caller, `startHosted`.

## Every TODO

`git grep -n 'TODO(v1.1.0-hosting)'` (35 places; a TODO comment may span several lines):

```text
cmd/epp/runner/assemble_director.go:63: TODO(v1.1.0-hosting): v1.1.0 added the cross-replica scope and pool-name arguments below. This function is still a copy of runWithFileDiscovery (v1.1.0 runner.go), which drifted: it now also uses r.newRuntimeScheduler, errSchedulerConfigMissing, a wrapped stability error and provisionObjectiveBands. Re-apply the v1.0.0-blis.7 runner.go:1240-1243 hook (call assembleDirector from runWithFileDiscovery) so both paths run one implementation.
cmd/epp/runner/runner.go:1276: TODO(v1.1.0-hosting): pass fcregistry.WithRuntime(hosting.From(ctx)) to NewFlowRegistry (v1.0.0-blis.7 cmd/epp/runner/runner.go:52,1102).
cmd/epp/runner/runner.go:1464: TODO(v1.1.0-hosting): build the director through assembleDirector so pkg/embed runs this code, not a copy in assemble_director.go (v1.0.0-blis.7 cmd/epp/runner/runner.go:1240-1243).
pkg/epp/datalayer/collect_once.go:33: TODO(v1.1.0-hosting): this is a second copy of the dispatch loop in Collector.run (collector.go), and v1.1.0 changed that loop (intervalDispatcher, poll timing, PollStatus recording), so the copy no longer matches. Replace it with minimal in-place hooks in collector.go; the v1.0.0-blis.7 call site was pkg/epp/datalayer/collector.go:126.
pkg/epp/datalayer/collector.go:156: TODO(v1.1.0-hosting): route the poll loop through the runtime: v1.0.0-blis.7 called collectOnce here (pkg/epp/datalayer/collector.go:126); v1.1.0 added intervalDispatcher, poll timing (time.Now) and PollStatus recording, so collectOnce and startHosted must follow this loop.
pkg/epp/datalayer/runtime.go:507: TODO(v1.1.0-hosting): start the collector with collector.startHosted under a hosted runtime (v1.0.0-blis.7 pkg/epp/datalayer/runtime.go:32,490-496).
pkg/epp/datastore/datastore.go:375: TODO(v1.1.0-hosting): a hosted runtime lists endpoints in ID order, sorting the result of the sync.Map walk (v1.0.0-blis.7 pkg/epp/datastore/datastore.go:40,297-302); v1.1.0 caches the list as a versioned snapshot, so sort before it is cached.
pkg/epp/flowcontrol/controller/internal/processor.go:72: TODO(v1.1.0-hosting): Processor.hosted and Processor.cleanupDone fields, NewProcessor sets hosted (v1.0.0-blis.7 pkg/epp/flowcontrol/controller/internal/processor.go:33,74,117,164). Restore pkg/epp/flowcontrol/controller/internal/processor_hosted.go (waitForCleanup) from v1.0.0-blis.7 with them; it is removed on this base because it needs cleanupDone.
pkg/epp/flowcontrol/controller/internal/processor.go:243: TODO(v1.1.0-hosting): rt.Go for the sweep, rt.Park before the select, p.waitForCleanup(rt) for both p.wg.Wait calls in Run (v1.0.0-blis.7 pkg/epp/flowcontrol/controller/internal/processor.go:236-238,265-268,272,277).
pkg/epp/flowcontrol/controller/internal/processor.go:775: TODO(v1.1.0-hosting): defer p.cleanupDone.Store(true) and rt.Park before the select (v1.0.0-blis.7 pkg/epp/flowcontrol/controller/internal/processor.go:716,725,727).
pkg/epp/flowcontrol/controller/internal/processor.go:970: TODO(v1.1.0-hosting): when p.hosted, process the queues inline in iteration order (v1.0.0-blis.7 pkg/epp/flowcontrol/controller/internal/processor.go:948-955).
pkg/epp/flowcontrol/eviction/request_evictor.go:121: TODO(v1.1.0-hosting): DispatchTime from hosting.Now(ctx) (v1.0.0-blis.7 pkg/epp/flowcontrol/eviction/request_evictor.go:124).
pkg/epp/flowcontrol/eviction/request_evictor.go:139: TODO(v1.1.0-hosting): v1.0.0-blis.7 ran this cleanup on rt.Go with rt.Park (pkg/epp/flowcontrol/eviction/request_evictor.go:137-142); v1.1.0 uses context.AfterFunc, whose callback runs on its own goroutine: route it through the runtime.
pkg/epp/framework/plugins/datalayer/extractor/metrics/extractor.go:157: TODO(v1.1.0-hosting): scrapeTime from hosting.Now(ctx); v1.0.0-blis.7 set clone.UpdateTime = hosting.Now(ctx) (pkg/epp/framework/plugins/datalayer/extractor/metrics/extractor.go:30,230).
pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/plugin.go:273: TODO(v1.1.0-hosting): start with hosting.From(ctx).Go (v1.0.0-blis.7 pkg/epp/framework/plugins/requestcontrol/dataproducer/approximateprefix/plugin.go:30,192).
pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/plugin.go:321: TODO(v1.1.0-hosting): ticker from rt.Clock().NewTicker, rt.Park before the select, case <-ticker.C() (v1.0.0-blis.7 pkg/epp/framework/plugins/requestcontrol/dataproducer/approximateprefix/plugin.go:199-208).
pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/plugin.go:667: TODO(v1.1.0-hosting): p.wg.Add(1) and hosting.From(ctx).Go with defer p.wg.Done() (v1.0.0-blis.7 pkg/epp/framework/plugins/requestcontrol/dataproducer/approximateprefix/plugin.go:310-312).
pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/hosted.go:99: TODO(v1.1.0-hosting): v1.1.0 replaced the producer's ttlcache speculative entries with kvcache.SpeculativeIndex (producer.go New: NewSpeculativeIndex, SetSpeculativeIndex and `go speculative.Run(ctx)`). The hosted TTL store (v1.0.0-blis.7 preciseprefixcache/hosted.go:43-56,119-127,139-141,257-408) no longer fits and is removed; host kvcache.SpeculativeIndex on the runtime clock, then accept speculativeIndexing here. newHostedProducer is also a second copy of New, which the hosting rule forbids: fold it into New as minimal in-place hooks.
pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/hosted.go:222: TODO(v1.1.0-hosting): a no-op until kvcache.SpeculativeIndex expires on the runtime clock; the v1.0.0-blis.7 body is preciseprefixcache/hosted.go:257-263.
pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/hosted_test.go:1: TODO(v1.1.0-hosting): excluded from the build on the v1.1.0 base. It tests the hosted producer and its ttlcache speculative store (v1.0.0-blis.7 preciseprefixcache/hosted_test.go), which v1.1.0's kvcache.SpeculativeIndex replaced, and New's hosted branch (v1.0.0-blis.7 preciseprefixcache/producer.go:186-188), which is not re-applied yet. Remove the constraint when both are re-applied; do not delete these tests.
pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/prerequest.go:262: TODO(v1.1.0-hosting): call p.expireSpeculative() here (v1.0.0-blis.7 pkg/epp/framework/plugins/requestcontrol/dataproducer/preciseprefixcache/prerequest.go:260). The speculativeStore return type of buildSpeculativeCache (prerequest.go:198) is gone with v1.1.0 kvcache.SpeculativeIndex.
pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/producer.go:224: TODO(v1.1.0-hosting): under a hosted runtime return newHostedProducer (hosted.go) (v1.0.0-blis.7 pkg/epp/framework/plugins/requestcontrol/dataproducer/preciseprefixcache/producer.go:37,186-188). v1.1.0 also starts `go indexer.Run` and `go speculative.Run` below.
pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/producer.go:412: TODO(v1.1.0-hosting): call p.expireSpeculative() first (v1.0.0-blis.7 pkg/epp/framework/plugins/requestcontrol/dataproducer/preciseprefixcache/producer.go:349). The speculativeStore field (producer.go:107) is gone: v1.1.0 uses kvcache.SpeculativeIndex.
pkg/epp/framework/plugins/requesthandling/screener/disaggregatedsetrollout/hosted_pick_test.go:1: TODO(v1.1.0-hosting): excluded from the build on the v1.1.0 base. These are the fork's tests of the pickWeightedRevision hosted-sum hook (v1.0.0-blis.7 disaggregatedsetrollout/screener.go:81,198,209-211, tests at v1.0.0-blis.7 disaggregatedsetrollout/plugin_test.go:401-475), moved here from plugin_test.go, which is upstream's again (TestPickWeightedRevision is renamed TestPickWeightedRevisionHosted to avoid upstream's copy). Remove the constraint when the hook is re-applied.
pkg/epp/framework/plugins/requesthandling/screener/disaggregatedsetrollout/screener.go:151: TODO(v1.1.0-hosting): draw from hosting.From(ctx).Rand(PluginType) and pass hosted to pickWeightedRevision, which sums with sortedTotal when hosted (v1.0.0-blis.7 pkg/epp/framework/plugins/requestcontrol/screener/disaggregatedsetrollout/screener.go:26,81,198,209-211). Restore hosted_pick_test.go (build-tagged out) with it.
pkg/epp/framework/plugins/scheduling/picker/common.go:50: TODO(v1.1.0-hosting): lockedRand.rand as an interface fed by the runtime, and RandFor(ctx) returning a per-runtime source from rt.Rand("picker") (v1.0.0-blis.7 pkg/epp/framework/plugins/scheduling/picker/common.go:27,33,49-53,94-105). v1.1.0 added per-pool counters (NextCounter(poolKey)).
pkg/epp/framework/plugins/scheduling/picker/maxscore/picker.go:111: TODO(v1.1.0-hosting): use picker.RandFor(ctx) instead of picker.PickerRand (v1.0.0-blis.7 pkg/epp/framework/plugins/scheduling/picker/maxscore/picker.go:108).
pkg/epp/framework/plugins/scheduling/picker/random/picker.go:106: TODO(v1.1.0-hosting): shuffle with picker.RandFor(ctx) (v1.0.0-blis.7 pkg/epp/framework/plugins/scheduling/picker/random/picker.go:95-97); v1.1.0 added a per-plugin p.rng. Shuffle to ensure uniform random selection.
pkg/epp/framework/plugins/scheduling/picker/weightedrandom/picker.go:196: TODO(v1.1.0-hosting): draw from picker.RandFor(ctx) (v1.0.0-blis.7 pkg/epp/framework/plugins/scheduling/picker/weightedrandom/picker.go:139); v1.1.0 added p.rng and temperature.
pkg/epp/handlers/request.go:47: TODO(v1.1.0-hosting): RequestReceivedTimestamp from hosting.Now(ctx) (v1.0.0-blis.7 pkg/epp/handlers/request.go:35,41).
pkg/epp/handlers/request.go:149: TODO(v1.1.0-hosting): a hosted router refuses bodyless requests, since GetRandomEndpoint draws from the process-wide source (v1.0.0-blis.7 pkg/epp/handlers/request.go:73-75).
pkg/epp/requestcontrol/candidates.go:168: TODO(v1.1.0-hosting): v1.1.0 deleted CachedEndpointCandidates, whose TTL and cleanup ran on the runtime clock and rt.Every (v1.0.0-blis.7 pkg/epp/requestcontrol/candidates.go:32,202,222,226,241,252,265,323). Nothing to re-apply here; check that no v1.1.0 replacement caches on the wall clock.
pkg/epp/requestcontrol/director.go:1065: TODO(v1.1.0-hosting): v1.1.0 scopes the streaming plugins once per request (the queue's q.plugins); this scopes them per chunk. Re-apply the hook so the scope is built once (v1.0.0-blis.7 requestcontrol/director.go:648-650).
pkg/epp/requestcontrol/plugin_executor.go:103: TODO(v1.1.0-hosting): rt.WithTimeout, rt.Go for the producer goroutine and rt.Park before the select (v1.0.0-blis.7 pkg/epp/requestcontrol/plugin_executor.go:28,101-111).
pkg/epp/scheduling/scheduler_profile.go:380: TODO(v1.1.0-hosting): under a hosted runtime, sort scoredEndpoints by ID and shuffle with rt.Rand("scheduler-map-order") before the picker (v1.0.0-blis.7 pkg/epp/scheduling/scheduler_profile.go:23,33,363-370); v1.1.0 builds endpoints and storage in parallel, so permute them together.
```

## hosting-lint

`go run ./hack/hosting-lint` exits 1. Full output, unchanged:

<details><summary>go run ./hack/hosting-lint (297 lines)</summary>

```text
hosting-lint: note: 45 baseline entries no longer match a use (stale; regenerate with -update):
  pkg/common/request/tokens.go:referencesFile range-map: "for _, nested := range t {" (baseline 1, found 0)
  pkg/epp/config/loader/defaults.go:ensureSchedulingLayer range-map: "for _, p := range allPlugins {" (baseline 1, found 0)
  pkg/epp/config/loader/defaults.go:ensureSchedulingLayer range-map: "for name, p := range allPlugins {" (baseline 2, found 0)
  pkg/epp/datastore/datastore.go:datastore.Clear sync.Map.Range: "ds.pods.Range(func(_, v any) bool {" (baseline 1, found 0)
  pkg/epp/datastore/datastore.go:datastore.PodList sync.Map.Range: "ds.pods.Range(func(k, v any) bool {" (baseline 1, found 0)
  pkg/epp/flowcontrol/contracts/mocks/mocks.go:MockManagedQueue.ByteSize range-map: "for _, item := range m.items {" (baseline 1, found 0)
  pkg/epp/flowcontrol/contracts/mocks/mocks.go:MockManagedQueue.Cleanup range-map: "for handle, item := range m.items {" (baseline 1, found 0)
  pkg/epp/flowcontrol/contracts/mocks/mocks.go:MockManagedQueue.Drain range-map: "for _, item := range m.items {" (baseline 1, found 0)
  pkg/epp/flowcontrol/contracts/mocks/mocks.go:MockManagedQueue.Peek range-map: "for _, item := range m.items {" (baseline 1, found 0)
  pkg/epp/flowcontrol/controller/internal/item.go:FlowItem.finalizeInternal time.Since: "duration := time.Since(fi.enqueueTime)" (baseline 1, found 0)
  pkg/epp/flowcontrol/controller/internal/processor.go:Processor.dispatchCycle time.Now: "dispatchCycleStart := time.Now()" (baseline 1, found 0)
  pkg/epp/flowcontrol/controller/internal/processor.go:Processor.dispatchCycle time.Since: "metrics.RecordFlowControlDispatchCycleDuration(time.Since(dispatchCycleStart))" (baseline 1, found 0)
  pkg/epp/flowcontrol/controller/internal/processor.go:Processor.enqueue time.Now: "startTime := time.Now()" (baseline 1, found 0)
  pkg/epp/flowcontrol/controller/internal/processor.go:Processor.enqueue time.Since: "metrics.RecordFlowControlRequestEnqueueDuration(key.ID, priorityStr, outcomeStr, time.Since(startTime))" (baseline 1, found 0)
  pkg/epp/framework/interface/datalayer/registry.go:Registry.Keys range-map: "for k := range r.types {" (baseline 1, found 0)
  pkg/epp/framework/interface/requesthandling/types.go:GenerateRequest.String range-map: "for k := range r.Features.MMHashes {" (baseline 1, found 0)
  pkg/epp/framework/interface/requesthandling/types.go:GenerateRequest.setGenerateRequestFeatures range-map: "for modality, placeholders := range features.MMPlaceholders {" (baseline 1, found 0)
  pkg/epp/framework/observability/multimodal/multimodal.go:Summary range-map: "for m := range seen {" (baseline 1, found 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/redis/redis_syncer.go:RedisSyncer.get time.Now: "if !entry.expiresAt.After(time.Now()) {" (baseline 1, found 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/redis/redis_syncer.go:RedisSyncer.set maps.Keys: "for _, field := range slices.Sorted(maps.Keys(raw)) {" (baseline 1, found 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/redis/redis_syncer.go:RedisSyncer.set time.Now: "now := time.Now()" (baseline 1, found 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload/producer.go:InFlightLoadProducer.ResponseBody range-map: "for profileName, profileResult := range result.ProfileResults {" (baseline 1, found 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/latencyobserver/flush.go:Observer.Dispatch time.Now: "p.publish(ctx, id, p.stateFor(id), time.Now())" (baseline 1, found 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/prerequest.go:buildSpeculativeCache go-statement: "go cache.Start()" (baseline 1, found 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/prerequest.go:buildSpeculativeCache go-statement: "go func() {" (baseline 1, found 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/prerequest.go:buildSpeculativeCache ttlcache.Cache.Start: "go cache.Start()" (baseline 1, found 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/prerequest.go:buildSpeculativeCache ttlcache.New: "cache := ttlcache.New[string, *speculativeEntries](" (baseline 1, found 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/producer.go:Producer.produceFromBlockKeys range-map: "for pod, m := range promptMatches {" (baseline 2, found 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/sessionstate/registry.go:SessionStateRegistry.EvictIdle range-map: "for identity, record := range r.sessions {" (baseline 1, found 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/sessionstate/registry.go:SessionStateRegistry.GetState time.Now: "now := time.Now()" (baseline 1, found 0)
  pkg/epp/framework/plugins/requesthandling/parsers/anthropic/anthropic.go:AnthropicParser.ParseResponse range-map: "for k, v := range headers {" (baseline 1, found 0)
  pkg/epp/framework/plugins/scheduling/picker/common.go:RandFor picker.PickerRand: "return PickerRand" (baseline 1, found 0)
  pkg/epp/handlers/request.go:unsetRoutingHeaders range-map: "for key := range request.InternalRoutingHeaders {" (baseline 1, found 0)
  pkg/epp/handlers/request.go:unsetRoutingHeaders range-map: "for key := range request.ScreeningHeaders {" (baseline 1, found 0)
  pkg/epp/handlers/response.go:StreamingServer.HandleResponseBody time.Since: "metrics.RecordPluginProcessingLatency(fwkrh.ResponseParsingExtensionPoint, parser.TypedName().Type, parser.TypedName().Name, time.Since(before))" (baseline 1, found 0)
  pkg/epp/requestcontrol/candidates.go:CachedEndpointCandidates.cleanup range-map: "for key, entry := range c.cache {" (baseline 1, found 0)
  pkg/epp/requestcontrol/director.go:Director.runAdmissionPlugins time.Since: "metrics.RecordPluginProcessingLatency(fwkrc.AdmissionExtensionPoint, name.Type, name.Name, time.Since(before))" (baseline 1, found 0)
  pkg/epp/requestcontrol/director.go:Director.runPreRequestPlugins time.Since: "metrics.RecordPluginProcessingLatency(fwkrc.PreRequestExtensionPoint, name.Type, name.Name, time.Since(before))" (baseline 1, found 0)
  pkg/epp/requestcontrol/director.go:Director.runRequestHeaderProcessors time.Since: "metrics.RecordPluginProcessingLatency(fwkrc.RequestHeaderExtensionPoint, name.Type, name.Name, time.Since(before))" (baseline 1, found 0)
  pkg/epp/requestcontrol/director.go:Director.runResponseBodyPlugins time.Since: "metrics.RecordPluginProcessingLatency(fwkrc.ResponseStreamingExtensionPoint, name.Type, name.Name, time.Since(before))" (baseline 1, found 0)
  pkg/epp/requestcontrol/director.go:Director.runResponseHeaderPlugins time.Since: "metrics.RecordPluginProcessingLatency(fwkrc.ResponseReceivedExtensionPoint, name.Type, name.Name, time.Since(before))" (baseline 1, found 0)
  pkg/epp/requestcontrol/plugin_executor.go:runProducers time.Since: "metrics.RecordPluginProcessingLatency(fwkrc.DataProducerExtensionPoint, plugin.TypedName().Type, plugin.TypedName().Name, time.Since(before))" (baseline 1, found 0)
  pkg/epp/util/testing/wrappers.go:InferencePoolWrapper.Selector range-map: "for k, v := range selector {" (baseline 1, found 0)
  pkg/kvcache/kvblock/in_memory.go:InMemoryIndex.Add range-map: "for ek, rks := range mappings {" (baseline 1, found 0)
  pkg/kvevents/zmq_subscriber.go:zmqSubscriber.fetchSnapshot context.WithTimeout: "ctx, cancel := context.WithTimeout(ctx, snapshotTimeout)" (baseline 1, found 0)
hosting-lint: new direct clock, timer, goroutine, randomness, map-order or HTTP use on a router path.
Route it through hosting.Runtime (pkg/common/hosting). If it cannot affect a routing decision,
or runs only in a plugin the embedder refuses, annotate the line //blis:wallclock-ok or add it
to the baseline on review (go run ./hack/hosting-lint -update).
  cmd/epp/runner/config_reload.go:Runner.runConfigWatcher time.Now: "started := time.Now()" (1 use(s), baseline 0)
  cmd/epp/runner/config_reload.go:Runner.runConfigWatcher time.Since: "\"duration\", time.Since(started), \"contentHash\", hash, \"scheduler-config\", schedulerConfig)" (1 use(s), baseline 0)
  cmd/epp/runner/config_reload.go:Runner.runConfigWatcher time.Since: "logger.Error(attempt.Err, \"config reload failed\", \"result\", result, \"generation\", reloadable.Generation(), \"duration\", time.Since(started))" (1 use(s), baseline 0)
  cmd/epp/runner/config_reload.go:Runner.runConfigWatcher time.Since: "logger.Error(buildErr, \"config reload failed\", \"result\", result, \"generation\", reloadable.Generation(), \"duration\", time.Since(started), \"contentHash\", hash)" (1 use(s), baseline 0)
  cmd/epp/runner/runner.go:Runner.parseConfigurationPhaseTwo range-map: "for name, phase := range producerPhases {" (1 use(s), baseline 0)
  pkg/common/grpc/grpctest/grpctest.go:StartGRPCServer go-statement: "go func() { _ = srv.Serve(ln) }()" (1 use(s), baseline 0)
  pkg/common/grpc/protoscan/struct.go:AppendStruct range-map: "for k, v := range m {" (1 use(s), baseline 0)
  pkg/common/grpc/protoscan/struct.go:sizeStruct range-map: "for k, v := range m {" (1 use(s), baseline 0)
  pkg/common/observability/logging/stdout.go:newNonBlockingWriter go-statement: "go w.run()" (1 use(s), baseline 0)
  pkg/common/observability/logging/stdout.go:nonBlockingWriter.flush time.NewTimer: "timer := time.NewTimer(timeout)" (1 use(s), baseline 0)
  pkg/common/observability/logging/stdout.go:nonBlockingWriter.reportDropped time.Now: "otelTimestampKey: time.Now().UTC().Format(time.RFC3339Nano)," (1 use(s), baseline 0)
  pkg/common/observability/metrics/cardinality.go:SetFairnessIDLabelLimit range-map: "for id := range fairnessPins {" (1 use(s), baseline 0)
  pkg/common/request/body.go:DecodeRequestBody range-map: "for k, v := range fields {" (1 use(s), baseline 0)
  pkg/common/request/tokens.go:ReferencesFile range-map: "for _, nested := range t {" (1 use(s), baseline 0)
  pkg/epp/config/file_watcher.go:FileWatcher.Run time.NewTicker: "poll := time.NewTicker(w.poll)" (1 use(s), baseline 0)
  pkg/epp/config/file_watcher.go:FileWatcher.Run time.NewTimer: "timer = time.NewTimer(w.debounce)" (1 use(s), baseline 0)
  pkg/epp/config/loader/configloader.go:checkCoordination maps.Keys: "for _, name := range slices.Sorted(maps.Keys(plugins)) {" (1 use(s), baseline 0)
  pkg/epp/config/loader/defaults.go:ensureSchedulingLayerWithRegistration range-map: "for _, p := range allPlugins {" (1 use(s), baseline 0)
  pkg/epp/config/loader/defaults.go:ensureSchedulingLayerWithRegistration range-map: "for name, p := range allPlugins {" (1 use(s), baseline 0)
  pkg/epp/config/loader/reload.go:validateReloadProfileChanges range-map: "for name := range candidateNames {" (1 use(s), baseline 0)
  pkg/epp/datalayer/collector.go:Collector.run context.WithTimeout: "dispCtx, cancel := context.WithTimeout(ctx, defaultCollectionTimeout)" (1 use(s), baseline 0)
  pkg/epp/datalayer/collector.go:Collector.run time.Now: "end := time.Now()" (1 use(s), baseline 0)
  pkg/epp/datalayer/collector.go:Collector.run time.Now: "start := time.Now()" (1 use(s), baseline 0)
  pkg/epp/datalayer/cross_replica_importer.go:importWorker.run time.NewTimer: "timer = time.NewTimer(wait)" (1 use(s), baseline 0)
  pkg/epp/datalayer/cross_replica_importer.go:importWorker.run time.Now: "endpointID, job, wait := w.take(time.Now())" (1 use(s), baseline 0)
  pkg/epp/datalayer/cross_replica_importer.go:importWorker.runJob time.Now: "job.notBefore = time.Now().Add(job.backoff)" (1 use(s), baseline 0)
  pkg/epp/datalayer/cross_replica_importer.go:importWorker.take range-map: "for endpointID, job := range w.pending {" (1 use(s), baseline 0)
  pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.beginDelete go-statement: "go func() {" (1 use(s), baseline 0)
  pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.beginDelete sync.WaitGroup.Wait: "gen.running.Wait()" (1 use(s), baseline 0)
  pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.beginDelete time.After: "case <-time.After(p.publishTimeout):" (1 use(s), baseline 0)
  pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.enqueueImports range-map: "for key, gen := range gens {" (1 use(s), baseline 0)
  pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.publishAll time.Now: "cycle.record(time.Now())" (1 use(s), baseline 0)
  pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.publishAll time.Now: "start := time.Now()" (1 use(s), baseline 0)
  pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.publishAll time.Since: "metrics.RecordCrossReplicaPublishCycle(time.Since(start))" (1 use(s), baseline 0)
  pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.publishBatch range-map: "for endpointID, err := range failures {" (1 use(s), baseline 0)
  pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.publishBatch sync.WaitGroup.Go: "wg.Go(func() {" (1 use(s), baseline 0)
  pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.publishBatch sync.WaitGroup.Wait: "wg.Wait()" (1 use(s), baseline 0)
  pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.reconcileRemoved context.WithTimeout: "deleteCtx, cancel := context.WithTimeout(ctx, p.publishTimeout)" (1 use(s), baseline 0)
  pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.reconcileRemoved range-map: "for endpointID, err := range failures {" (1 use(s), baseline 0)
  pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.reconcileRemoved sync.WaitGroup.Go: "wg.Go(func() {" (1 use(s), baseline 0)
  pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.reconcileRemoved sync.WaitGroup.Wait: "wg.Wait()" (1 use(s), baseline 0)
  pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.start go-statement: "go w.run(ctx, logger)" (1 use(s), baseline 0)
  pkg/epp/datalayer/cross_replica_publisher.go:publishCycle.addBatch range-map: "for _, err := range failures {" (1 use(s), baseline 0)
  pkg/epp/datalayer/cross_replica_publisher.go:publishCycle.record range-map: "for stateKey, r := range c.results {" (1 use(s), baseline 0)
  pkg/epp/datalayer/data_graph.go:CreateMissingDataProducers range-map: "for defaultKey, d := range defaulted {" (1 use(s), baseline 0)
  pkg/epp/datalayer/data_graph.go:CreateMissingDataProducers range-map: "for key := range producer.Produces() {" (1 use(s), baseline 0)
  pkg/epp/datalayer/data_graph.go:CreateMissingDataProducers range-map: "for key, consumerName := range missingKeys {" (2 use(s), baseline 1)
  pkg/epp/datalayer/producer_phase.go:ResolveDataProducerPhases range-map: "for key := range keys {" (1 use(s), baseline 0)
  pkg/epp/datalayer/producer_phase.go:ResolveDataProducerPhases range-map: "for key := range producer.Produces() {" (1 use(s), baseline 0)
  pkg/epp/datalayer/runtime.go:Runtime.Start range-map: "for _, d := range r.dispatchers.Dispatchers() {" (1 use(s), baseline 0)
  pkg/epp/datastore/datastore.go:datastore.Clear sync.Map.Range: "ds.pods.Range(func(k, _ any) bool {" (1 use(s), baseline 0)
  pkg/epp/datastore/datastore.go:datastore.podsSnapshotCurrent sync.Map.Range: "ds.pods.Range(func(_, v any) bool {" (1 use(s), baseline 0)
  pkg/epp/flowcontrol/controller/controller.go:NewFlowController go-statement: "go publisher.Run(fc.parentCtx)" (1 use(s), baseline 0)
  pkg/epp/flowcontrol/controller/internal/drain.go:drainEstimator.syncBusy range-map: "for p := range e.perBand {" (1 use(s), baseline 0)
  pkg/epp/flowcontrol/controller/internal/item.go:NewItem clock.RealClock: "clk = clock.RealClock{}" (1 use(s), baseline 0)
  pkg/epp/flowcontrol/controller/internal/processor.go:Processor.Run go-statement: "go p.runCleanupSweep(ctx)" (1 use(s), baseline 0)
  pkg/epp/flowcontrol/controller/internal/processor.go:Processor.Run sync.WaitGroup.Wait: "p.wg.Wait()" (2 use(s), baseline 0)
  pkg/epp/flowcontrol/crossreplica/cross_replica_publisher.go:Publisher.publish context.WithTimeout: "setCtx, cancel := context.WithTimeout(ctx, p.publishTimeout)" (1 use(s), baseline 0)
  pkg/epp/flowcontrol/crossreplica/cross_replica_publisher.go:Publisher.publish range-map: "for id, err := range batch.SetBatch(ctx, src.spec, ids, p.publishTimeout) {" (1 use(s), baseline 0)
  pkg/epp/flowcontrol/crossreplica/cross_replica_publisher.go:Publisher.publishAll context.WithTimeout: "readCtx, cancel := context.WithTimeout(ctx, p.publishTimeout)" (1 use(s), baseline 0)
  pkg/epp/flowcontrol/eviction/request_evictor.go:RequestEvictor.PreRequest time.Now: "DispatchTime: time.Now()," (1 use(s), baseline 0)
  pkg/epp/flowcontrol/registry/registry.go:FlowRegistry.gcFlows go-statement: "go func() {" (1 use(s), baseline 0)
  pkg/epp/framework/common/observability/multimodal/multimodal.go:Summary range-map: "for m := range seen {" (1 use(s), baseline 0)
  pkg/epp/framework/common/request/types.go:GenerateRequest.String range-map: "for k := range r.Features.MMHashes {" (1 use(s), baseline 0)
  pkg/epp/framework/common/request/types.go:GenerateRequest.setGenerateRequestFeatures range-map: "for modality, placeholders := range features.MMPlaceholders {" (1 use(s), baseline 0)
  pkg/epp/framework/interface/datalayer/attributemap.go:overlayAttributes.Clone range-map: "for k, v := range st.overlay {" (1 use(s), baseline 0)
  pkg/epp/framework/interface/datalayer/attributemap.go:overlayAttributes.Keys range-map: "for k := range st.overlay {" (1 use(s), baseline 0)
  pkg/epp/framework/interface/datalayer/registry.go:Registry.Keys range-map: "for k := range r.entries {" (1 use(s), baseline 0)
  pkg/epp/framework/interface/datalayer/scalar_samples.go:ScalarSample.FreshWithin time.Since: "return !s.ScrapeTime.IsZero() && time.Since(s.ScrapeTime) <= maxAge" (1 use(s), baseline 0)
  pkg/epp/framework/interface/datalayer/scalar_samples.go:ScalarSamples.String time.Now: "now := time.Now()" (1 use(s), baseline 0)
  pkg/epp/framework/interface/plugin/plugins.go:MatchKeyValues range-map: "for k := range expected {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.SetBatch time.Now: "now := time.Now()" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.Start go-statement: "go func() { _ = s.server.Serve(s.listener) }()" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.Start go-statement: "go s.maintain()" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.apply range-map: "for endpointID, raw := range accepted {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.apply range-map: "for endpointID, raw := range env.Values {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.close range-map: "for id, link := range s.links {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.dial go-statement: "go s.send(ctx, link)" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.enqueue time.Now: "s.lastSend.Store(time.Now().UnixNano())" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.expire range-map: "for endpointID, byReplica := range byEndpoint {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.expire range-map: "for key, byEndpoint := range s.received {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.expire range-map: "for replica, peer := range s.peers {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.expire range-map: "for replica, rv := range byReplica {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.maintain time.NewTicker: "ticker := time.NewTicker(maintenanceInterval)" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.maintain time.Now: "now := time.Now()" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.receive time.Now: "s.apply(fwkdl.StateKey(env.Key), env, time.Now())" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.reconcileLinks maps.Values: "list := slices.Collect(maps.Values(s.links))" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.reconcileLinks range-map: "for id, address := range desired {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.reconcileLinks range-map: "for id, link := range s.links {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.recordSent range-map: "for endpointID, data := range values {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.refreshAggregateLocked maps.Keys: "for _, replica := range slices.Sorted(maps.Keys(byReplica)) {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.resendAll range-map: "for _, sent := range s.sent {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.resendAll range-map: "for _, sv := range sent {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.send time.After: "case <-time.After(redialMaxDelay):" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.sendValues range-map: "for endpointID := range values {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.sendValues range-map: "for endpointID, data := range values {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.stream go-statement: "go func() { ended <- stream.RecvMsg(new([]byte)) }()" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.stream time.Now: "defer func() { link.downSince.Store(time.Now().UnixNano()) }()" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:newP2PSyncer uuid.NewString: "replicaID: podName + \"-\" + uuid.NewString()," (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/redis/redis_syncer.go:RedisSyncer.SetBatch context.WithTimeout: "chunkCtx, cancel := context.WithTimeout(ctx, timeout)" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/redis/redis_syncer.go:RedisSyncer.SetBatch sync.WaitGroup.Go: "wg.Go(func() {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/redis/redis_syncer.go:RedisSyncer.SetBatch sync.WaitGroup.Wait: "wg.Wait()" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/cross_plugin/redis/redis_syncer.go:RedisSyncer.cachePeerAggregate maps.Keys: "fields := slices.Sorted(maps.Keys(raw))" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/extractor/attribute/producer.go:Producer.Extract range-map: "for key, attr := range p.byKey {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/extractor/metrics/extractor.go:Extractor.Extract time.Now: "scrapeTime := time.Now()" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/extractor/metrics/multicluster.go:MultiClusterMetricsExtractor.flowControl range-map: "for p := range active {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/extractor/metrics/multicluster.go:MultiClusterMetricsExtractor.flowControl range-map: "for p := range growth {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/extractor/metrics/multicluster.go:MultiClusterMetricsExtractor.flowControl range-map: "for p := range pool.bands {" (2 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/extractor/metrics/multicluster.go:MultiClusterMetricsExtractor.flowControl range-map: "for p, n := range held {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/extractor/metrics/multicluster.go:MultiClusterMetricsExtractor.prune range-map: "for other, at := range e.seen {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/extractor/metrics/multicluster.go:NewMultiClusterMetricsExtractor time.Now: "now: time.Now," (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/extractor/metrics/spec.go:Spec.labelsMatch range-map: "for name, value := range spec.NotLabels {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/source/http/datasource.go:HTTPDataSource.Start go-statement: "go func() {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/source/kvevents/source.go:New go-statement: "go func() {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/source/kvevents/source.go:Source.Reset range-map: "for i := range targets {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/datalayer/source/metrics/familycache.go:familyCache.parse range-map: "for name, family := range cached {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/flowcontrol/fairness/weightedfairshare/weightedfairshare.go:Config.validate range-map: "for id, w := range c.FlowWeights {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/flowcontrol/fairness/weightedfairshare/weightedfairshare.go:WeightedFairShareFairnessPolicyFactory range-map: "for id := range cfg.FlowWeights {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/flowcontrol/fairness/weightedfairshare/weightedfairshare.go:weightedFairShare.Pick time.Now: "now := time.Now()" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/flowcontrol/fairness/weightedfairshare/weightedfairshare.go:weightedFairShare.ResponseBody time.Now: "vs := p.stateFor(key).charge(cost/p.weightFor(key), time.Now())" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/flowcontrol/fairness/weightedfairshare/weightedfairshare.go:weightedFairShare.prune sync.Map.Range: "p.state.Range(func(key, value any) bool {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/flowcontrol/usagelimits/peerdemand/policy.go:New clock.RealClock: "p.setClock(clock.RealClock{})" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/admitter/prefixcacheaware/plugin.go:mergeDetectorDeps range-map: "for key, value := range child.Optional {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/admitter/prefixcacheaware/plugin.go:mergeDetectorDeps range-map: "for key, value := range child.Required {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/continuation.go:dataProducer.indexContinuation sync.WaitGroup.Go: "p.wg.Go(func() {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/plugin.go:dataProducer.CleanUpInactivePods time.NewTicker: "ticker := time.NewTicker(podActiveCheckInterval)" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/plugin.go:dataProducer.PreRequest sync.WaitGroup.Go: "p.wg.Go(func() {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/plugin.go:mergedKeySet.pruneAndDiff range-map: "for k := range active {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/plugin.go:mergedKeySet.pruneAndDiff range-map: "for k := range s.keys {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/plugin.go:newDataProducer go-statement: "go p.CleanUpInactivePods(ctx, handle)" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload/kvevents.go:InFlightLoadProducer.onPrefillComplete range-map: "for profileName, profileResult := range result.ProfileResults {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload/kvevents.go:InFlightLoadProducer.watchPrefill range-map: "for profileName, endpoint := range targets {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload/kvevents.go:prefillWatch.lookup range-map: "for _, pending := range requests {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload/kvevents.go:sessionStamp range-map: "for key, value := range request.Headers {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload/producer.go:InFlightLoadProducer.CrossReplicaState time.Now: "CompletionsPerSecond: p.completionTracker.rate(endpointID, time.Now())," (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload/producer.go:InFlightLoadProducer.Extract time.Now: "CompletionsPerSecond: window.rate(time.Now())," (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload/producer.go:InFlightLoadProducer.ResponseBody time.Now: "p.completionTracker.record(eid, time.Now())" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload/producer.go:InFlightLoadProducer.recordEndOfStreamCompletions range-map: "for profileName, profileResult := range result.ProfileResults {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload/producer.go:InFlightLoadProducer.recordEndOfStreamCompletions time.Now: "now := time.Now()" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload/producer.go:usedByOtherProfile range-map: "for profileName, profileResult := range result.ProfileResults {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/latencyobserver/flush.go:Observer.Dispatch time.Now: "p.publish(ctx, id, state, time.Now())" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/p2psource/producer.go:Producer.PreRequest uuid.NewString: "params[reqcommon.FieldRemoteKVSource] = reqcommon.P2PPeerParams(uuid.NewString(), best.address, best.p2pPort)" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/prerequest.go:blockKeysState.Clone range-map: "for format, prompts := range s.perFormatKeys {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/producer.go:New go-statement: "go speculative.Run(ctx)" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/producer.go:Producer.Produce range-map: "for format, group := range groups {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/producer.go:Producer.matchEndpointBlockKeys range-map: "for pod, m := range promptMatches {" (2 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/producer.go:Producer.matchEndpointBlockKeys range-map: "for tier, count := range tiers {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/predictedlatency/prediction.go:PredictedLatency.generatePredictions time.Now: "predictedLatencyCtx.elapsedMs = msSinceReceived(request, time.Now())" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/sessionstate/registry.go:SessionStateRegistry.EvictIdle range-map: "for _, record := range r.sessions {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/sessionstate/registry.go:SessionStateRegistry.RecordResponse time.Now: "now := time.Now()" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/sessionstate/registry.go:SessionStateRegistry.observe time.Now: "now := time.Now()" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/tokenizer/backend.go:speechCacheSalt uuid.NewString: "derived += \":\" + uuid.NewString()" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/tokenizer/circuit_breaker.go:newRenderCircuitBreaker time.Now: "now: time.Now," (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/dataproducer/tokenizer/tokenizer.go:NewPlugin range-map: "for path := range renderer.breakers {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/parsers/anthropic/anthropic.go:isEventStream range-map: "for k, v := range headers {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/parsers/vllminference/vllminference.go:VllmInferenceParser.RewriteModelName range-map: "for b := range p.baseModels {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/parsers/vllminference/vllminference.go:extractMMFeatures range-map: "for key, ranges := range placeholders {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/requestheader/agentidentity/active_sessions.go:Plugin.refreshActiveSessions range-map: "for harness := range p.activeHarnesses {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/requestheader/agentidentity/active_sessions.go:Plugin.refreshActiveSessions range-map: "for harness, n := range counts {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/requestheader/agentidentity/active_sessions.go:Plugin.runActiveSessions time.NewTicker: "ticker := time.NewTicker(activeSessionRefresh)" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/requestheader/agentidentity/active_sessions.go:Plugin.runActiveSessions time.Now: "p.refreshActiveSessions(time.Now())" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/requestheader/agentidentity/active_sessions.go:activeSessions.expire range-map: "for key, s := range a.sessions {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/requestheader/agentidentity/agent_identity.go:Plugin.observe time.Now: "if !p.active.observe(session, harness, time.Now()) {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/requestheader/agentidentity/agent_identity.go:PluginFactory go-statement: "go p.runActiveSessions(handle.Context())" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/requestheader/agentlineage/agent_lineage.go:Plugin.evictLocked range-map: "for key, record := range p.nodes {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/requestheader/agentlineage/agent_lineage.go:PluginFactory time.Now: "now: time.Now," (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/requestheader/qoscontract/plugin.go:Plugin.ResponseHeader range-map: "for k, val := range p.quotaHeaders(rec.team) {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/requestheader/qoscontract/plugin.go:PluginFactory time.Now: "p, err := newPlugin(name, params, time.Now)" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/screener/disaggregatedsetrollout/cache.go:Screener.cacheDecision range-map: "for revision := range shares {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/screener/disaggregatedsetrollout/cache.go:selectionFractions.record range-map: "for r, fraction := range s.fractions {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/screener/disaggregatedsetrollout/overflow.go:drawWithin range-map: "for r, share := range shares {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/screener/disaggregatedsetrollout/screener.go:Screener.chooseRevision rand.Float64: "draw := rand.Float64() //#nosec G404 -- traffic split across revisions, not security-sensitive" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/requesthandling/screener/disaggregatedsetrollout/screener.go:Screener.chooseRevision range-map: "for revision := range shares {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/filter/endpointhealth/filter.go:EndpointHealthFilter.pruneLoop time.NewTicker: "ticker := time.NewTicker(pruneInterval)" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/filter/endpointhealth/filter.go:Factory go-statement: "go filter.pruneLoop(handle.Context(), handle)" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/filter/endpointhealth/filter.go:NewEndpointHealthFilter time.Now: "now: time.Now," (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/filter/endpointhealth/filter.go:disaggregated range-map: "for name, profile := range result.ProfileResults {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/filter/endpointhealth/filter.go:prefillTarget range-map: "for _, result := range request.SchedulingResult.ProfileResults {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/filter/endpointhealth/tracker.go:tracker.ejectionCapReached range-map: "for _, st := range t.endpoints {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/filter/endpointhealth/tracker.go:tracker.evaluateStall range-map: "for _, dispatchedAt := range st.pending {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/filter/endpointhealth/tracker.go:tracker.prune range-map: "for id, st := range t.endpoints {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/filter/endpointhealth/tracker.go:tracker.prunePending range-map: "for _, st := range t.endpoints {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/filter/endpointhealth/tracker.go:tracker.prunePending range-map: "for requestID, dispatchedAt := range st.pending {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/filter/rendezvous/filter.go:Filter.Consumes range-map: "for k, v := range sessionaffinity.SourcesConsumes(sessionSources).Optional {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/filter/rendezvous/filter.go:Filter.Filter range-map: "for name, share := range shares {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/filter/rendezvous/filter.go:MultiClusterFactory go-statement: "go f.moved.Start() // expires unused entries" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/filter/rendezvous/filter.go:MultiClusterFactory go-statement: "go func() { <-handle.Context().Done(); f.moved.Stop() }()" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/filter/rendezvous/filter.go:MultiClusterFactory ttlcache.Cache.Start: "go f.moved.Start() // expires unused entries" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/filter/rendezvous/filter.go:New time.Now: "now: time.Now," (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/filter/rendezvous/filter.go:New ttlcache.New: "f.moved = ttlcache.New(ttlcache.WithTTL[uint64, string](time.Duration(ttl*float64(time.Second)))," (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/filter/rendezvous/filter.go:newRoomCheck time.Now: "return &roomCheck{maxWait: maxWait, queue: queue.(scheduling.Filter), now: time.Now}, nil" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/filter/rendezvous/filter.go:roomCheck.backedUp range-map: "for p, band := range bands {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/picker/maxscore/picker.go:MaxScorePicker.Pick picker.PickerRand: "counter := picker.PickerRand.NextCounter(picker.PoolKey(scoredEndpoints))" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/picker/weightedrandom/picker.go:WeightedRandomPicker.Pick picker.PickerRand: "nextFloat64 := picker.PickerRand.Float64" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/scorer/loraresidency/lorascore/residency/residency.go:Pod.Order range-map: "for a := range p.entries {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/scorer/loraresidency/lorascore/score.go:Demand.Shares range-map: "for a, e := range d.adapter {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/scorer/loraresidency/lorascore/score.go:Demand.evict range-map: "for a, e := range d.adapter {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/scorer/loraresidency/lorascore/score.go:Score range-map: "for _, a := range admissions {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/scorer/loraresidency/lorascore/score.go:Score range-map: "for p := range admissions {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/scorer/loraresidency/lorascore/score.go:Score range-map: "for p, a := range admissions {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/scorer/loraresidency/lorascore/score.go:Score range-map: "for p, c := range costs {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/scorer/loraresidency/lorascore/score.go:Weights.Validate range-map: "for name, v := range map[string]float64{" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/scorer/loraresidency/plugin.go:Plugin.Score maps.Keys: "p.ObserveActive(slices.Collect(maps.Keys(m.ActiveModels)))" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/scorer/loraresidency/plugin.go:Plugin.Score range-map: "for id, v := range scores {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/scorer/loraresidency/plugin.go:Plugin.forget range-map: "for rid, r := range s.requests {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/scorer/loraresidency/plugin.go:newPlugin time.Now: "now: time.Now," (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/util/rendezvous/rendezvous.go:MergeGuardConsumes range-map: "for key, witness := range guardDeps.Optional {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/util/rendezvous/rendezvous.go:MergeGuardConsumes range-map: "for key, witness := range guardDeps.Required {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/util/rendezvous/rendezvous.go:Overflow range-map: "for target, share := range shares {" (1 use(s), baseline 0)
  pkg/epp/framework/plugins/scheduling/util/rendezvous/rendezvous.go:Pick range-map: "for target, share := range shares {" (1 use(s), baseline 0)
  pkg/epp/handlers/request.go:StreamingServer.HandleRequestHeaders time.Now: "reqCtx.RequestReceivedTimestamp = time.Now()" (1 use(s), baseline 0)
  pkg/epp/handlers/response.go:StreamingServer.HandleResponseBody time.Since: "elapsed := time.Since(before).Seconds()" (1 use(s), baseline 0)
  pkg/epp/metrics/config_reload.go:RecordConfigReloadSuccess time.Now: "configLastReloadSuccess.Set(float64(time.Now().Unix()))" (1 use(s), baseline 0)
  pkg/epp/metrics/metrics.go:RecordCrossReplicaCycleOutcome range-map: "for outcome, n := range map[string]int{" (1 use(s), baseline 0)
  pkg/epp/requestcontrol/director.go:Director.GetRandomDecodeEndpoint rand.Intn: "number := rand.Intn(len(pods)) //#nosec G404 -- load spreading across pods, not security-sensitive" (1 use(s), baseline 0)
  pkg/epp/requestcontrol/director.go:Director.prepareRequest range-map: "for profileName, profileResult := range result.ProfileResults {" (1 use(s), baseline 0)
  pkg/epp/requestcontrol/director.go:Director.runAdmissionPlugins time.Since: "metrics.RecordPluginProcessingLatency(fwkrh.AdmissionExtensionPoint, name.Type, name.Name, time.Since(before))" (1 use(s), baseline 0)
  pkg/epp/requestcontrol/director.go:Director.runDataProducers range-map: "for key := range p.Produces() {" (1 use(s), baseline 0)
  pkg/epp/requestcontrol/director.go:Director.runPreRequestPlugins time.Since: "metrics.RecordPluginProcessingLatency(fwkrh.PreRequestExtensionPoint, name.Type, name.Name, time.Since(before))" (1 use(s), baseline 0)
  pkg/epp/requestcontrol/director.go:Director.runRequestHeaderProcessors time.Since: "metrics.RecordPluginProcessingLatency(fwkrh.RequestHeaderExtensionPoint, name.Type, name.Name, time.Since(before))" (1 use(s), baseline 0)
  pkg/epp/requestcontrol/director.go:Director.runResponseBodyPlugins time.Since: "scoped[i].latencyObserver.Observe(time.Since(before).Seconds())" (1 use(s), baseline 0)
  pkg/epp/requestcontrol/director.go:Director.runResponseHeaderPlugins time.Since: "metrics.RecordPluginProcessingLatency(fwkrh.ResponseReceivedExtensionPoint, name.Type, name.Name, time.Since(before))" (1 use(s), baseline 0)
  pkg/epp/requestcontrol/director.go:missingRequiredInput range-map: "for key := range consumer.Consumes().Required {" (1 use(s), baseline 0)
  pkg/epp/requestcontrol/plugin_executor.go:dataProducerPluginsWithTimeout context.WithTimeout: "ctx, cancel := context.WithTimeout(ctx, timeout)" (1 use(s), baseline 0)
  pkg/epp/requestcontrol/plugin_executor.go:dataProducerPluginsWithTimeout go-statement: "go func() {" (1 use(s), baseline 0)
  pkg/epp/requestcontrol/plugin_executor.go:runProducers time.Since: "metrics.RecordPluginProcessingLatency(extensionPoint, plugin.TypedName().Type, plugin.TypedName().Name, time.Since(before))" (1 use(s), baseline 0)
  pkg/kvcache/kvblock/in_memory.go:InMemoryIndex.Clear time.Now: "start := time.Now()" (1 use(s), baseline 0)
  pkg/kvcache/kvblock/in_memory.go:InMemoryIndex.Clear time.Since: "metrics.IndexClearDuration.Observe(time.Since(start).Seconds())" (1 use(s), baseline 0)
  pkg/kvcache/kvblock/instrumented_index.go:instrumentedIndex.Lookup time.Now: "defer observeLookup(ctx, time.Now())" (1 use(s), baseline 0)
  pkg/kvcache/kvblock/instrumented_index.go:instrumentedWalker.WalkKeys time.Now: "defer observeLookup(ctx, time.Now())" (1 use(s), baseline 0)
  pkg/kvcache/kvblock/instrumented_index.go:observeLookup time.Since: "metricsutil.ObserveWithTraceExemplar(ctx, metrics.LookupLatency, time.Since(start).Seconds())" (1 use(s), baseline 0)
  pkg/kvcache/prefix_match.go:acquireAccumulator range-map: "for _, length := range hints {" (1 use(s), baseline 0)
  pkg/kvcache/prefix_match.go:prefixAccumulator.foldHints range-map: "for pod, length := range a.hints {" (1 use(s), baseline 0)
  pkg/kvcache/speculative.go:SpeculativeIndex.Match time.Now: "now := time.Now()" (1 use(s), baseline 0)
  pkg/kvcache/speculative.go:SpeculativeIndex.Run time.NewTimer: "timer := time.NewTimer(s.ttl)" (1 use(s), baseline 0)
  pkg/kvcache/speculative.go:SpeculativeIndex.addLocked time.Now: "expiresAt := time.Now().Add(s.ttl)" (1 use(s), baseline 0)
  pkg/kvevents/engineadapter/adapter.go:engineTypes maps.Keys: "return slices.Sorted(maps.Keys(registry))" (1 use(s), baseline 0)
  pkg/kvevents/event_dedup_filter.go:referenced range-map: "for _, counts := range pod {" (1 use(s), baseline 0)
  pkg/kvevents/partial_block_anchor.go:partialBlockAnchors.remove range-map: "for requestKey := range pod.dependents[namespacedEngineKey(modelSeed, hash)] {" (1 use(s), baseline 0)
  pkg/kvevents/pool.go:observeProcessingLag time.Since: "lag := time.Since(eventTime).Seconds()" (1 use(s), baseline 0)
  pkg/kvevents/subscriber_manager.go:SubscriberManager.RequestResync range-map: "for _, entry := range sm.subscribers {" (1 use(s), baseline 0)
  pkg/kvevents/zmq_subscriber.go:zmqSubscriber.fetchSnapshot context.WithTimeout: "ctx, cancel := context.WithTimeout(ctx, z.pool.snapshotTimeout)" (1 use(s), baseline 0)
  pkg/kvevents/zmq_subscriber.go:zmqSubscriber.requestSnapshot time.Since: "\"duration\", time.Since(started), \"snapshotEndpoint\", z.snapshotEndpoint)" (2 use(s), baseline 1)
  pkg/kvevents/zmq_subscriber.go:zmqSubscriber.requestSnapshot time.Since: "metrics.SnapshotLoadDuration.Observe(time.Since(started).Seconds())" (2 use(s), baseline 0)
  pkg/kvevents/zmq_subscriber.go:zmqSubscriber.takeResync time.Now: "z.lastResync = time.Now()" (1 use(s), baseline 0)
  pkg/kvevents/zmq_subscriber.go:zmqSubscriber.takeResync time.Since: "(!z.lastResync.IsZero() && time.Since(z.lastResync) < replayCooldown) {" (1 use(s), baseline 0)
exit status 1
```

</details>

Summary: **250** new direct uses over **246** entries, and **45** stale
baseline entries (uses upstream removed or moved). Of the new uses, **40** are in files
that carry a `TODO(v1.1.0-hosting)` (dropped hooks resurfacing) and the rest are new upstream code.

Decision path vs off path. Rule, by package or file (applied by `/tmp/llmd-upg-tools/classify.py`,
outside the repository; every entry and its class is listed in the area sections below):

- off path: a plugin package whose type `pkg/embed/support.go` refuses or has not audited (all
  15 new v1.1.0 types are unaudited), the config loader and runner config phase, observability
  (logging, metrics), test helpers, cross-replica sync (`pkg/embed.New` does not build it), and
  the KV-event subscriber files (the hosted producer subscribes nothing), and the cross-replica
  publisher and importer in `pkg/epp/datalayer` (built only with a syncer plugin, none of which is
  allowed);
- decision path: everything else. This is conservative: some decision-path lines only feed a
  metric or a log, and area owners may annotate them `//blis:wallclock-ok <reason>` after review.

By package (new uses; total **250**: decision path **95**, off path **155**):

| Package | Decision path | Off path |
|---|---|---|
| `pkg/epp/datalayer` | 9 | 21 |
| `pkg/epp/framework/plugins/datalayer/cross_plugin/p2p` | 0 | 28 |
| `pkg/epp/requestcontrol` | 12 | 0 |
| `pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload` | 10 | 0 |
| `pkg/epp/framework/plugins/scheduling/filter/endpointhealth` | 0 | 10 |
| `pkg/kvevents` | 3 | 7 |
| `pkg/epp/framework/plugins/datalayer/extractor/metrics` | 2 | 7 |
| `pkg/epp/framework/plugins/scheduling/filter/rendezvous` | 0 | 9 |
| `pkg/epp/framework/plugins/requesthandling/requestheader/agentidentity` | 0 | 7 |
| `pkg/epp/framework/plugins/scheduling/scorer/loraresidency/lorascore` | 0 | 7 |
| `pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix` | 6 | 0 |
| `pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache` | 6 | 0 |
| `cmd/epp/runner` | 0 | 5 |
| `pkg/epp/flowcontrol/controller/internal` | 5 | 0 |
| `pkg/epp/framework/interface/datalayer` | 5 | 0 |
| `pkg/epp/framework/plugins/flowcontrol/fairness/weightedfairshare` | 0 | 5 |
| `pkg/epp/framework/plugins/requesthandling/screener/disaggregatedsetrollout` | 5 | 0 |
| `pkg/kvcache` | 5 | 0 |
| `pkg/kvcache/kvblock` | 5 | 0 |
| `pkg/epp/config/loader` | 0 | 4 |
| `pkg/epp/framework/plugins/datalayer/cross_plugin/redis` | 0 | 4 |
| `pkg/epp/framework/plugins/scheduling/scorer/loraresidency` | 0 | 4 |
| `pkg/epp/framework/plugins/scheduling/util/rendezvous` | 0 | 4 |
| `pkg/common/observability/logging` | 0 | 3 |
| `pkg/epp/flowcontrol/crossreplica` | 0 | 3 |
| `pkg/epp/framework/plugins/requesthandling/dataproducer/sessionstate` | 0 | 3 |
| `pkg/epp/framework/plugins/requesthandling/dataproducer/tokenizer` | 3 | 0 |
| `pkg/common/grpc/protoscan` | 0 | 2 |
| `pkg/common/request` | 2 | 0 |
| `pkg/epp/config` | 0 | 2 |
| `pkg/epp/datastore` | 2 | 0 |
| `pkg/epp/framework/common/request` | 2 | 0 |
| `pkg/epp/framework/plugins/datalayer/source/kvevents` | 0 | 2 |
| `pkg/epp/framework/plugins/requesthandling/admitter/prefixcacheaware` | 0 | 2 |
| `pkg/epp/framework/plugins/requesthandling/parsers/vllminference` | 0 | 2 |
| `pkg/epp/framework/plugins/requesthandling/requestheader/agentlineage` | 0 | 2 |
| `pkg/epp/framework/plugins/requesthandling/requestheader/qoscontract` | 0 | 2 |
| `pkg/epp/handlers` | 2 | 0 |
| `pkg/epp/metrics` | 0 | 2 |
| `pkg/common/grpc/grpctest` | 0 | 1 |
| `pkg/common/observability/metrics` | 0 | 1 |
| `pkg/epp/flowcontrol/controller` | 1 | 0 |
| `pkg/epp/flowcontrol/eviction` | 1 | 0 |
| `pkg/epp/flowcontrol/registry` | 1 | 0 |
| `pkg/epp/framework/common/observability/multimodal` | 0 | 1 |
| `pkg/epp/framework/interface/plugin` | 1 | 0 |
| `pkg/epp/framework/plugins/datalayer/extractor/attribute` | 0 | 1 |
| `pkg/epp/framework/plugins/datalayer/source/http` | 1 | 0 |
| `pkg/epp/framework/plugins/datalayer/source/metrics` | 1 | 0 |
| `pkg/epp/framework/plugins/flowcontrol/usagelimits/peerdemand` | 0 | 1 |
| `pkg/epp/framework/plugins/requesthandling/dataproducer/latencyobserver` | 0 | 1 |
| `pkg/epp/framework/plugins/requesthandling/dataproducer/p2psource` | 1 | 0 |
| `pkg/epp/framework/plugins/requesthandling/dataproducer/predictedlatency` | 0 | 1 |
| `pkg/epp/framework/plugins/requesthandling/parsers/anthropic` | 1 | 0 |
| `pkg/epp/framework/plugins/scheduling/picker/maxscore` | 1 | 0 |
| `pkg/epp/framework/plugins/scheduling/picker/weightedrandom` | 1 | 0 |
| `pkg/epp/framework/plugins/scheduling/scorer/loraresidency/lorascore/residency` | 0 | 1 |
| `pkg/kvevents/engineadapter` | 1 | 0 |

## Patch budget

`hack/hosting-lint/budget.txt` now has `upstream_base = 16d145f3078621f2ed4a7b795259be4692c58505` (v1.1.0); the
limit is unchanged at 610. The budget is measured against `HEAD`, so this is the output on the merge commit:

```text
$ go run ./hack/hosting-lint -budget
patch budget: 464 of 610 changed lines in 48 upstream files (base 16d145f3078621f2ed4a7b795259be4692c58505)
    127 .github/workflows/ci-signed-commits.yaml
     66 .github/workflows/release-notes-validate.yaml
     32 pkg/epp/framework/interface/plugin/plugin_state.go
     16 go.sum
     13 pkg/epp/framework/plugins/scheduling/util/sessionaffinity/session_id.go
     12 pkg/epp/flowcontrol/controller/controller.go
     11 pkg/epp/requestcontrol/director.go
     11 pkg/epp/flowcontrol/controller/internal/processor.go
     10 pkg/epp/framework/plugins/datalayer/source/http/client.go
     10 .github/workflows/non-main-gatekeeper.yml
      9 pkg/epp/scheduling/scheduler.go
      9 pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/indexer.go
      9 pkg/epp/framework/plugins/requesthandling/admitter/probabilisticadmitter/plugin.go
      8 pkg/epp/handlers/response.go
      7 pkg/epp/framework/plugins/scheduling/filter/prefixcacheaffinity/plugin.go
      7 pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/plugin.go
      7 pkg/epp/framework/plugins/flowcontrol/saturationdetector/utilization/detector.go
      6 pkg/epp/framework/plugins/requesthandling/dataproducer/tokenizer/backend.go
      6 pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/producer.go
      6 pkg/epp/framework/plugins/datalayer/source/http/datasource.go
      5 pkg/epp/requestcontrol/candidates.go
      5 pkg/epp/flowcontrol/eviction/request_evictor.go
      5 AGENTS.md
      4 pkg/epp/scheduling/scheduler_profile.go
      4 pkg/epp/handlers/request.go
      4 pkg/epp/framework/plugins/scheduling/picker/common.go
      4 pkg/epp/framework/plugins/requesthandling/screener/disaggregatedsetrollout/screener.go
      4 pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/prerequest.go
      4 pkg/epp/flowcontrol/registry/registry_helpers.go
      4 cmd/epp/runner/runner.go
      3 pkg/epp/framework/plugins/scheduling/picker/weightedrandom/picker.go
      3 pkg/epp/framework/plugins/scheduling/picker/random/picker.go
      3 pkg/epp/framework/plugins/requesthandling/dataproducer/tokenizer/vllm_http.go
      3 pkg/epp/framework/plugins/requesthandling/dataproducer/tokenizer/tokenizer.go
      3 pkg/epp/datastore/datastore.go
      3 pkg/epp/datalayer/collector.go
      2 pkg/epp/requestcontrol/plugin_executor.go
      2 pkg/epp/framework/plugins/scheduling/picker/maxscore/picker.go
      2 pkg/epp/framework/plugins/datalayer/extractor/metrics/extractor.go
      2 pkg/epp/datalayer/runtime.go
      2 go.mod
      2 DEVELOPMENT.md
      2 .typos.toml
      2 .github/workflows/pr-merge-queue.yaml
      2 .github/workflows/pr-kind-label.yaml
      1 pkg/epp/flowcontrol/registry/registry.go
      1 .github/workflows/release-notes-assemble.yaml
      1 .github/workflows/ci-release.yaml
exit=0 (within budget)
```

464 includes 81 lines of `TODO(v1.1.0-hosting)` comments in upstream files, which go away as the
hooks return. Without them the fork changes 383 upstream lines here, with most hooks of the
conflicted files dropped. At blis.7 the fork used 608 of 610. Whether the re-applied hooks plus the
95 new decision-path uses fit in 610 is not measured here. Area F sets the limit from the number
measured after A-E, in budget.txt, with a reason.

## Tests

`go test ./pkg/embed/... ./blisembed/... ./cmd/epp/runner/... -timeout 10m` ran to the end
without `-skip`. `TestConformance` did not hang: it fails in 0.04 s at router construction
(cause A below), so it never reaches the code the plan saw hang. It may hang once cause A is
fixed.

```text
$ go test ./pkg/embed/... ./blisembed/... ./cmd/epp/runner/... -timeout 10m
FAIL	github.com/llm-d/llm-d-router/pkg/embed	1.956s
ok  	github.com/llm-d/llm-d-router/blisembed	0.749s
ok  	github.com/llm-d/llm-d-router/blisembed/embedtest	0.958s
FAIL	github.com/llm-d/llm-d-router/cmd/epp/runner	10.076s
exit=1
```

Top-level tests (from `go test -json` of the same packages):

| Package | Pass | Fail |
|---|---|---|
| `blisembed` | 8 | 0 |
| `blisembed/embedtest` | 8 | 0 |
| `pkg/embed` | 24 | 41 |
| `cmd/epp/runner` | 79 | 2 |

Failures by cause (each test's output matched against the cause's message):

- **A, 33 tests: the new default `systemone-parser` is refused as unaudited** ("failed to instantiate
  default plugin 'systemone-parser': ... it has not been audited for the hosting runtime"). Every
  router construction fails. pkg/embed: TestAuditedAndRefusedTypesExist,
  TestConditionalKnobIsInertWhenItsConditionFails, TestConformance,
  TestConformanceCatchesMisclassifiedUnavailable, TestDefaultAvoidsALongQueue,
  TestDefaultFollowsAPrefix, TestDefaultHasNoPDForm, TestDisaggregatedDecision,
  TestFactoriesRestored, TestGuideConfigsKeepACachedPrefix, TestGuideConfigsRoute,
  TestGuideScreenerEntriesNeedTheirLabels, TestIneffectiveParametersLeaveTheDecisionAlone,
  TestKnobMovesAHostedDecision, TestLeastActiveRequestsPicksTheIdleEndpoint,
  TestMaxNumOfEndpointsAboveOneStillGivesOneEndpoint,
  TestMaxPrefixBlocksToMatchIsConditionalNotIneffective, TestPDSampleDisaggregatesByUncachedTokens,
  TestPoolAndFlowControl, TestPrefixCacheAffinityFilterIsHosted,
  TestPrefixProducerOfCoversTheAuditedTypes, TestRandomPickerFilesUseEveryEndpointOfTheirRole,
  TestReportedApproxIndexesAreTheOnesTheRouterHolds, TestRoundRobinOfAColocatedPoolIsNotStrict,
  TestRoundRobinOfAnEvenPDPoolReachesEveryEndpointButIsNotStrict,
  TestScreenerFollowsThePodsTheEmbeddingCreates, TestScreenerPodsMustCarryTheirLabels,
  TestScreenerRevisionDrawIsTheRuntimesStream, TestTheImplicitApproxIndexFollowsTheLoader,
  TestUnsupportedPluginReachedThroughFlowControlIsRefused, TestUtilizationFilterFallbackOnEmpty,
  TestUtilizationFilterKeepsRequestsOffAnOverloadedEndpoint,
  TestUtilizationFilterReadsTheInFlightCount. (Area E.)
- **B, 6 tests: v1.1.0 refuses a non-loopback `kvEventsConfig.zmqEndpoint`** ("binds a non-loopback
  address"); the tests configure `tcp://0.0.0.0:5557`, and New's hosted branch is not re-applied.
  pkg/embed: TestEndpointDiscoveryRefusalIsTheModelLimitProbeOnly, TestKVIndexFollowsEveryTier,
  TestKVSourceIsDeterministic, TestKVSourceReachesTheDecision,
  TestP2PSourceProducerNeedsTheExperimentalFlag,
  TestTokenProducerEndpointDiscoveryRendersOnThePoolInRotation. (Area D.)
- **C, 1 test: 3 new drop reasons are unmapped** (`rejected-flow-limit`, `rejected-over-quota`,
  `rejected-size-limit`). pkg/embed: TestClassify_AllowList. (Area E.)
- **D, 1 test: v1.1.0's SGLang adapter keeps `lora_name`.** pkg/embed:
  TestEventBatchMatchesLLMDAdapters. (Area D.)
- **E, 1 test: v1.1.0 removed `deploy/config/pd-epp-config.yaml`.** cmd/epp/runner:
  TestPDSampleIsTheRoutersSample. (Area E.)
- **F, 1 test: v1.1.0's max-score round-robin is a per-pool cycle (#3587)** ("the choice is a fixed
  cycle; the index says it is not"). cmd/epp/runner: TestRoundRobinOutsideHostingIsNotStrict.
  (Areas C and E.)

No fork test was deleted or weakened. Two fork test files are excluded from the build with
`//go:build blis_v110_todo` until their hooks return: `preciseprefixcache/hosted_test.go` and
`disaggregatedsetrollout/hosted_pick_test.go`.

Extra run, for the areas: the packages of the fork's `hosting` CI job that the command above does
not cover, plus `pkg/kvcache` and `pkg/kvevents`:

```text
$ go test -json ./pkg/common/hosting/... ./pkg/epp/requestcontrol/... ./pkg/epp/scheduling/... \
    ./pkg/epp/datastore/... ./pkg/epp/datalayer/... ./pkg/epp/flowcontrol/... ./pkg/epp/framework/... \
    ./pkg/epp/handlers/... ./cmd/epp/... ./hack/fork-policy/... ./pkg/kvcache/... ./pkg/kvevents/... -timeout 15m
packages: 153 pass, 33 no test files, 3 fail
```

- `cmd/epp/runner`: the 2 failures above.
- `pkg/kvevents`: TestHostedPool_ProcessEventBatch panics (nil `*kvblock.CacheFormatCatalog` at
  `pool.go:1296`, from `pool_hosted.go:74`). `NewHostedPool` does not set v1.1.0's new
  `cacheFormats` field. The panic stops the package, so its later tests did not run. (Area D.)
- `.../datalayer/cross_plugin/redis`: TestSetBatchRetriedWriteKeepsCaches ("context deadline
  exceeded"). It also fails on a clean `v1.1.0` checkout (`git worktree add --detach ... v1.1.0`,
  same `go test -run`), and the fork does not change that package. Upstream's, not a fork regression.

Everything else passes, including the fork's hosted tests in the converted packages (for example
`processor_hosted_test.go`).

## Per-area work split

Each file belongs to one area. An area changes only its own files. `hack/hosting-lint/baseline.txt`
belongs to F only: areas A-E route uses through the runtime, or annotate a reviewed off-path line
in their own files with `//blis:wallclock-ok <reason>`; they do not regenerate the baseline.

### A. Datalayer, datastore, extractor

Files:

- `pkg/epp/datalayer/collector.go`
- `pkg/epp/datalayer/runtime.go`
- `pkg/epp/datalayer/collect_once.go`
- `pkg/epp/datalayer/collector_hosted.go`
- `pkg/epp/datalayer/hosted_notify.go`
- `pkg/epp/datalayer/* (other files with lint entries)`
- `pkg/epp/framework/interface/datalayer/*`
- `pkg/epp/datastore/datastore.go`
- `pkg/epp/datastore/*`
- `pkg/epp/framework/plugins/datalayer/extractor/metrics/extractor.go`
- `pkg/epp/framework/plugins/datalayer/extractor/metrics/*`
- `pkg/epp/framework/plugins/datalayer/source/http/*`
- `pkg/epp/framework/plugins/datalayer/source/metrics/*`

TODOs (5):

```text
pkg/epp/datalayer/collect_once.go:33: TODO(v1.1.0-hosting): this is a second copy of the dispatch loop in Collector.run (collector.go), and v1.1.0 changed that loop (intervalDispatcher, poll timing, PollStatus recording), so the copy no longer matches. Replace it with minimal in-place hooks in collector.go; the v1.0.0-blis.7 call site was pkg/epp/datalayer/collector.go:126.
pkg/epp/datalayer/collector.go:156: TODO(v1.1.0-hosting): route the poll loop through the runtime: v1.0.0-blis.7 called collectOnce here (pkg/epp/datalayer/collector.go:126); v1.1.0 added intervalDispatcher, poll timing (time.Now) and PollStatus recording, so collectOnce and startHosted must follow this loop.
pkg/epp/datalayer/runtime.go:507: TODO(v1.1.0-hosting): start the collector with collector.startHosted under a hosted runtime (v1.0.0-blis.7 pkg/epp/datalayer/runtime.go:32,490-496).
pkg/epp/datastore/datastore.go:375: TODO(v1.1.0-hosting): a hosted runtime lists endpoints in ID order, sorting the result of the sync.Map walk (v1.0.0-blis.7 pkg/epp/datastore/datastore.go:40,297-302); v1.1.0 caches the list as a versioned snapshot, so sort before it is cached.
pkg/epp/framework/plugins/datalayer/extractor/metrics/extractor.go:157: TODO(v1.1.0-hosting): scrapeTime from hosting.Now(ctx); v1.0.0-blis.7 set clone.UpdateTime = hosting.Now(ctx) (pkg/epp/framework/plugins/datalayer/extractor/metrics/extractor.go:30,230).
```

Decision-path hosting-lint uses (20 uses, 20 entries):

```text
pkg/epp/datalayer/collector.go:Collector.run context.WithTimeout +1 "dispCtx, cancel := context.WithTimeout(ctx, defaultCollectionTimeout)"
pkg/epp/datalayer/collector.go:Collector.run time.Now +1 "end := time.Now()"
pkg/epp/datalayer/collector.go:Collector.run time.Now +1 "start := time.Now()"
pkg/epp/datalayer/data_graph.go:CreateMissingDataProducers range-map +1 "for defaultKey, d := range defaulted {"
pkg/epp/datalayer/data_graph.go:CreateMissingDataProducers range-map +1 "for key := range producer.Produces() {"
pkg/epp/datalayer/data_graph.go:CreateMissingDataProducers range-map +1 "for key, consumerName := range missingKeys {"
pkg/epp/datalayer/producer_phase.go:ResolveDataProducerPhases range-map +1 "for key := range keys {"
pkg/epp/datalayer/producer_phase.go:ResolveDataProducerPhases range-map +1 "for key := range producer.Produces() {"
pkg/epp/datalayer/runtime.go:Runtime.Start range-map +1 "for _, d := range r.dispatchers.Dispatchers() {"
pkg/epp/datastore/datastore.go:datastore.Clear sync.Map.Range +1 "ds.pods.Range(func(k, _ any) bool {"
pkg/epp/datastore/datastore.go:datastore.podsSnapshotCurrent sync.Map.Range +1 "ds.pods.Range(func(_, v any) bool {"
pkg/epp/framework/interface/datalayer/attributemap.go:overlayAttributes.Clone range-map +1 "for k, v := range st.overlay {"
pkg/epp/framework/interface/datalayer/attributemap.go:overlayAttributes.Keys range-map +1 "for k := range st.overlay {"
pkg/epp/framework/interface/datalayer/registry.go:Registry.Keys range-map +1 "for k := range r.entries {"
pkg/epp/framework/interface/datalayer/scalar_samples.go:ScalarSample.FreshWithin time.Since +1 "return !s.ScrapeTime.IsZero() && time.Since(s.ScrapeTime) <= maxAge"
pkg/epp/framework/interface/datalayer/scalar_samples.go:ScalarSamples.String time.Now +1 "now := time.Now()"
pkg/epp/framework/plugins/datalayer/extractor/metrics/extractor.go:Extractor.Extract time.Now +1 "scrapeTime := time.Now()"
pkg/epp/framework/plugins/datalayer/extractor/metrics/spec.go:Spec.labelsMatch range-map +1 "for name, value := range spec.NotLabels {"
pkg/epp/framework/plugins/datalayer/source/http/datasource.go:HTTPDataSource.Start go-statement +1 "go func() {"
pkg/epp/framework/plugins/datalayer/source/metrics/familycache.go:familyCache.parse range-map +1 "for name, family := range cached {"
```

Also:

- Re-apply the collector start and poll-loop hooks in place in collector.go/runtime.go; collectOnce is a copy of the loop and must go (hosting rule).
- Audit `datalayer-poll-status` (the new default producer, `NewPollStatusProducer` in collector.go) and hand the verdict to E, which edits pkg/embed/support.go.

### B. Flow control, eviction, requestcontrol, handlers, inflight load

Files:

- `pkg/epp/flowcontrol/controller/internal/processor.go`
- `pkg/epp/flowcontrol/controller/internal/processor_hosted.go (restore from v1.0.0-blis.7)`
- `pkg/epp/flowcontrol/controller/internal/processor_hosted_test.go`
- `pkg/epp/flowcontrol/controller/*`
- `pkg/epp/flowcontrol/eviction/request_evictor.go`
- `pkg/epp/flowcontrol/registry/* (including hosted.go)`
- `pkg/epp/requestcontrol/candidates.go`
- `pkg/epp/requestcontrol/director.go`
- `pkg/epp/requestcontrol/director_hosted.go`
- `pkg/epp/requestcontrol/plugin_executor.go`
- `pkg/epp/requestcontrol/*`
- `pkg/epp/handlers/request.go`
- `pkg/epp/handlers/response.go`
- `pkg/epp/handlers/*`
- `pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload/*`
- `pkg/epp/framework/interface/plugin/* (including plugin_state_hosted.go)`
- `pkg/common/request/*`
- `pkg/epp/framework/common/request/*`
- `pkg/epp/framework/plugins/requesthandling/parsers/anthropic/*`

TODOs (11):

```text
pkg/epp/flowcontrol/controller/internal/processor.go:72: TODO(v1.1.0-hosting): Processor.hosted and Processor.cleanupDone fields, NewProcessor sets hosted (v1.0.0-blis.7 pkg/epp/flowcontrol/controller/internal/processor.go:33,74,117,164). Restore pkg/epp/flowcontrol/controller/internal/processor_hosted.go (waitForCleanup) from v1.0.0-blis.7 with them; it is removed on this base because it needs cleanupDone.
pkg/epp/flowcontrol/controller/internal/processor.go:243: TODO(v1.1.0-hosting): rt.Go for the sweep, rt.Park before the select, p.waitForCleanup(rt) for both p.wg.Wait calls in Run (v1.0.0-blis.7 pkg/epp/flowcontrol/controller/internal/processor.go:236-238,265-268,272,277).
pkg/epp/flowcontrol/controller/internal/processor.go:775: TODO(v1.1.0-hosting): defer p.cleanupDone.Store(true) and rt.Park before the select (v1.0.0-blis.7 pkg/epp/flowcontrol/controller/internal/processor.go:716,725,727).
pkg/epp/flowcontrol/controller/internal/processor.go:970: TODO(v1.1.0-hosting): when p.hosted, process the queues inline in iteration order (v1.0.0-blis.7 pkg/epp/flowcontrol/controller/internal/processor.go:948-955).
pkg/epp/flowcontrol/eviction/request_evictor.go:121: TODO(v1.1.0-hosting): DispatchTime from hosting.Now(ctx) (v1.0.0-blis.7 pkg/epp/flowcontrol/eviction/request_evictor.go:124).
pkg/epp/flowcontrol/eviction/request_evictor.go:139: TODO(v1.1.0-hosting): v1.0.0-blis.7 ran this cleanup on rt.Go with rt.Park (pkg/epp/flowcontrol/eviction/request_evictor.go:137-142); v1.1.0 uses context.AfterFunc, whose callback runs on its own goroutine: route it through the runtime.
pkg/epp/handlers/request.go:47: TODO(v1.1.0-hosting): RequestReceivedTimestamp from hosting.Now(ctx) (v1.0.0-blis.7 pkg/epp/handlers/request.go:35,41).
pkg/epp/handlers/request.go:149: TODO(v1.1.0-hosting): a hosted router refuses bodyless requests, since GetRandomEndpoint draws from the process-wide source (v1.0.0-blis.7 pkg/epp/handlers/request.go:73-75).
pkg/epp/requestcontrol/candidates.go:168: TODO(v1.1.0-hosting): v1.1.0 deleted CachedEndpointCandidates, whose TTL and cleanup ran on the runtime clock and rt.Every (v1.0.0-blis.7 pkg/epp/requestcontrol/candidates.go:32,202,222,226,241,252,265,323). Nothing to re-apply here; check that no v1.1.0 replacement caches on the wall clock.
pkg/epp/requestcontrol/director.go:1065: TODO(v1.1.0-hosting): v1.1.0 scopes the streaming plugins once per request (the queue's q.plugins); this scopes them per chunk. Re-apply the hook so the scope is built once (v1.0.0-blis.7 requestcontrol/director.go:648-650).
pkg/epp/requestcontrol/plugin_executor.go:103: TODO(v1.1.0-hosting): rt.WithTimeout, rt.Go for the producer goroutine and rt.Park before the select (v1.0.0-blis.7 pkg/epp/requestcontrol/plugin_executor.go:28,101-111).
```

Decision-path hosting-lint uses (38 uses, 37 entries):

```text
pkg/common/request/body.go:DecodeRequestBody range-map +1 "for k, v := range fields {"
pkg/common/request/tokens.go:ReferencesFile range-map +1 "for _, nested := range t {"
pkg/epp/flowcontrol/controller/controller.go:NewFlowController go-statement +1 "go publisher.Run(fc.parentCtx)"
pkg/epp/flowcontrol/controller/internal/drain.go:drainEstimator.syncBusy range-map +1 "for p := range e.perBand {"
pkg/epp/flowcontrol/controller/internal/item.go:NewItem clock.RealClock +1 "clk = clock.RealClock{}"
pkg/epp/flowcontrol/controller/internal/processor.go:Processor.Run go-statement +1 "go p.runCleanupSweep(ctx)"
pkg/epp/flowcontrol/controller/internal/processor.go:Processor.Run sync.WaitGroup.Wait +2 "p.wg.Wait()"
pkg/epp/flowcontrol/eviction/request_evictor.go:RequestEvictor.PreRequest time.Now +1 "DispatchTime: time.Now(),"
pkg/epp/flowcontrol/registry/registry.go:FlowRegistry.gcFlows go-statement +1 "go func() {"
pkg/epp/framework/common/request/types.go:GenerateRequest.String range-map +1 "for k := range r.Features.MMHashes {"
pkg/epp/framework/common/request/types.go:GenerateRequest.setGenerateRequestFeatures range-map +1 "for modality, placeholders := range features.MMPlaceholders {"
pkg/epp/framework/interface/plugin/plugins.go:MatchKeyValues range-map +1 "for k := range expected {"
pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload/kvevents.go:InFlightLoadProducer.onPrefillComplete range-map +1 "for profileName, profileResult := range result.ProfileResults {"
pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload/kvevents.go:InFlightLoadProducer.watchPrefill range-map +1 "for profileName, endpoint := range targets {"
pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload/kvevents.go:prefillWatch.lookup range-map +1 "for _, pending := range requests {"
pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload/kvevents.go:sessionStamp range-map +1 "for key, value := range request.Headers {"
pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload/producer.go:InFlightLoadProducer.CrossReplicaState time.Now +1 "CompletionsPerSecond: p.completionTracker.rate(endpointID, time.Now()),"
pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload/producer.go:InFlightLoadProducer.Extract time.Now +1 "CompletionsPerSecond: window.rate(time.Now()),"
pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload/producer.go:InFlightLoadProducer.ResponseBody time.Now +1 "p.completionTracker.record(eid, time.Now())"
pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload/producer.go:InFlightLoadProducer.recordEndOfStreamCompletions range-map +1 "for profileName, profileResult := range result.ProfileResults {"
pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload/producer.go:InFlightLoadProducer.recordEndOfStreamCompletions time.Now +1 "now := time.Now()"
pkg/epp/framework/plugins/requesthandling/dataproducer/inflightload/producer.go:usedByOtherProfile range-map +1 "for profileName, profileResult := range result.ProfileResults {"
pkg/epp/framework/plugins/requesthandling/parsers/anthropic/anthropic.go:isEventStream range-map +1 "for k, v := range headers {"
pkg/epp/handlers/request.go:StreamingServer.HandleRequestHeaders time.Now +1 "reqCtx.RequestReceivedTimestamp = time.Now()"
pkg/epp/handlers/response.go:StreamingServer.HandleResponseBody time.Since +1 "elapsed := time.Since(before).Seconds()"
pkg/epp/requestcontrol/director.go:Director.GetRandomDecodeEndpoint rand.Intn +1 "number := rand.Intn(len(pods)) //#nosec G404 -- load spreading across pods, not security-sensitive"
pkg/epp/requestcontrol/director.go:Director.prepareRequest range-map +1 "for profileName, profileResult := range result.ProfileResults {"
pkg/epp/requestcontrol/director.go:Director.runAdmissionPlugins time.Since +1 "metrics.RecordPluginProcessingLatency(fwkrh.AdmissionExtensionPoint, name.Type, name.Name, time.Since(before))"
pkg/epp/requestcontrol/director.go:Director.runDataProducers range-map +1 "for key := range p.Produces() {"
pkg/epp/requestcontrol/director.go:Director.runPreRequestPlugins time.Since +1 "metrics.RecordPluginProcessingLatency(fwkrh.PreRequestExtensionPoint, name.Type, name.Name, time.Since(before))"
pkg/epp/requestcontrol/director.go:Director.runRequestHeaderProcessors time.Since +1 "metrics.RecordPluginProcessingLatency(fwkrh.RequestHeaderExtensionPoint, name.Type, name.Name, time.Since(before))"
pkg/epp/requestcontrol/director.go:Director.runResponseBodyPlugins time.Since +1 "scoped[i].latencyObserver.Observe(time.Since(before).Seconds())"
pkg/epp/requestcontrol/director.go:Director.runResponseHeaderPlugins time.Since +1 "metrics.RecordPluginProcessingLatency(fwkrh.ResponseReceivedExtensionPoint, name.Type, name.Name, time.Since(before))"
pkg/epp/requestcontrol/director.go:missingRequiredInput range-map +1 "for key := range consumer.Consumes().Required {"
pkg/epp/requestcontrol/plugin_executor.go:dataProducerPluginsWithTimeout context.WithTimeout +1 "ctx, cancel := context.WithTimeout(ctx, timeout)"
pkg/epp/requestcontrol/plugin_executor.go:dataProducerPluginsWithTimeout go-statement +1 "go func() {"
pkg/epp/requestcontrol/plugin_executor.go:runProducers time.Since +1 "metrics.RecordPluginProcessingLatency(extensionPoint, plugin.TypedName().Type, plugin.TypedName().Name, time.Since(before))"
```

Also:

- `runner.go:1276` (fcregistry.WithRuntime) is in E's file: B confirms the registry option still exists and E applies the one-line hook.

### C. Pickers, scheduler profile, rollout screener

Files:

- `pkg/epp/framework/plugins/scheduling/picker/common.go`
- `pkg/epp/framework/plugins/scheduling/picker/maxscore/picker.go`
- `pkg/epp/framework/plugins/scheduling/picker/random/picker.go`
- `pkg/epp/framework/plugins/scheduling/picker/weightedrandom/picker.go`
- `pkg/epp/framework/plugins/scheduling/picker/**`
- `pkg/epp/scheduling/scheduler_profile.go`
- `pkg/epp/scheduling/*`
- `pkg/epp/framework/plugins/requesthandling/screener/disaggregatedsetrollout/screener.go`
- `pkg/epp/framework/plugins/requesthandling/screener/disaggregatedsetrollout/sortedtotal.go`
- `pkg/epp/framework/plugins/requesthandling/screener/disaggregatedsetrollout/hosted.go`
- `pkg/epp/framework/plugins/requesthandling/screener/disaggregatedsetrollout/hosted_pick_test.go`
- `pkg/epp/framework/plugins/requesthandling/screener/disaggregatedsetrollout/plugin_test.go`
- `pkg/epp/framework/plugins/scheduling/filter/prefixcacheaffinity/*`

TODOs (7):

```text
pkg/epp/framework/plugins/requesthandling/screener/disaggregatedsetrollout/hosted_pick_test.go:1: TODO(v1.1.0-hosting): excluded from the build on the v1.1.0 base. These are the fork's tests of the pickWeightedRevision hosted-sum hook (v1.0.0-blis.7 disaggregatedsetrollout/screener.go:81,198,209-211, tests at v1.0.0-blis.7 disaggregatedsetrollout/plugin_test.go:401-475), moved here from plugin_test.go, which is upstream's again (TestPickWeightedRevision is renamed TestPickWeightedRevisionHosted to avoid upstream's copy). Remove the constraint when the hook is re-applied.
pkg/epp/framework/plugins/requesthandling/screener/disaggregatedsetrollout/screener.go:151: TODO(v1.1.0-hosting): draw from hosting.From(ctx).Rand(PluginType) and pass hosted to pickWeightedRevision, which sums with sortedTotal when hosted (v1.0.0-blis.7 pkg/epp/framework/plugins/requestcontrol/screener/disaggregatedsetrollout/screener.go:26,81,198,209-211). Restore hosted_pick_test.go (build-tagged out) with it.
pkg/epp/framework/plugins/scheduling/picker/common.go:50: TODO(v1.1.0-hosting): lockedRand.rand as an interface fed by the runtime, and RandFor(ctx) returning a per-runtime source from rt.Rand("picker") (v1.0.0-blis.7 pkg/epp/framework/plugins/scheduling/picker/common.go:27,33,49-53,94-105). v1.1.0 added per-pool counters (NextCounter(poolKey)).
pkg/epp/framework/plugins/scheduling/picker/maxscore/picker.go:111: TODO(v1.1.0-hosting): use picker.RandFor(ctx) instead of picker.PickerRand (v1.0.0-blis.7 pkg/epp/framework/plugins/scheduling/picker/maxscore/picker.go:108).
pkg/epp/framework/plugins/scheduling/picker/random/picker.go:106: TODO(v1.1.0-hosting): shuffle with picker.RandFor(ctx) (v1.0.0-blis.7 pkg/epp/framework/plugins/scheduling/picker/random/picker.go:95-97); v1.1.0 added a per-plugin p.rng. Shuffle to ensure uniform random selection.
pkg/epp/framework/plugins/scheduling/picker/weightedrandom/picker.go:196: TODO(v1.1.0-hosting): draw from picker.RandFor(ctx) (v1.0.0-blis.7 pkg/epp/framework/plugins/scheduling/picker/weightedrandom/picker.go:139); v1.1.0 added p.rng and temperature.
pkg/epp/scheduling/scheduler_profile.go:380: TODO(v1.1.0-hosting): under a hosted runtime, sort scoredEndpoints by ID and shuffle with rt.Rand("scheduler-map-order") before the picker (v1.0.0-blis.7 pkg/epp/scheduling/scheduler_profile.go:23,33,363-370); v1.1.0 builds endpoints and storage in parallel, so permute them together.
```

Decision-path hosting-lint uses (7 uses, 7 entries):

```text
pkg/epp/framework/plugins/requesthandling/screener/disaggregatedsetrollout/cache.go:Screener.cacheDecision range-map +1 "for revision := range shares {"
pkg/epp/framework/plugins/requesthandling/screener/disaggregatedsetrollout/cache.go:selectionFractions.record range-map +1 "for r, fraction := range s.fractions {"
pkg/epp/framework/plugins/requesthandling/screener/disaggregatedsetrollout/overflow.go:drawWithin range-map +1 "for r, share := range shares {"
pkg/epp/framework/plugins/requesthandling/screener/disaggregatedsetrollout/screener.go:Screener.chooseRevision rand.Float64 +1 "draw := rand.Float64() //#nosec G404 -- traffic split across revisions, not security-sensitive"
pkg/epp/framework/plugins/requesthandling/screener/disaggregatedsetrollout/screener.go:Screener.chooseRevision range-map +1 "for revision := range shares {"
pkg/epp/framework/plugins/scheduling/picker/maxscore/picker.go:MaxScorePicker.Pick picker.PickerRand +1 "counter := picker.PickerRand.NextCounter(picker.PoolKey(scoredEndpoints))"
pkg/epp/framework/plugins/scheduling/picker/weightedrandom/picker.go:WeightedRandomPicker.Pick picker.PickerRand +1 "nextFloat64 := picker.PickerRand.Float64"
```

Also:

- v1.1.0 makes the max-score round-robin a per-pool cycle (#3587), so `TestRoundRobinOutsideHostingIsNotStrict` (cmd/epp/runner, E's file) fails: C states the new behavior; E updates the index and the test.
- Remove `//go:build blis_v110_todo` from hosted_pick_test.go once the screener hook is back.

### D. KV events, kvcache, approximate and precise prefix

Files:

- `pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/plugin.go`
- `pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/index_shape.go`
- `pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/index_shape_test.go`
- `pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/*`
- `pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/hosted.go`
- `pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/hosted_test.go`
- `pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/producer.go`
- `pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/prerequest.go`
- `pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/prerequest_test.go`
- `pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/*`
- `pkg/epp/framework/plugins/requesthandling/dataproducer/tokenizer/*`
- `pkg/epp/framework/plugins/requesthandling/dataproducer/p2psource/*`
- `pkg/kvcache/** (speculative.go is new in v1.1.0; kvblock/in_memory_hosted.go)`
- `pkg/kvevents/** (pool_hosted.go, pool_hosted_test.go)`
- `pkg/embed/kvevents.go`
- `pkg/embed/kvevents_test.go`
- `pkg/embed/kvevents_parity_test.go`
- `pkg/embed/kvevents_fields_test.go`
- `pkg/embed/kvsource_test.go`
- `pkg/embed/approx_index.go`
- `pkg/embed/approx_index_test.go`

TODOs (9):

```text
pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/plugin.go:273: TODO(v1.1.0-hosting): start with hosting.From(ctx).Go (v1.0.0-blis.7 pkg/epp/framework/plugins/requestcontrol/dataproducer/approximateprefix/plugin.go:30,192).
pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/plugin.go:321: TODO(v1.1.0-hosting): ticker from rt.Clock().NewTicker, rt.Park before the select, case <-ticker.C() (v1.0.0-blis.7 pkg/epp/framework/plugins/requestcontrol/dataproducer/approximateprefix/plugin.go:199-208).
pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/plugin.go:667: TODO(v1.1.0-hosting): p.wg.Add(1) and hosting.From(ctx).Go with defer p.wg.Done() (v1.0.0-blis.7 pkg/epp/framework/plugins/requestcontrol/dataproducer/approximateprefix/plugin.go:310-312).
pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/hosted.go:99: TODO(v1.1.0-hosting): v1.1.0 replaced the producer's ttlcache speculative entries with kvcache.SpeculativeIndex (producer.go New: NewSpeculativeIndex, SetSpeculativeIndex and `go speculative.Run(ctx)`). The hosted TTL store (v1.0.0-blis.7 preciseprefixcache/hosted.go:43-56,119-127,139-141,257-408) no longer fits and is removed; host kvcache.SpeculativeIndex on the runtime clock, then accept speculativeIndexing here. newHostedProducer is also a second copy of New, which the hosting rule forbids: fold it into New as minimal in-place hooks.
pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/hosted.go:222: TODO(v1.1.0-hosting): a no-op until kvcache.SpeculativeIndex expires on the runtime clock; the v1.0.0-blis.7 body is preciseprefixcache/hosted.go:257-263.
pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/hosted_test.go:1: TODO(v1.1.0-hosting): excluded from the build on the v1.1.0 base. It tests the hosted producer and its ttlcache speculative store (v1.0.0-blis.7 preciseprefixcache/hosted_test.go), which v1.1.0's kvcache.SpeculativeIndex replaced, and New's hosted branch (v1.0.0-blis.7 preciseprefixcache/producer.go:186-188), which is not re-applied yet. Remove the constraint when both are re-applied; do not delete these tests.
pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/prerequest.go:262: TODO(v1.1.0-hosting): call p.expireSpeculative() here (v1.0.0-blis.7 pkg/epp/framework/plugins/requestcontrol/dataproducer/preciseprefixcache/prerequest.go:260). The speculativeStore return type of buildSpeculativeCache (prerequest.go:198) is gone with v1.1.0 kvcache.SpeculativeIndex.
pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/producer.go:224: TODO(v1.1.0-hosting): under a hosted runtime return newHostedProducer (hosted.go) (v1.0.0-blis.7 pkg/epp/framework/plugins/requestcontrol/dataproducer/preciseprefixcache/producer.go:37,186-188). v1.1.0 also starts `go indexer.Run` and `go speculative.Run` below.
pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/producer.go:412: TODO(v1.1.0-hosting): call p.expireSpeculative() first (v1.0.0-blis.7 pkg/epp/framework/plugins/requestcontrol/dataproducer/preciseprefixcache/producer.go:349). The speculativeStore field (producer.go:107) is gone: v1.1.0 uses kvcache.SpeculativeIndex.
```

Decision-path hosting-lint uses (30 uses, 29 entries):

```text
pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/continuation.go:dataProducer.indexContinuation sync.WaitGroup.Go +1 "p.wg.Go(func() {"
pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/plugin.go:dataProducer.CleanUpInactivePods time.NewTicker +1 "ticker := time.NewTicker(podActiveCheckInterval)"
pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/plugin.go:dataProducer.PreRequest sync.WaitGroup.Go +1 "p.wg.Go(func() {"
pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/plugin.go:mergedKeySet.pruneAndDiff range-map +1 "for k := range active {"
pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/plugin.go:mergedKeySet.pruneAndDiff range-map +1 "for k := range s.keys {"
pkg/epp/framework/plugins/requesthandling/dataproducer/approximateprefix/plugin.go:newDataProducer go-statement +1 "go p.CleanUpInactivePods(ctx, handle)"
pkg/epp/framework/plugins/requesthandling/dataproducer/p2psource/producer.go:Producer.PreRequest uuid.NewString +1 "params[reqcommon.FieldRemoteKVSource] = reqcommon.P2PPeerParams(uuid.NewString(), best.address, best.p2pPort)"
pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/prerequest.go:blockKeysState.Clone range-map +1 "for format, prompts := range s.perFormatKeys {"
pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/producer.go:New go-statement +1 "go speculative.Run(ctx)"
pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/producer.go:Producer.Produce range-map +1 "for format, group := range groups {"
pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/producer.go:Producer.matchEndpointBlockKeys range-map +2 "for pod, m := range promptMatches {"
pkg/epp/framework/plugins/requesthandling/dataproducer/preciseprefixcache/producer.go:Producer.matchEndpointBlockKeys range-map +1 "for tier, count := range tiers {"
pkg/epp/framework/plugins/requesthandling/dataproducer/tokenizer/backend.go:speechCacheSalt uuid.NewString +1 "derived += \":\" + uuid.NewString()"
pkg/epp/framework/plugins/requesthandling/dataproducer/tokenizer/circuit_breaker.go:newRenderCircuitBreaker time.Now +1 "now: time.Now,"
pkg/epp/framework/plugins/requesthandling/dataproducer/tokenizer/tokenizer.go:NewPlugin range-map +1 "for path := range renderer.breakers {"
pkg/kvcache/prefix_match.go:acquireAccumulator range-map +1 "for _, length := range hints {"
pkg/kvcache/prefix_match.go:prefixAccumulator.foldHints range-map +1 "for pod, length := range a.hints {"
pkg/kvcache/speculative.go:SpeculativeIndex.Match time.Now +1 "now := time.Now()"
pkg/kvcache/speculative.go:SpeculativeIndex.Run time.NewTimer +1 "timer := time.NewTimer(s.ttl)"
pkg/kvcache/speculative.go:SpeculativeIndex.addLocked time.Now +1 "expiresAt := time.Now().Add(s.ttl)"
pkg/kvcache/kvblock/in_memory.go:InMemoryIndex.Clear time.Now +1 "start := time.Now()"
pkg/kvcache/kvblock/in_memory.go:InMemoryIndex.Clear time.Since +1 "metrics.IndexClearDuration.Observe(time.Since(start).Seconds())"
pkg/kvcache/kvblock/instrumented_index.go:instrumentedIndex.Lookup time.Now +1 "defer observeLookup(ctx, time.Now())"
pkg/kvcache/kvblock/instrumented_index.go:instrumentedWalker.WalkKeys time.Now +1 "defer observeLookup(ctx, time.Now())"
pkg/kvcache/kvblock/instrumented_index.go:observeLookup time.Since +1 "metricsutil.ObserveWithTraceExemplar(ctx, metrics.LookupLatency, time.Since(start).Seconds())"
pkg/kvevents/event_dedup_filter.go:referenced range-map +1 "for _, counts := range pod {"
pkg/kvevents/partial_block_anchor.go:partialBlockAnchors.remove range-map +1 "for requestKey := range pod.dependents[namespacedEngineKey(modelSeed, hash)] {"
pkg/kvevents/pool.go:observeProcessingLag time.Since +1 "lag := time.Since(eventTime).Seconds()"
pkg/kvevents/engineadapter/adapter.go:engineTypes maps.Keys +1 "return slices.Sorted(maps.Keys(registry))"
```

Also:

- Host `kvcache.SpeculativeIndex` (its `Run` timer and `time.Now` in speculative.go) on the runtime clock, then restore hosted speculative indexing and remove the build tag on hosted_test.go.
- Fold `newHostedProducer` into `New` as in-place hooks (it is a copy of New; hosting rule).
- `kvevents.NewHostedPool` (pool_hosted.go) is a copy of `NewPool` and misses v1.1.0's `cacheFormats` field: `TestHostedPool_ProcessEventBatch` panics (nil `CacheFormatCatalog`, pool.go:1296).
- v1.1.0 refuses a non-loopback `kvEventsConfig.zmqEndpoint`; 6 pkg/embed tests build a precise producer with `tcp://0.0.0.0:5557` (cause B below).
- v1.1.0's SGLang adapter keeps `lora_name`: `TestEventBatchMatchesLLMDAdapters` (cause D).

### E. Runner, assemble_director, pkg/embed, toolchain

Files:

- `cmd/epp/runner/runner.go`
- `cmd/epp/runner/assemble_director.go`
- `cmd/epp/runner/embed.go`
- `cmd/epp/runner/config_reload.go`
- `cmd/epp/runner/reference_configs_test.go`
- `cmd/epp/runner/* (other)`
- `pkg/embed/* except the 7 files of D`
- `blisembed/**`
- `reference-configs/**`
- `hack/fork-policy/toolchain`
- `go.mod (go line), go.sum`
- `pkg/common/hosting/**`

TODOs (3):

```text
cmd/epp/runner/assemble_director.go:63: TODO(v1.1.0-hosting): v1.1.0 added the cross-replica scope and pool-name arguments below. This function is still a copy of runWithFileDiscovery (v1.1.0 runner.go), which drifted: it now also uses r.newRuntimeScheduler, errSchedulerConfigMissing, a wrapped stability error and provisionObjectiveBands. Re-apply the v1.0.0-blis.7 runner.go:1240-1243 hook (call assembleDirector from runWithFileDiscovery) so both paths run one implementation.
cmd/epp/runner/runner.go:1276: TODO(v1.1.0-hosting): pass fcregistry.WithRuntime(hosting.From(ctx)) to NewFlowRegistry (v1.0.0-blis.7 cmd/epp/runner/runner.go:52,1102).
cmd/epp/runner/runner.go:1464: TODO(v1.1.0-hosting): build the director through assembleDirector so pkg/embed runs this code, not a copy in assemble_director.go (v1.0.0-blis.7 cmd/epp/runner/runner.go:1240-1243).
```

Decision-path hosting-lint uses (0 uses, 0 entries):

none.

Also:

- Replace assemble_director.go's copy of runWithFileDiscovery with an in-place hook in runner.go (hosting rule), and the WithRuntime hook at runner.go:1276.
- Audit and allow the new defaults `systemone-parser` and `datalayer-poll-status` (A audits the second); map the 3 new drop reasons `rejected-flow-limit`, `rejected-over-quota`, `rejected-size-limit` in classify.
- Toolchain: hack/fork-policy/toolchain go1.27.2 -> go1.27.4 (and inference-sim `substrate/contracts/toolchain`, LIF-2).
- Fix `TestPDSampleIsTheRoutersSample` (v1.1.0 removed deploy/config/pd-epp-config.yaml) and the round-robin index claim (from C); update reference-configs/policies.json paths and router release.
- Run `TestConformance` again once the defaults are allowed; the plan saw it hang at 8m20s from dropped park hooks.

### F. Off-path baseline review and the budget

Files:

- `hack/hosting-lint/baseline.txt`
- `hack/hosting-lint/budget.txt`
- `hack/hosting-lint/main.go`
- `hack/hosting-lint/testdata/**`
- `README.blis.md`
- `.github/workflows/** (review only; ask before editing)`

TODOs (0):

none.

Off-path hosting-lint uses to review (155 uses, 153 entries):

```text
cmd/epp/runner/config_reload.go:Runner.runConfigWatcher time.Now +1 "started := time.Now()"   # runner config reload and config phase (config-time; see note)
cmd/epp/runner/config_reload.go:Runner.runConfigWatcher time.Since +1 "\"duration\", time.Since(started), \"contentHash\", hash, \"scheduler-config\", schedulerConfig)"   # runner config reload and config phase (config-time; see note)
cmd/epp/runner/config_reload.go:Runner.runConfigWatcher time.Since +1 "logger.Error(attempt.Err, \"config reload failed\", \"result\", result, \"generation\", reloadable.Generation(), \"duration\", time.Since(started))"   # runner config reload and config phase (config-time; see note)
cmd/epp/runner/config_reload.go:Runner.runConfigWatcher time.Since +1 "logger.Error(buildErr, \"config reload failed\", \"result\", result, \"generation\", reloadable.Generation(), \"duration\", time.Since(started), \"contentHash\", hash)"   # runner config reload and config phase (config-time; see note)
cmd/epp/runner/runner.go:Runner.parseConfigurationPhaseTwo range-map +1 "for name, phase := range producerPhases {"   # runner config reload and config phase (config-time; see note)
pkg/common/grpc/grpctest/grpctest.go:StartGRPCServer go-statement +1 "go func() { _ = srv.Serve(ln) }()"   # test helper
pkg/common/grpc/protoscan/struct.go:AppendStruct range-map +1 "for k, v := range m {"   # gRPC payload scan, order-insensitive size/append (review)
pkg/common/grpc/protoscan/struct.go:sizeStruct range-map +1 "for k, v := range m {"   # gRPC payload scan, order-insensitive size/append (review)
pkg/common/observability/logging/stdout.go:newNonBlockingWriter go-statement +1 "go w.run()"   # logging
pkg/common/observability/logging/stdout.go:nonBlockingWriter.flush time.NewTimer +1 "timer := time.NewTimer(timeout)"   # logging
pkg/common/observability/logging/stdout.go:nonBlockingWriter.reportDropped time.Now +1 "otelTimestampKey: time.Now().UTC().Format(time.RFC3339Nano),"   # logging
pkg/common/observability/metrics/cardinality.go:SetFairnessIDLabelLimit range-map +1 "for id := range fairnessPins {"   # metrics
pkg/epp/config/file_watcher.go:FileWatcher.Run time.NewTicker +1 "poll := time.NewTicker(w.poll)"   # config (config-time)
pkg/epp/config/file_watcher.go:FileWatcher.Run time.NewTimer +1 "timer = time.NewTimer(w.debounce)"   # config (config-time)
pkg/epp/config/loader/configloader.go:checkCoordination maps.Keys +1 "for _, name := range slices.Sorted(maps.Keys(plugins)) {"   # config loader (config-time)
pkg/epp/config/loader/defaults.go:ensureSchedulingLayerWithRegistration range-map +1 "for _, p := range allPlugins {"   # config loader (config-time)
pkg/epp/config/loader/defaults.go:ensureSchedulingLayerWithRegistration range-map +1 "for name, p := range allPlugins {"   # config loader (config-time)
pkg/epp/config/loader/reload.go:validateReloadProfileChanges range-map +1 "for name := range candidateNames {"   # config loader (config-time)
pkg/epp/datalayer/cross_replica_importer.go:importWorker.run time.NewTimer +1 "timer = time.NewTimer(wait)"   # cross-replica sync; needs a syncer plugin (redis-syncer refused, p2p-syncer unaudited)
pkg/epp/datalayer/cross_replica_importer.go:importWorker.run time.Now +1 "endpointID, job, wait := w.take(time.Now())"   # cross-replica sync; needs a syncer plugin (redis-syncer refused, p2p-syncer unaudited)
pkg/epp/datalayer/cross_replica_importer.go:importWorker.runJob time.Now +1 "job.notBefore = time.Now().Add(job.backoff)"   # cross-replica sync; needs a syncer plugin (redis-syncer refused, p2p-syncer unaudited)
pkg/epp/datalayer/cross_replica_importer.go:importWorker.take range-map +1 "for endpointID, job := range w.pending {"   # cross-replica sync; needs a syncer plugin (redis-syncer refused, p2p-syncer unaudited)
pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.beginDelete go-statement +1 "go func() {"   # cross-replica sync; needs a syncer plugin (redis-syncer refused, p2p-syncer unaudited)
pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.beginDelete sync.WaitGroup.Wait +1 "gen.running.Wait()"   # cross-replica sync; needs a syncer plugin (redis-syncer refused, p2p-syncer unaudited)
pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.beginDelete time.After +1 "case <-time.After(p.publishTimeout):"   # cross-replica sync; needs a syncer plugin (redis-syncer refused, p2p-syncer unaudited)
pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.enqueueImports range-map +1 "for key, gen := range gens {"   # cross-replica sync; needs a syncer plugin (redis-syncer refused, p2p-syncer unaudited)
pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.publishAll time.Now +1 "cycle.record(time.Now())"   # cross-replica sync; needs a syncer plugin (redis-syncer refused, p2p-syncer unaudited)
pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.publishAll time.Now +1 "start := time.Now()"   # cross-replica sync; needs a syncer plugin (redis-syncer refused, p2p-syncer unaudited)
pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.publishAll time.Since +1 "metrics.RecordCrossReplicaPublishCycle(time.Since(start))"   # cross-replica sync; needs a syncer plugin (redis-syncer refused, p2p-syncer unaudited)
pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.publishBatch range-map +1 "for endpointID, err := range failures {"   # cross-replica sync; needs a syncer plugin (redis-syncer refused, p2p-syncer unaudited)
pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.publishBatch sync.WaitGroup.Go +1 "wg.Go(func() {"   # cross-replica sync; needs a syncer plugin (redis-syncer refused, p2p-syncer unaudited)
pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.publishBatch sync.WaitGroup.Wait +1 "wg.Wait()"   # cross-replica sync; needs a syncer plugin (redis-syncer refused, p2p-syncer unaudited)
pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.reconcileRemoved context.WithTimeout +1 "deleteCtx, cancel := context.WithTimeout(ctx, p.publishTimeout)"   # cross-replica sync; needs a syncer plugin (redis-syncer refused, p2p-syncer unaudited)
pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.reconcileRemoved range-map +1 "for endpointID, err := range failures {"   # cross-replica sync; needs a syncer plugin (redis-syncer refused, p2p-syncer unaudited)
pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.reconcileRemoved sync.WaitGroup.Go +1 "wg.Go(func() {"   # cross-replica sync; needs a syncer plugin (redis-syncer refused, p2p-syncer unaudited)
pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.reconcileRemoved sync.WaitGroup.Wait +1 "wg.Wait()"   # cross-replica sync; needs a syncer plugin (redis-syncer refused, p2p-syncer unaudited)
pkg/epp/datalayer/cross_replica_publisher.go:crossReplicaPublisher.start go-statement +1 "go w.run(ctx, logger)"   # cross-replica sync; needs a syncer plugin (redis-syncer refused, p2p-syncer unaudited)
pkg/epp/datalayer/cross_replica_publisher.go:publishCycle.addBatch range-map +1 "for _, err := range failures {"   # cross-replica sync; needs a syncer plugin (redis-syncer refused, p2p-syncer unaudited)
pkg/epp/datalayer/cross_replica_publisher.go:publishCycle.record range-map +1 "for stateKey, r := range c.results {"   # cross-replica sync; needs a syncer plugin (redis-syncer refused, p2p-syncer unaudited)
pkg/epp/flowcontrol/crossreplica/cross_replica_publisher.go:Publisher.publish context.WithTimeout +1 "setCtx, cancel := context.WithTimeout(ctx, p.publishTimeout)"   # cross-replica sync, not built by pkg/embed.New
pkg/epp/flowcontrol/crossreplica/cross_replica_publisher.go:Publisher.publish range-map +1 "for id, err := range batch.SetBatch(ctx, src.spec, ids, p.publishTimeout) {"   # cross-replica sync, not built by pkg/embed.New
pkg/epp/flowcontrol/crossreplica/cross_replica_publisher.go:Publisher.publishAll context.WithTimeout +1 "readCtx, cancel := context.WithTimeout(ctx, p.publishTimeout)"   # cross-replica sync, not built by pkg/embed.New
pkg/epp/framework/common/observability/multimodal/multimodal.go:Summary range-map +1 "for m := range seen {"   # observability
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.SetBatch time.Now +1 "now := time.Now()"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.Start go-statement +1 "go func() { _ = s.server.Serve(s.listener) }()"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.Start go-statement +1 "go s.maintain()"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.apply range-map +1 "for endpointID, raw := range accepted {"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.apply range-map +1 "for endpointID, raw := range env.Values {"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.close range-map +1 "for id, link := range s.links {"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.dial go-statement +1 "go s.send(ctx, link)"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.enqueue time.Now +1 "s.lastSend.Store(time.Now().UnixNano())"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.expire range-map +1 "for endpointID, byReplica := range byEndpoint {"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.expire range-map +1 "for key, byEndpoint := range s.received {"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.expire range-map +1 "for replica, peer := range s.peers {"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.expire range-map +1 "for replica, rv := range byReplica {"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.maintain time.NewTicker +1 "ticker := time.NewTicker(maintenanceInterval)"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.maintain time.Now +1 "now := time.Now()"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.receive time.Now +1 "s.apply(fwkdl.StateKey(env.Key), env, time.Now())"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.reconcileLinks maps.Values +1 "list := slices.Collect(maps.Values(s.links))"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.reconcileLinks range-map +1 "for id, address := range desired {"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.reconcileLinks range-map +1 "for id, link := range s.links {"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.recordSent range-map +1 "for endpointID, data := range values {"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.refreshAggregateLocked maps.Keys +1 "for _, replica := range slices.Sorted(maps.Keys(byReplica)) {"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.resendAll range-map +1 "for _, sent := range s.sent {"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.resendAll range-map +1 "for _, sv := range sent {"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.send time.After +1 "case <-time.After(redialMaxDelay):"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.sendValues range-map +1 "for endpointID := range values {"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.sendValues range-map +1 "for endpointID, data := range values {"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.stream go-statement +1 "go func() { ended <- stream.RecvMsg(new([]byte)) }()"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:P2PSyncer.stream time.Now +1 "defer func() { link.downSince.Store(time.Now().UnixNano()) }()"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/p2p/p2p_syncer.go:newP2PSyncer uuid.NewString +1 "replicaID: podName + \"-\" + uuid.NewString(),"   # p2p-syncer (new, unaudited)
pkg/epp/framework/plugins/datalayer/cross_plugin/redis/redis_syncer.go:RedisSyncer.SetBatch context.WithTimeout +1 "chunkCtx, cancel := context.WithTimeout(ctx, timeout)"   # redis-syncer (refused)
pkg/epp/framework/plugins/datalayer/cross_plugin/redis/redis_syncer.go:RedisSyncer.SetBatch sync.WaitGroup.Go +1 "wg.Go(func() {"   # redis-syncer (refused)
pkg/epp/framework/plugins/datalayer/cross_plugin/redis/redis_syncer.go:RedisSyncer.SetBatch sync.WaitGroup.Wait +1 "wg.Wait()"   # redis-syncer (refused)
pkg/epp/framework/plugins/datalayer/cross_plugin/redis/redis_syncer.go:RedisSyncer.cachePeerAggregate maps.Keys +1 "fields := slices.Sorted(maps.Keys(raw))"   # redis-syncer (refused)
pkg/epp/framework/plugins/datalayer/extractor/attribute/producer.go:Producer.Extract range-map +1 "for key, attr := range p.byKey {"   # attributes-producer (new, unaudited)
pkg/epp/framework/plugins/datalayer/extractor/metrics/multicluster.go:MultiClusterMetricsExtractor.flowControl range-map +1 "for p := range active {"   # multicluster-metrics-extractor (unaudited)
pkg/epp/framework/plugins/datalayer/extractor/metrics/multicluster.go:MultiClusterMetricsExtractor.flowControl range-map +1 "for p := range growth {"   # multicluster-metrics-extractor (unaudited)
pkg/epp/framework/plugins/datalayer/extractor/metrics/multicluster.go:MultiClusterMetricsExtractor.flowControl range-map +2 "for p := range pool.bands {"   # multicluster-metrics-extractor (unaudited)
pkg/epp/framework/plugins/datalayer/extractor/metrics/multicluster.go:MultiClusterMetricsExtractor.flowControl range-map +1 "for p, n := range held {"   # multicluster-metrics-extractor (unaudited)
pkg/epp/framework/plugins/datalayer/extractor/metrics/multicluster.go:MultiClusterMetricsExtractor.prune range-map +1 "for other, at := range e.seen {"   # multicluster-metrics-extractor (unaudited)
pkg/epp/framework/plugins/datalayer/extractor/metrics/multicluster.go:NewMultiClusterMetricsExtractor time.Now +1 "now: time.Now,"   # multicluster-metrics-extractor (unaudited)
pkg/epp/framework/plugins/datalayer/source/kvevents/source.go:New go-statement +1 "go func() {"   # kv-events-source (refused)
pkg/epp/framework/plugins/datalayer/source/kvevents/source.go:Source.Reset range-map +1 "for i := range targets {"   # kv-events-source (refused)
pkg/epp/framework/plugins/flowcontrol/fairness/weightedfairshare/weightedfairshare.go:Config.validate range-map +1 "for id, w := range c.FlowWeights {"   # weighted-fair-share-fairness-policy (new, unaudited)
pkg/epp/framework/plugins/flowcontrol/fairness/weightedfairshare/weightedfairshare.go:WeightedFairShareFairnessPolicyFactory range-map +1 "for id := range cfg.FlowWeights {"   # weighted-fair-share-fairness-policy (new, unaudited)
pkg/epp/framework/plugins/flowcontrol/fairness/weightedfairshare/weightedfairshare.go:weightedFairShare.Pick time.Now +1 "now := time.Now()"   # weighted-fair-share-fairness-policy (new, unaudited)
pkg/epp/framework/plugins/flowcontrol/fairness/weightedfairshare/weightedfairshare.go:weightedFairShare.ResponseBody time.Now +1 "vs := p.stateFor(key).charge(cost/p.weightFor(key), time.Now())"   # weighted-fair-share-fairness-policy (new, unaudited)
pkg/epp/framework/plugins/flowcontrol/fairness/weightedfairshare/weightedfairshare.go:weightedFairShare.prune sync.Map.Range +1 "p.state.Range(func(key, value any) bool {"   # weighted-fair-share-fairness-policy (new, unaudited)
pkg/epp/framework/plugins/flowcontrol/usagelimits/peerdemand/policy.go:New clock.RealClock +1 "p.setClock(clock.RealClock{})"   # peer-demand-holdback-policy (unaudited)
pkg/epp/framework/plugins/requesthandling/admitter/prefixcacheaware/plugin.go:mergeDetectorDeps range-map +1 "for key, value := range child.Optional {"   # prefix-cache-aware-admitter (unaudited)
pkg/epp/framework/plugins/requesthandling/admitter/prefixcacheaware/plugin.go:mergeDetectorDeps range-map +1 "for key, value := range child.Required {"   # prefix-cache-aware-admitter (unaudited)
pkg/epp/framework/plugins/requesthandling/dataproducer/latencyobserver/flush.go:Observer.Dispatch time.Now +1 "p.publish(ctx, id, state, time.Now())"   # latency-observer-producer-hub (refused)
pkg/epp/framework/plugins/requesthandling/dataproducer/predictedlatency/prediction.go:PredictedLatency.generatePredictions time.Now +1 "predictedLatencyCtx.elapsedMs = msSinceReceived(request, time.Now())"   # predicted-latency-producer (refused)
pkg/epp/framework/plugins/requesthandling/dataproducer/sessionstate/registry.go:SessionStateRegistry.EvictIdle range-map +1 "for _, record := range r.sessions {"   # session-state-producer (refused)
pkg/epp/framework/plugins/requesthandling/dataproducer/sessionstate/registry.go:SessionStateRegistry.RecordResponse time.Now +1 "now := time.Now()"   # session-state-producer (refused)
pkg/epp/framework/plugins/requesthandling/dataproducer/sessionstate/registry.go:SessionStateRegistry.observe time.Now +1 "now := time.Now()"   # session-state-producer (refused)
pkg/epp/framework/plugins/requesthandling/parsers/vllminference/vllminference.go:VllmInferenceParser.RewriteModelName range-map +1 "for b := range p.baseModels {"   # vllminference-parser (new, unaudited)
pkg/epp/framework/plugins/requesthandling/parsers/vllminference/vllminference.go:extractMMFeatures range-map +1 "for key, ranges := range placeholders {"   # vllminference-parser (new, unaudited)
pkg/epp/framework/plugins/requesthandling/requestheader/agentidentity/active_sessions.go:Plugin.refreshActiveSessions range-map +1 "for harness := range p.activeHarnesses {"   # agent identity handler (new, unaudited)
pkg/epp/framework/plugins/requesthandling/requestheader/agentidentity/active_sessions.go:Plugin.refreshActiveSessions range-map +1 "for harness, n := range counts {"   # agent identity handler (new, unaudited)
pkg/epp/framework/plugins/requesthandling/requestheader/agentidentity/active_sessions.go:Plugin.runActiveSessions time.NewTicker +1 "ticker := time.NewTicker(activeSessionRefresh)"   # agent identity handler (new, unaudited)
pkg/epp/framework/plugins/requesthandling/requestheader/agentidentity/active_sessions.go:Plugin.runActiveSessions time.Now +1 "p.refreshActiveSessions(time.Now())"   # agent identity handler (new, unaudited)
pkg/epp/framework/plugins/requesthandling/requestheader/agentidentity/active_sessions.go:activeSessions.expire range-map +1 "for key, s := range a.sessions {"   # agent identity handler (new, unaudited)
pkg/epp/framework/plugins/requesthandling/requestheader/agentidentity/agent_identity.go:Plugin.observe time.Now +1 "if !p.active.observe(session, harness, time.Now()) {"   # agent identity handler (new, unaudited)
pkg/epp/framework/plugins/requesthandling/requestheader/agentidentity/agent_identity.go:PluginFactory go-statement +1 "go p.runActiveSessions(handle.Context())"   # agent identity handler (new, unaudited)
pkg/epp/framework/plugins/requesthandling/requestheader/agentlineage/agent_lineage.go:Plugin.evictLocked range-map +1 "for key, record := range p.nodes {"   # agent-lineage (new, unaudited)
pkg/epp/framework/plugins/requesthandling/requestheader/agentlineage/agent_lineage.go:PluginFactory time.Now +1 "now: time.Now,"   # agent-lineage (new, unaudited)
pkg/epp/framework/plugins/requesthandling/requestheader/qoscontract/plugin.go:Plugin.ResponseHeader range-map +1 "for k, val := range p.quotaHeaders(rec.team) {"   # qos-contract (new, unaudited)
pkg/epp/framework/plugins/requesthandling/requestheader/qoscontract/plugin.go:PluginFactory time.Now +1 "p, err := newPlugin(name, params, time.Now)"   # qos-contract (new, unaudited)
pkg/epp/framework/plugins/scheduling/filter/endpointhealth/filter.go:EndpointHealthFilter.pruneLoop time.NewTicker +1 "ticker := time.NewTicker(pruneInterval)"   # endpoint-health-filter (new, unaudited)
pkg/epp/framework/plugins/scheduling/filter/endpointhealth/filter.go:Factory go-statement +1 "go filter.pruneLoop(handle.Context(), handle)"   # endpoint-health-filter (new, unaudited)
pkg/epp/framework/plugins/scheduling/filter/endpointhealth/filter.go:NewEndpointHealthFilter time.Now +1 "now: time.Now,"   # endpoint-health-filter (new, unaudited)
pkg/epp/framework/plugins/scheduling/filter/endpointhealth/filter.go:disaggregated range-map +1 "for name, profile := range result.ProfileResults {"   # endpoint-health-filter (new, unaudited)
pkg/epp/framework/plugins/scheduling/filter/endpointhealth/filter.go:prefillTarget range-map +1 "for _, result := range request.SchedulingResult.ProfileResults {"   # endpoint-health-filter (new, unaudited)
pkg/epp/framework/plugins/scheduling/filter/endpointhealth/tracker.go:tracker.ejectionCapReached range-map +1 "for _, st := range t.endpoints {"   # endpoint-health-filter (new, unaudited)
pkg/epp/framework/plugins/scheduling/filter/endpointhealth/tracker.go:tracker.evaluateStall range-map +1 "for _, dispatchedAt := range st.pending {"   # endpoint-health-filter (new, unaudited)
pkg/epp/framework/plugins/scheduling/filter/endpointhealth/tracker.go:tracker.prune range-map +1 "for id, st := range t.endpoints {"   # endpoint-health-filter (new, unaudited)
pkg/epp/framework/plugins/scheduling/filter/endpointhealth/tracker.go:tracker.prunePending range-map +1 "for _, st := range t.endpoints {"   # endpoint-health-filter (new, unaudited)
pkg/epp/framework/plugins/scheduling/filter/endpointhealth/tracker.go:tracker.prunePending range-map +1 "for requestID, dispatchedAt := range st.pending {"   # endpoint-health-filter (new, unaudited)
pkg/epp/framework/plugins/scheduling/filter/rendezvous/filter.go:Filter.Consumes range-map +1 "for k, v := range sessionaffinity.SourcesConsumes(sessionSources).Optional {"   # multicluster-rendezvous-filter (unaudited)
pkg/epp/framework/plugins/scheduling/filter/rendezvous/filter.go:Filter.Filter range-map +1 "for name, share := range shares {"   # multicluster-rendezvous-filter (unaudited)
pkg/epp/framework/plugins/scheduling/filter/rendezvous/filter.go:MultiClusterFactory go-statement +1 "go f.moved.Start() // expires unused entries"   # multicluster-rendezvous-filter (unaudited)
pkg/epp/framework/plugins/scheduling/filter/rendezvous/filter.go:MultiClusterFactory go-statement +1 "go func() { <-handle.Context().Done(); f.moved.Stop() }()"   # multicluster-rendezvous-filter (unaudited)
pkg/epp/framework/plugins/scheduling/filter/rendezvous/filter.go:MultiClusterFactory ttlcache.Cache.Start +1 "go f.moved.Start() // expires unused entries"   # multicluster-rendezvous-filter (unaudited)
pkg/epp/framework/plugins/scheduling/filter/rendezvous/filter.go:New time.Now +1 "now: time.Now,"   # multicluster-rendezvous-filter (unaudited)
pkg/epp/framework/plugins/scheduling/filter/rendezvous/filter.go:New ttlcache.New +1 "f.moved = ttlcache.New(ttlcache.WithTTL[uint64, string](time.Duration(ttl*float64(time.Second))),"   # multicluster-rendezvous-filter (unaudited)
pkg/epp/framework/plugins/scheduling/filter/rendezvous/filter.go:newRoomCheck time.Now +1 "return &roomCheck{maxWait: maxWait, queue: queue.(scheduling.Filter), now: time.Now}, nil"   # multicluster-rendezvous-filter (unaudited)
pkg/epp/framework/plugins/scheduling/filter/rendezvous/filter.go:roomCheck.backedUp range-map +1 "for p, band := range bands {"   # multicluster-rendezvous-filter (unaudited)
pkg/epp/framework/plugins/scheduling/scorer/loraresidency/plugin.go:Plugin.Score maps.Keys +1 "p.ObserveActive(slices.Collect(maps.Keys(m.ActiveModels)))"   # lora-residency-scorer (new, unaudited)
pkg/epp/framework/plugins/scheduling/scorer/loraresidency/plugin.go:Plugin.Score range-map +1 "for id, v := range scores {"   # lora-residency-scorer (new, unaudited)
pkg/epp/framework/plugins/scheduling/scorer/loraresidency/plugin.go:Plugin.forget range-map +1 "for rid, r := range s.requests {"   # lora-residency-scorer (new, unaudited)
pkg/epp/framework/plugins/scheduling/scorer/loraresidency/plugin.go:newPlugin time.Now +1 "now: time.Now,"   # lora-residency-scorer (new, unaudited)
pkg/epp/framework/plugins/scheduling/scorer/loraresidency/lorascore/score.go:Demand.Shares range-map +1 "for a, e := range d.adapter {"   # lora-residency-scorer (new, unaudited)
pkg/epp/framework/plugins/scheduling/scorer/loraresidency/lorascore/score.go:Demand.evict range-map +1 "for a, e := range d.adapter {"   # lora-residency-scorer (new, unaudited)
pkg/epp/framework/plugins/scheduling/scorer/loraresidency/lorascore/score.go:Score range-map +1 "for _, a := range admissions {"   # lora-residency-scorer (new, unaudited)
pkg/epp/framework/plugins/scheduling/scorer/loraresidency/lorascore/score.go:Score range-map +1 "for p := range admissions {"   # lora-residency-scorer (new, unaudited)
pkg/epp/framework/plugins/scheduling/scorer/loraresidency/lorascore/score.go:Score range-map +1 "for p, a := range admissions {"   # lora-residency-scorer (new, unaudited)
pkg/epp/framework/plugins/scheduling/scorer/loraresidency/lorascore/score.go:Score range-map +1 "for p, c := range costs {"   # lora-residency-scorer (new, unaudited)
pkg/epp/framework/plugins/scheduling/scorer/loraresidency/lorascore/score.go:Weights.Validate range-map +1 "for name, v := range map[string]float64{"   # lora-residency-scorer (new, unaudited)
pkg/epp/framework/plugins/scheduling/scorer/loraresidency/lorascore/residency/residency.go:Pod.Order range-map +1 "for a := range p.entries {"   # lora-residency-scorer (new, unaudited)
pkg/epp/framework/plugins/scheduling/util/rendezvous/rendezvous.go:MergeGuardConsumes range-map +1 "for key, witness := range guardDeps.Optional {"   # used only by multicluster-rendezvous-filter
pkg/epp/framework/plugins/scheduling/util/rendezvous/rendezvous.go:MergeGuardConsumes range-map +1 "for key, witness := range guardDeps.Required {"   # used only by multicluster-rendezvous-filter
pkg/epp/framework/plugins/scheduling/util/rendezvous/rendezvous.go:Overflow range-map +1 "for target, share := range shares {"   # used only by multicluster-rendezvous-filter
pkg/epp/framework/plugins/scheduling/util/rendezvous/rendezvous.go:Pick range-map +1 "for target, share := range shares {"   # used only by multicluster-rendezvous-filter
pkg/epp/metrics/config_reload.go:RecordConfigReloadSuccess time.Now +1 "configLastReloadSuccess.Set(float64(time.Now().Unix()))"   # metrics
pkg/epp/metrics/metrics.go:RecordCrossReplicaCycleOutcome range-map +1 "for outcome, n := range map[string]int{"   # metrics
pkg/kvevents/subscriber_manager.go:SubscriberManager.RequestResync range-map +1 "for _, entry := range sm.subscribers {"   # subscriber manager; hosted producer uses hostedEvents
pkg/kvevents/zmq_subscriber.go:zmqSubscriber.fetchSnapshot context.WithTimeout +1 "ctx, cancel := context.WithTimeout(ctx, z.pool.snapshotTimeout)"   # ZMQ subscriber; the hosted producer subscribes nothing
pkg/kvevents/zmq_subscriber.go:zmqSubscriber.requestSnapshot time.Since +1 "\"duration\", time.Since(started), \"snapshotEndpoint\", z.snapshotEndpoint)"   # ZMQ subscriber; the hosted producer subscribes nothing
pkg/kvevents/zmq_subscriber.go:zmqSubscriber.requestSnapshot time.Since +2 "metrics.SnapshotLoadDuration.Observe(time.Since(started).Seconds())"   # ZMQ subscriber; the hosted producer subscribes nothing
pkg/kvevents/zmq_subscriber.go:zmqSubscriber.takeResync time.Now +1 "z.lastResync = time.Now()"   # ZMQ subscriber; the hosted producer subscribes nothing
pkg/kvevents/zmq_subscriber.go:zmqSubscriber.takeResync time.Since +1 "(!z.lastResync.IsZero() && time.Since(z.lastResync) < replayCooldown) {"   # ZMQ subscriber; the hosted producer subscribes nothing
```

Also:

- Review the off-path uses below and the 45 stale entries, then regenerate the baseline (`-update`) last, after A-E land.
- Set the budget limit from the measured number after A-E (raise it only with a justified, minimal line in budget.txt).
- v1.1.0 adds workflows `codeql.yml`, `nightly-go-benchmarks.yaml`, `sync-proto.yaml`: decide which to disable and update the README.blis.md table.
- `TestSetBatchRetriedWriteKeepsCaches` (redis, off path) fails here and also on a clean v1.1.0 checkout: upstream issue, not a fork regression.

TODO count by area: A 5, B 11, C 7, D 9, E 3, F 0 (total 35).

## Integration 1 (A, B, C, F, replay)

Merges on `upgrade/v1.1.0`, in this order, each `--no-ff`:

- `91f7eb0f` Merge area F: hosting-lint baseline (area/F `dccb5773`)
- `8f1c2a33` Merge area A: datalayer (area/A `ad7832fc`)
- `d8f716cb` Merge area C: scheduling (area/C `569f98af`)
- `6c8dc026` Merge area B: flowcontrol, requestcontrol, handlers, hosting.AfterFunc (area/B `b1ae260c`)
- `8e0f5c4e` hosting-lint: reconcile the baseline after the merges
- `5264f60d` embed: replay router decisions (cherry-pick of `919d1073`, adapted)

Conflicts:

- No textual conflict. Only area F edits `hack/hosting-lint/baseline.txt`; A, B and C annotate in place.
- Semantic, resolved in `8e0f5c4e`. After the merges the lint reported 15 stale entries. Each is a use that
  A or B now annotates `//blis:wallclock-ok` (tokens.go ReferencesFile, datastore Clear, Registry.Keys,
  types.go x2, inflightload recordEndOfStreamCompletions, anthropic isEventStream, the time.Since half of
  handlers/response.go and of director.go x5 and plugin_executor.go runProducers), or code B moved
  (`director_hosted.go` modelRewriteIntN). Removed all 15 and updated the "Renamed from v1.0.0" comment.
- Semantic: area B's new `context.AfterFunc` rule flags 4 uses. Two are in the p2p and redis syncers, which
  area F already baselines (not audited, refused): added to the baseline with that reason. The two in
  `cmd/epp/runner` stay for area E.
- Replay test: v1.1.0 moved the request body types from `framework/interface/requesthandling` to
  `framework/common/request`. Changed only the import (alias `fwkrh` -> `fwkrequest`, 4 lines).

Gates (GOTOOLCHAIN=go1.27.4, at `5264f60d`):

- `go build ./...`: pass. `go vet ./...`: pass.
- `go run ./hack/hosting-lint`: fails, 33 new uses, 0 stale. By owner: D 28 (approximateprefix 6, kvcache 5,
  kvcache/kvblock 5, preciseprefixcache 4, tokenizer 3, kvevents 3, kvevents/engineadapter 1, p2psource 1);
  E 3 (cmd/epp/runner 2 AfterFunc, config/loader defaults.go 1); left in finished areas' packages, not
  baselined by F and not cleared by the area: B 1 (`flowcontrol/controller/controller.go` NewFlowController
  `go publisher.Run`), A 1 (`interface/datalayer/scalar_samples.go` ScalarSample.FreshWithin `time.Since`).
- `go run ./hack/hosting-lint -budget`: fails, 721 of 610 changed upstream lines in 65 files. Base (F) 464;
  A adds 131, B 101, C 25. Largest: `datalayer/collector.go` 98, `requestcontrol/director.go` 39.
- `go test -race` on the area packages: 78 packages ok, 0 data races. One failure,
  `cross_plugin/redis` TestSetBatchRetriedWriteKeepsCaches: the known upstream failure (clean v1.1.0 too).
- `go test ./pkg/embed/... ./blisembed/...`: blisembed and blisembed/embedtest ok. pkg/embed fails 42 top-level
  tests. 41 fail identically on the base (area/F worktree); the new one is TestDecisionReplay. Causes:
  `systemone-parser` "has not been audited for the hosting runtime" (area E, pkg/embed/support.go);
  precise-prefix-cache-producer refuses the non-loopback zmqEndpoint (area D); classify_test.go misses the
  v1.1.0 drop reasons rejected-size-limit, rejected-over-quota, rejected-flow-limit (area E);
  TestEventBatchMatchesLLMDAdapters SGLang lora case (area D).
- Replay test (X4): all 21 cases fail when building the hosted router (`systemone-parser` not audited),
  so 0 hosted decisions are compared and the corpus check reports 21 states, want at least 100. It needs
  area E. Not forced to pass.

## Integration 2a (area D)

Commits on `upgrade/v1.1.0` after `902777da`:

- `cb7380d6` Merge area D: kvevents, kvcache and prefix caches (area/D `5a7bd3a5`)
- `fd3aa3c9` hosting-lint: drop the two preciseprefixcache entries area D cleared

Conflicts:

- No textual conflict. D's pkg/embed change (kvevents.go and two tests, SGLang lora_name) touches
  files A, B and C did not edit; the base adds only `replay_test.go` there. D did not edit
  `hack/hosting-lint/baseline.txt`.
- Semantic, resolved in `fd3aa3c9`: 2 stale entries. D runs preciseprefixcache `New`'s
  `indexer.Run` on the runtime (producer.go:252) and annotates `matchEndpointBlockKeys`' per-pod
  sums in place (producer.go:550, 559). Removed both and updated the "Renamed from v1.0.0" comment.

Off-path entries D reported:

- The 6 ZMQ subscriber and subscriber manager entries are already in the baseline (area F, with
  the reason "the hosted precise-prefix producer builds no SubscriberManager or ZMQ subscriber").
  Confirmed: the only builders are preciseprefixcache/producer.go:272, reached only when
  `shared` is false, and `shared` is true when `hosting.From(ctx).Hosted()` (producer.go:254);
  and datalayer/source/kvevents/source.go:131 (`kv-events-source`), which is not in the audited
  set, so pkg/embed/support.go:176 refuses it.
- N5, approximateprefix/plugin.go:448 `importMu.TryLock`: hosting-lint has no rule for it, so there
  is no entry to add. Off path: `mergeRemoteHashes` returns at plugin.go:431 unless `syncerActive`
  (plugin.go:302), which needs `handle.CrossReplicaSyncer() != nil`. The handle gets it only from
  config/loader/configloader.go:523 via a plugin implementing `CrossReplicaSyncer`: redis-syncer
  (refused, support.go:152), p2p-syncer and local-syncer (not audited, support.go:176).

Gates (GOTOOLCHAIN=go1.27.4, at `fd3aa3c9`):

- `go build ./...`: pass. `go vet ./...`: pass.
- `go run ./hack/hosting-lint`: fails, 5 new uses, 0 stale. D's 28 are gone. By owner: E 3
  (cmd/epp/runner runner.go and test_runner.go AfterFunc, config/loader defaults.go range-map);
  B 1 (`flowcontrol/controller/controller.go` `go publisher.Run`); A 1
  (`interface/datalayer/scalar_samples.go` FreshWithin `time.Since`).
- `go run ./hack/hosting-lint -budget`: fails, 803 of 610 changed upstream lines in 78 files
  (721 before; D adds 82).
- `go test -race -count=1 ./pkg/kvevents/... ./pkg/kvcache/... ./pkg/epp/... ./pkg/common/...`
  (D's packages plus A, B and C's): 186 packages ok, 0 data races. One failure: the known
  upstream `cross_plugin/redis` TestSetBatchRetriedWriteKeepsCaches.
- `go test ./pkg/embed/... ./blisembed/... -skip 'TestConformance$'`: blisembed and
  blisembed/embedtest ok. pkg/embed fails 40 top-level tests (42 before). 39 fail on
  `systemone-parser` "has not been audited" (area E); TestClassify_AllowList misses the drop
  reasons rejected-size-limit, rejected-over-quota, rejected-flow-limit (area E). D's two causes
  (SGLang lora case, precise-prefix zmqEndpoint refusal) no longer appear.

## Integration 2b (area E and the items that need D and E)

Commits on `upgrade/v1.1.0` after `6621cfc4`:

- `8ccb5ca6` Merge area E: runner, pkg/embed and toolchain (area/E `b69223a8`)
- `178b76f4` embed: key KV events by the index's pod identifier
- `9f7d7f3d` embed: report the capacity tiers an auto-tuned approximate index follows
- `96075e55` kvevents, preciseprefixcache: refuse a non-loopback zmqEndpoint when hosted
- `4904dddc` embed: KVSource names the source's P2P connector port on v1.1.0
- `957bcadf` embed: drop static-usage-limit-policy-type from the audited types
- `dd68bd3b` embed: classify v1.1.0's admission sheds as Admission
- `d155a84a` embed: render-rotation test sends text prompts
- `5345c399` docs: round-robin rotates strictly per pool on v1.1.0; index names v1.1.0
- `2cf61c9a` hosting-lint: baseline the off-path uses left after merging area E

Conflicts: none textual. E's pkg/embed files (config.go, route.go, support.go and tests) are
the ones D left alone (D edited kvevents.go and its two tests).

Items that need D and E (each with a pkg/embed test that fails without it):

- (a) `IngestKVEvents`, `ClearKVEvents` and `KVBlocks` map `Endpoint.Address` through
  `srckvevents.PodIdentifier` (source.go:234), the key the hosted producer's lookups use
  (preciseprefixcache/utils.go:32-34, shared branch). The two differed for IPv6 (`[ip]:port` against
  `ip:port`). RankByHeader is always false hosted: SetEndpoint creates pods without the
  data-parallel annotation (router.go:350), so datastore.podRanks gives one rank (datastore.go:626-628).
  Test: TestKVEventsReachAnIPv6EndpointsDecision (without the fix both scores are 0).
- (b) `ApproxPrefixIndex` gains `FollowsHBM` and `FollowsOffload`, from
  `approximateprefix.IndexCapacityTiers`; the FollowsEndpoint doc states v1.1.0's sizing (the larger
  covered tier, CacheNumBlocks*CacheBlockSize or KvCacheMaxTokenCapacity, over the router block;
  makeserver, plugin.go:916-952). Test: TestApproxIndexFactsApplyThePluginsDefaults "hbm only",
  "cpu only".
- (c) Reachable before the fix: the hosted producer takes the shared branch
  (preciseprefixcache/producer.go:254, `Hosted()`) and never calls `kvevents.NewPool`, whose check
  refused the configuration. NewPool's concurrency and zmqEndpoint checks moved in place into
  `checkConfig` (pool.go), exported as `kvevents.CheckConfig` (engine_key_hosted.go), and called on
  the hosted branch when no kv-events-source is referenced. Test:
  TestNonLoopbackZMQEndpointIsRefusedAsTheRouterRefusesIt. kvsource_test's configuration now sets
  allowUntrustedPublishers, as E did for the other test configurations.

Failures the merge exposed (they ran for the first time once E allowed systemone-parser):

- TestKVSourceReachesTheDecision: v1.1.0 names the source's P2P connector port (7777 by default,
  p2psource/producer.go:683). Expectation and the contract's KVSource doc updated.
- TestAuditedAndRefusedTypesExist: v1.1.0's static usage limit policy reports
  `static-usage-limit-policy` (usagelimitpolicy.go:70). Dropped the stale `-type` entry.
- TestConformanceCatchesMisclassifiedUnavailable (admission part): v1.1.0 (#3517) gives the legacy
  shed the rejected-saturated reason (admission.go:90). classify now maps rejected-saturated to
  Saturated only when the message carries flow control's ErrQueueAtCapacity, else Admission.
- TestTokenProducerEndpointDiscoveryRendersOnThePoolInRotation: v1.1.0 does not render a token-ID
  completions prompt (tokenizer clientPromptTokenIDs). The render pool sends text prompts of decimal
  token IDs, which renderEngines renders back to the same IDs; the checks are unchanged.

Docs: README.blis.md "What round-robin does" says rotation is strict per pool in v1.1.0
(picker/maxscore/picker.go:97-121, picker/common.go:78-105,118-137 at `16d145f3`).
policies.json's router block says upstream_release v1.1.0, upstream_base `16d145f3`.

Off-path baseline: E's 5 config-time entries were already baselined by F. Confirmed:
runConfigWatcher runs only from setup and runWithFileDiscovery (runner.go:637,1552), which Embed
(embed.go:72-116) never calls. Embed does reach parseConfigurationPhaseTwo (embed.go:93); its
producerPhases walk only logs (runner.go:1018-1021). Line numbers in the comment updated. Four new
entries, with reasons in the baseline: runner.go serveWithDrain AfterFunc (Run only), test_runner.go
NewTestRunnerSetup (test harness), controller.go `go publisher.Run` (cross-replica syncer only,
refused), scalar_samples.go FreshWithin (selective-kv-policy only, not audited).

Gates (GOTOOLCHAIN=go1.27.4, at `2cf61c9a`):

- `go build ./...`: pass. `go vet ./...`: pass.
- `go run ./hack/hosting-lint`: pass, 509 direct uses in 561 files, all in the baseline, 0 stale.
- `go run ./hack/hosting-lint -budget`: fails, 897 of 610 changed upstream lines in 79 files
  (803 after D, so +94). The zmqEndpoint hook is 27 of them (pool.go 22, producer.go 5); the rest
  is area E. Largest file now: cmd/epp/runner/runner.go 67. budget.txt's limit is unchanged.
- `go test -race -count=1 ./... -skip TestSetBatchRetriedWriteKeepsCaches$`: 226 packages ok, 0 data
  races. 4 packages fail on the environment only: test/coordinator/e2e (COORDINATOR_IMAGE unset),
  test/e2e (no kind cluster), test/e2e/utils/standalone (helm chart dependency `router` not built),
  test/integration/epp (no etcd at /usr/local/kubebuilder/bin).
- `go test ./pkg/embed/... ./blisembed/... -timeout 15m`, TestConformance included: all ok, no hang
  (pkg/embed 5.0 s; TestConformance 0.15 s).
- TestDecisionReplay: pass, 126 states (minimum 100), 378 hosted decisions: 222 deterministic and
  equal, 156 compared as a set.
