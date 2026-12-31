# Benchmark harness provenance

`comparison.go` and `suites.go` are adapted from Ekuma v0.3.0 commit
`4a09a31725ac01c0df6604c0ebdd3674b9b451f8`, `_bench/internal/comparison`.
Original copyright and SPDX 0BSD headers are preserved. Adaptations limit the
engine names to three and put downloaded programs in the experiment's ignored
`testdata/standard` directory. The pinned source revisions, SHA-256 checks and
microbench selection algorithm are unchanged.

The V8 v7 and QuickJS JavaScript programs are not redistributed here. Their own
licenses apply. `TestFetchStandardBenchmarks` fetches the original pinned files
and verifies every SHA-256 hash before benchmark execution.

The V8 selection/setup and batched benchmark loop in `standard_bench_test.go`
follow Ekuma's `_bench/v8_test.go` and `_bench/engine_test.go`, under 0BSD.
These are hot execution benchmarks, excluding VM creation, parsing of the
benchmark program, and its setup. This differs from cold Gopeed extension events.
