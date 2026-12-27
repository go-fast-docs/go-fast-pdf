# bench

- `run.sh` runs the Go benchmarks and records them with the machine and toolchain.
- `compare.sh` compares the speed of the working tree with a base commit (`BASE`), and fails if a
  benchmark executes more than 3 percent more instructions, or takes more than 10 percent more time
  where they cannot be counted. It is run before a release. `BenchmarkExtractXPS` is among the benchmarks it compares;
  a base from before XPS was read has no number for it.
- `compare/` measures go-fast-pdf against other PDF libraries and writes `comparison.md`.
  With `-gc`, it measures the settings of Go's garbage collector (GOGC, GOMEMLIMIT) instead: time and
  memory, one document at a time and in a batch; it writes `gc.md`, and with `-readme docs/speed.md` its table.
- `tools/extract.py` and `tools/rust/` time the Python and the Rust libraries for `compare/`. The Rust
  program is built outside the repository:
  `CARGO_TARGET_DIR=../../../../bench-env/rust-target cargo build --release` in `tools/rust`.
