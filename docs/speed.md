# Speed

<!-- comparison:begin (written by go run ./bench/compare -readme docs/speed.md) -->
| | Pages per second | Time against go-fast-pdf | Most memory | Words as pdftotext's (F1) |
|---|---:|---:|---:|---:|
| go-fast-pdf | 9,352 | 1 | 37 MB | 0.987 |
| go-fast-pdf, all processors | 18,984 | 0.49 times | 62 MB | 0.987 |
| gofastpdf (the command) | 6,827 | 1.37 times | 27 MB | 0.987 |
| pdftotext (poppler) | 2,043 | 4.58 times | 20 MB | the reference |
| PyMuPDF | 2,260 | 4.14 times | 76 MB | 0.986 |
| pypdfium2 (PDFium) | 2,232 | 4.19 times | 33 MB | 0.974 |
| pypdf | 350 | 26.7 times | 77 MB | 0.970 |
| pdfplumber | 58 | 162 times | 59 MB | 0.964 |
| pdf_oxide (Rust) | 324 | 28.9 times | 31 MB | 0.974 |
| pdf-extract (Rust) | 2,073 | 4.51 times | 26 MB | 0.970 |
| lopdf (Rust) | 6,766 | 1.38 times | 28 MB | 0.900 |

8 documents, 530 pages, 9.7 MB: the long documents of the public corpus's tuning set and one small one.
Each program reads each document 5 times and its best time counts; the table is the sum over the documents, as a batch of them would take, and on one document the order can differ. Measured on AMD Ryzen 9 9900X 12-Core Processor (24 threads, linux/amd64) with go1.27.5-X:nodwarf5, 2026-12-26.
The last column is how far each program's words agree with pdftotext's, not how correct they are: 1 is the same words.
The method, the versions, the time for each document, and how far each pair of programs agree, each as the reference in turn, are in [bench/comparison.md](../bench/comparison.md).
<!-- comparison:end -->

Reading the 1,650 files of the public test corpus, damaged ones included, takes the command 1.7 seconds
on one thread. `go run ./bench/compare` makes the table again on your machine.

A good part of the time is Go's garbage collector. The library leaves its settings alone, since they
are the whole program's; a program with memory to spare can set GOGC above 100 (the environment
variable, or `debug.SetGCPercent`) and spend less time collecting, with `GOMEMLIMIT` as a ceiling.
What each setting costs and gives, on the documents of the table and on a batch of the corpus:

<!-- gc:begin (written by go run ./bench/compare -gc -readme docs/speed.md) -->
| Setting | One worker: time | memory | 24 workers: time | memory | 24 documents at once: time | memory |
|---|---:|---:|---:|---:|---:|---:|
| `GOGC=100` (default) | 57.9 ms | 36 MB | 22.0 ms | 68 MB | 171 ms | 598 MB |
| `GOGC=200` | 55.8 ms (-4%) | 47 MB (+28%) | 17.1 ms (-22%) | 115 MB (+69%) | 146 ms (-15%) | 1,080 MB (+81%) |
| `GOGC=400` | 51.9 ms (-10%) | 60 MB (+63%) | 17.2 ms (-22%) | 162 MB (+137%) | 140 ms (-18%) | 1,859 MB (+211%) |

Time is the best run; memory is the most the process had resident, the median of 5 processes. Measured on AMD Ryzen 9 9900X 12-Core Processor (24 threads, linux/amd64) with go1.27.5-X:nodwarf5, 2026-12-25;
what each workload reads, the processor time and the number of collections are in [bench/gc.md](../bench/gc.md).
<!-- gc:end -->
