# GoFast PDF 🛸

[![Go Version](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go)](https://golang.org/)
[![License: Apache 2.0](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)

Reads PDF, XPS and OpenXPS files into structured documents: paragraphs in reading order, headings, lists, tables, notes and pictures, each block traced to its source. It is written from scratch on the standard library; its one dependency is go-fast-core.

**Status: v0.19.0 (2026-12-27), on go-fast-core v0.19.0 (schema 0.5).** The module is before v1.0: a minor version may change the Go API. What changed in each release is in [CHANGELOG.md](CHANGELOG.md), and what is not yet released in [`changelog.d`](changelog.d).

## What it reads

`.pdf`, `.xps` and `.oxps` files, encrypted and damaged ones too. A page of a scan gives the text the file holds under the picture, if it holds any. [What it reads](docs/reading.md) goes through it, and [Limitations](docs/limitations.md) says what is not read or can come out wrong.

To read files of every format, archives among them, use [gofast](https://github.com/go-fast-docs/go-fast), the command and package that bring the libraries of the series together.

## Use it from Go

```sh
go get github.com/go-fast-docs/go-fast-pdf
```

```go
import (
	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-pdf"
)

// A whole file.
doc, err := gofastpdf.ExtractFile(ctx, "document.pdf", nil)
if err != nil {
	return err
}
for part, block := range doc.AllBlocks() {
	fmt.Printf("page %d %v: %s\n", part.Number, block.Loc.BBox, block.Text)
}
```

`gofastpdf.Open` reads a file a page at a time, and gives the lines of a page and the box of every word ([Using the library](docs/library.md)). The Go API is not that of v0.1: [MIGRATION.md](MIGRATION.md) says what became what.

It needs Go 1.26 or later. The document is the same for every library of the series; [go-fast-core](https://github.com/go-fast-docs/go-fast-core) says what it holds.

## Use the command

```sh
go install github.com/go-fast-docs/go-fast-pdf/cmd/gofastpdf@latest

gofastpdf document.pdf                        # JSON
gofastpdf --format markdown -o document.md document.pdf
gofastpdf reports/ > reports.jsonl             # every PDF and XPS file below a folder, one line each
```

| Option | |
|---|---|
| `--format` | `json` (the default), `markdown`, `html` or `text` |
| `-o FILE` | write to a file |
| `--pages 10-20` | only these pages |
| `--images` | `meta` (the default): a block for each picture. `data`: the bytes too, in JSON. `files`: pictures saved to files that the output links to. `none`: no pictures |
| `--skip-scan-images 200` | no picture data for scanned pages that hold at least 200 characters of text |
| `--spans` | bold, italic and links as spans in JSON; Markdown and HTML have them anyway |
| `--exclude-display` | leave out what the file declares hidden or drawn with no ink |
| `--exclude-notes` | leave out comments, deleted text and other notes |
| `--stored` | include what the file keeps but shows nowhere (scripts, metadata) |
| `--password` | for encrypted files |
| `--key FILE` | a private key, for files encrypted for a certificate |
| `--workers 8` | pages read at a time |
| `--timeout 10s` | the longest one file may take (30 s by default) |

`gofastpdf -h` lists every option, and [The command](docs/command.md) explains them.

## What to know first

- **A page is a part**, and every block has its box on the page (`Loc.BBox`), in points.
- **Structure comes from the file where it is tagged**, and from the layout where it is not. What was found from the layout is marked `inferred`: a table or a heading in a file without tags can be missed, or be wrong.
- **A scan with no text layer gives pictures and no text.**
- **Attached files are listed, not read**, unless you give `Options.Child`; `gofast` reads them.
- **Damage is a warning, not an error.** What can be read is returned, and `Warnings` say what could not.
- **Hidden content is given, and marked.** What the file declares not shown carries `Display`, and can be left out. Nothing is judged from how it looks.
- **Nothing is run and nothing is fetched**, and there is no OCR.

## Limits

What a file may cost is bounded, and a document that reaches a limit is cut there, with the warning `limit.exceeded`. By default a file may be 1 GiB large, decode to 1 GiB and 8 times its size (`Limits.MaxDecodedBytes`) and hold 256 MiB of text and 8 times its size (`Limits.MaxTextBytes`). [Untrusted files](docs/limits.md) has the others. The library sets no limit of time: give `Extract` a context with a deadline where strangers send the files. [SECURITY.md](SECURITY.md) says what is promised about such files.

## Speed

On 8 long documents of 530 pages (2026-12-26), the library read 9,352 pages a second with one worker and 18,984 with all processors. pdftotext read 2,043, PyMuPDF 2,260 and pypdfium2 2,232. Its words agree with those of pdftotext at 0.987 (F1). [Speed](docs/speed.md) has the whole table, and how to trade memory for time.

## Documentation

- [Using the library](docs/library.md): a page at a time, lines and words
- [The command](docs/command.md)
- [What it reads](docs/reading.md), and how it works
- [XPS and OpenXPS](docs/xps.md)
- [Output](docs/output.md)
- [The data of an image](docs/images.md), and scanned pages that hold their text
- [What the file declares](docs/display.md) about what is shown
- [Warnings](docs/warnings.md)
- [Limitations](docs/limitations.md)
- [Untrusted files](docs/limits.md): what bounds a reading
- [How it is tested](docs/development.md)

The documentation of each function is on [pkg.go.dev](https://pkg.go.dev/github.com/go-fast-docs/go-fast-pdf).

## Licence

Apache License 2.0, see [LICENSE](LICENSE), with the credits to keep in [NOTICE](NOTICE). Releases up to v0.18.1 were published under the MIT License and stay under it. The licence does not cover the go-fast name and logo: [TRADEMARKS.md](https://github.com/go-fast-docs/go-fast/blob/main/TRADEMARKS.md) says what they may be used for. NOTICE also has the terms of the published data that some tables are made from.
