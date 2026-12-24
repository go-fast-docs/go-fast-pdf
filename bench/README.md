# bench

- `run.sh` runs the Go benchmarks and records them with the machine and toolchain; `baseline.txt` holds
  the numbers of v0.1.1.
- `compare.sh` compares the speed of the working tree with a base commit (`BASE`), and fails if a
  benchmark executes more than 3 percent more instructions, or takes more than 10 percent more time
  where they cannot be counted. It is run before a release. `BenchmarkExtractXPS` is among the benchmarks it compares;
  a base from before XPS was read has no number for it.
- `compare/` measures go-fast-pdf against other PDF libraries and writes `comparison.md`.
  With `-gc`, it measures the settings of Go's garbage collector (GOGC, GOMEMLIMIT) instead: time and
  memory, one document at a time and in a batch; it writes `gc.md`, and with `-readme README.md` its table.
- `tools/extract.py` and `tools/rust/` time the Python and the Rust libraries for `compare/`. The Rust
  program is built outside the repository:
  `CARGO_TARGET_DIR=../../../../bench-env/rust-target cargo build --release` in `tools/rust`.
- `v0.2.0.txt` holds the numbers of v0.2.0, and what the features added after Phase 8 cost.
- `v0.2.1.txt` holds the numbers of v0.2.1.
- `v0.2.2.txt` holds the numbers of v0.2.2.
- `v0.3.0.txt` holds the numbers of v0.3.0.
- `v0.3.1.txt` holds the numbers of v0.3.1.
- `v0.4.0.txt` holds the numbers of v0.4.0.
- `v0.5.0.txt` holds the numbers of v0.5.0.
- `v0.6.0.txt` holds the numbers of v0.6.0.
- `v0.6.1.txt` holds the numbers of v0.6.1.
- `v0.6.2.txt` holds the numbers of v0.6.2.
- `v0.6.3.txt` holds the numbers of v0.6.3.
- `v0.6.4.txt` holds the numbers of v0.6.4.
- `v0.6.5.txt` holds the numbers of v0.6.5.
- `v0.6.6.txt` holds the numbers of v0.6.6.
- `v0.6.7.txt` holds the numbers of v0.6.7.
- `phase*.txt` and `phase*-evidence.txt` are dated records of measurements made while the library was
  built. They are history: the options, reasons and warnings they name are those of their date, and
  some (`DeepHidden`, the reasons `tiny` and `low_contrast`, ...) were removed before v0.2.0.
