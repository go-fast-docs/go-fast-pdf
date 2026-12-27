# How it is tested

- **A public corpus** of 1,650 PDFs (the test suites of pdf.js and PDFium, and documents of GovDocs1),
  scored against `pdftotext` word by word. A third of it is held out: scored, and never looked at when
  a heuristic is changed. A change may not lower the score of any file.
- **A soak run** over 3,186 files and 50,995 pages, each file in a process of its own under a time limit
  and a memory ceiling, with the default options and with `Spans`: no crash, no file over its
  limits, every result within the contract of the shared model.
- **Fuzzing** of every target listed in `.github/fuzz-targets.txt`, 30 seconds each on every change of code, and 10 minutes each on Mondays
  while the code changed since the last such run that passed (on the first Monday of the month
  otherwise), each run going on from what the earlier runs found. The
  decompressor is go-fast-core's, fuzzed there against `compress/zlib` on every input; here it is
  compared with `compress/zlib` on the 11,394 streams of the tuning set.
- **Budgets**: the allocations per page of the benchmark documents, and the instructions a benchmark
  executes against those of the last release, or of the last change made for speed (`bench/BASE`),
  compared before a release (`bench/compare.sh`).
- **XPS and OpenXPS**: documents built in memory for every feature, with a font made for the tests;
  the 14 public files of the shared go-fast corpus (3 of them held out, 3 encrypted and refused), the
  words of those that are read compared with what PyMuPDF reads, run as a separate program; the public
  files cut short and with bytes changed, 1,600 copies.
- **Every change of code** runs on linux/amd64, linux/arm64 and windows/amd64 under the race detector, and
  as a 32-bit build; darwin/arm64 runs the tests too, weekly on main and when started by hand, in a
  check of its own that does not hold a merge back, as GitHub's macOS runners can be slow to come. Windows
  runs them with the latest Go release, Linux with the oldest supported one too. The
  tests run over 90 percent of the statements. A change of documents
  alone, as the pull request of a release is, runs the lint only: the code under it passed as the change before it.

## Roadmap

* [x] The shared document model (`go-fast-core`)
* [x] Paragraphs and reading order
* [x] What the file declares about how text and images are shown (`hidden`, `no_ink`)
* [x] AES-256 encryption
* [x] Image data (JPEG, JPEG 2000, samples of any depth and colour space, CCITT fax, JBIG2, masks), the right way up and in the page's colours
* [x] Page iterator, lines and words, the command-line tool
* [x] Headings, lists, running headers and footers; bold, italic and links
* [x] Tagged PDF: headings, tables, lists, the descriptions of figures and formulas, and the order of the tree
* [x] Tables in files without tags, by how their text lines up
* [x] Tables in files without tags, by their drawn lines
* [x] Text from right to left in reading order
