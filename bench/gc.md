# The settings of the garbage collector

Written by `go run ./bench/compare -gc`. Do not edit: run it again.

The library leaves the settings of Go's garbage collector alone: they are the program's, for the whole
process. A program that has memory to spare can set GOGC higher than 100 (the environment variable, or
debug.SetGCPercent), so that the collector runs less often, and spend less time collecting; or set a
memory limit (GOMEMLIMIT, or debug.SetMemoryLimit). This is what each setting costs and gives here.

| Setting | One worker: time | memory | 24 workers: time | memory | 24 documents at once: time | memory |
|---|---:|---:|---:|---:|---:|---:|
| `GOGC=100` (default) | 57.9 ms | 36 MB | 22.0 ms | 68 MB | 171 ms | 598 MB |
| `GOGC=200` | 55.8 ms (-4%) | 47 MB (+28%) | 17.1 ms (-22%) | 115 MB (+69%) | 146 ms (-15%) | 1,080 MB (+81%) |
| `GOGC=400` | 51.9 ms (-10%) | 60 MB (+63%) | 17.2 ms (-22%) | 162 MB (+137%) | 140 ms (-18%) | 1,859 MB (+211%) |

Time is the best run; memory is the most the process had resident, the median of 5 processes. Measured on AMD Ryzen 9 9900X 12-Core Processor (24 threads, linux/amd64) with go1.27.5-X:nodwarf5, 2026-12-25;
what each workload reads, the processor time and the number of collections are in [bench/gc.md](gc.md).

## What is read

- **One document at a time, one worker**: the documents of the comparison in docs/speed.md, one after another, each read with one worker (Options.Workers 1); 8 documents, 530 pages, 9.7 MB.
- **One document at a time, 24 workers**: the same documents, each read with 24 workers, one for each processor; 8 documents, 530 pages, 9.7 MB.
- **24 documents at once, one worker each**: the tuning set of the public corpus, 24 documents at once, each read with one worker: a batch, damaged files included; 1,089 documents, 4,532 pages, 191.3 MB.

Each setting is measured in processes of its own, started with GOGC and GOMEMLIMIT set and nothing else
changed; the settings take turns. A process reads every document of the workload and makes its text, as
the comparison does, and lets each document go when it is done; it does this again until its runs are
done. The time is the best run of all the processes of a setting.

## Each workload

- Processor time is that of the best run, on every processor together.
- Collections is the number of collections in the best run.
- Memory is the most that a process had resident over all its runs: the median of the processes, then the
  least and the most of them. It differs from one process to the next by which documents happen to be
  read at the same time, and by when the collector happens to run.

### One document at a time, one worker

| Setting | Time | Pages per second | Processor time | Collections | Most memory | Least and most |
|---|---:|---:|---:|---:|---:|---:|
| GOGC=100 (the default) | 57.9 ms | 9,227 | 69.8 ms | 13 | 36 MB | 33 MB to 40 MB |
| GOGC=200 | 55.8 ms | 9,576 | 62.0 ms | 5 | 47 MB | 46 MB to 49 MB |
| GOGC=400 | 51.9 ms | 10,282 | 55.9 ms | 3 | 60 MB | 59 MB to 60 MB |

### One document at a time, 24 workers

| Setting | Time | Pages per second | Processor time | Collections | Most memory | Least and most |
|---|---:|---:|---:|---:|---:|---:|
| GOGC=100 (the default) | 22.0 ms | 24,269 | 134 ms | 5 | 68 MB | 62 MB to 76 MB |
| GOGC=200 | 17.1 ms | 31,201 | 90.0 ms | 1 | 115 MB | 101 MB to 121 MB |
| GOGC=400 | 17.2 ms | 31,136 | 82.4 ms | 0 | 162 MB | 129 MB to 174 MB |

### 24 documents at once, one worker each

| Setting | Time | Pages per second | Processor time | Collections | Most memory | Least and most |
|---|---:|---:|---:|---:|---:|---:|
| GOGC=100 (the default) | 171 ms | 28,441 | 2,364 ms | 11 | 598 MB | 592 MB to 624 MB |
| GOGC=200 | 146 ms | 33,289 | 1,982 ms | 3 | 1,080 MB | 990 MB to 1,218 MB |
| GOGC=400 | 140 ms | 34,825 | 1,931 ms | 1 | 1,859 MB | 1,791 MB to 2,031 MB |

23 of the 1,089 documents end in an error (the corpus has damaged files on purpose); the time they take counts.

## What to make of it

- A higher GOGC lets the heap grow further between collections: GOGC=200 lets it grow to three times what
  is live, 400 to five times, where 100 lets it double. It gives the most where many goroutines make
  garbage at once: many workers, or many documents at once. With one worker, the collector already works
  on the other processors beside it, and a higher setting gives less.
- The memory is that of these documents. A larger document, or more of them at once, takes more, and the
  higher settings multiply that too; a memory limit (GOMEMLIMIT) keeps a high GOGC from going past what
  the machine has.
- A time that another job on the machine disturbed is too long, never too short; the best of the runs is
  the one disturbed least.
