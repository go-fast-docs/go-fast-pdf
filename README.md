# GoFast PDF 🛸

[![Go Version](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go)](https://golang.org/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)

A Go library that extracts the text and structure of PDF files, fast, for retrieval, knowledge graphs
and language models. It reads XPS and OpenXPS documents too, whose pages are laid out as those of a PDF
are. It is written from scratch on the standard library: its one dependency is
[go-fast-core](https://github.com/go-fast-docs/go-fast-core), the document model that the go-fast libraries
share.

- It returns **paragraphs in reading order**, each with its place on the page, as JSON, Markdown, HTML or text.
- It extracts **everything** a page holds, and says where the file declares text **not shown** or drawn
  with **no ink**; it leaves nothing out and judges nothing.
- It reads files that are **encrypted or damaged**, and is bounded in time and memory on files made to
  exhaust them.
- It starts no program, fetches nothing, runs nothing that a file contains, and does no OCR.

> **Status.** v0.18.0 (2026-12-26), on go-fast-core v0.15.2 (schema 0.5). The API is not that of v0.1:
> [MIGRATION.md](MIGRATION.md) says what became what; [CHANGELOG.md](CHANGELOG.md) says what changed.

## Speed

<!-- comparison:begin (written by go run ./bench/compare -readme README.md) -->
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
The method, the versions, the time for each document, and how far each pair of programs agree, each as the reference in turn, are in [bench/comparison.md](bench/comparison.md).
<!-- comparison:end -->

Reading the 1,650 files of the public test corpus, damaged ones included, takes the command 1.7 seconds
on one thread. `go run ./bench/compare` makes the table again on your machine.

A good part of the time is Go's garbage collector. The library leaves its settings alone, since they
are the whole program's; a program with memory to spare can set GOGC above 100 (the environment
variable, or `debug.SetGCPercent`) and spend less time collecting, with `GOMEMLIMIT` as a ceiling.
What each setting costs and gives, on the documents of the table and on a batch of the corpus:

<!-- gc:begin (written by go run ./bench/compare -gc -readme README.md) -->
| Setting | One worker: time | memory | 24 workers: time | memory | 24 documents at once: time | memory |
|---|---:|---:|---:|---:|---:|---:|
| `GOGC=100` (default) | 57.9 ms | 36 MB | 22.0 ms | 68 MB | 171 ms | 598 MB |
| `GOGC=200` | 55.8 ms (-4%) | 47 MB (+28%) | 17.1 ms (-22%) | 115 MB (+69%) | 146 ms (-15%) | 1,080 MB (+81%) |
| `GOGC=400` | 51.9 ms (-10%) | 60 MB (+63%) | 17.2 ms (-22%) | 162 MB (+137%) | 140 ms (-18%) | 1,859 MB (+211%) |

Time is the best run; memory is the most the process had resident, the median of 5 processes. Measured on AMD Ryzen 9 9900X 12-Core Processor (24 threads, linux/amd64) with go1.27.5-X:nodwarf5, 2026-12-25;
what each workload reads, the processor time and the number of collections are in [bench/gc.md](bench/gc.md).
<!-- gc:end -->

## Installation

```bash
go get github.com/go-fast-docs/go-fast-pdf
```

Go 1.26 or later.

## Usage

### Command line

```bash
go install github.com/go-fast-docs/go-fast-pdf/cmd/gofastpdf@latest

# The document as JSON (the shared document model)
gofastpdf document.pdf

# As Markdown or plain text, into a file
gofastpdf --format markdown -o document.md document.pdf

# As a web page, with the pictures beside it in the folder document.images
gofastpdf --format html --images files -o document.html document.pdf

# Several files, or every .pdf, .xps and .oxps file under a directory: one JSON document per line
gofastpdf reports/ appendix.pdf > all.jsonl

# Some pages, eight at a time, without blocks for the images
gofastpdf --pages 10-20 --workers 8 --images none document.pdf

# With the data of the images
gofastpdf --images data document.pdf

# As Markdown that links to the pictures, which are saved to the folder document.images
gofastpdf --format markdown --images files -o document.md document.pdf

# The same, but for scanned pages that hold at least 200 characters of text under their pictures
gofastpdf --images data --skip-scan-images 200 document.pdf

# An encrypted file
gofastpdf --password secret document.pdf

# A file encrypted for a certificate, with the private key that opens it (RSA; PEM or DER)
gofastpdf --key private.pem document.pdf

# Text the file declares not shown, or drawn with no ink, left out of what is written
gofastpdf --exclude-display --format text document.pdf

# Only text with the reasons named is left out
gofastpdf --exclude-display=hidden --format text document.pdf

# Text that is wholly outside the visible box of its page left out, of JSON too
gofastpdf --exclude-off-page document.pdf

# Bold, italic and links as spans, and the names of destinations as anchors (Markdown and HTML have them by default)
gofastpdf --spans document.pdf

# Markdown of the text alone, with no bold, italic or links
gofastpdf --spans=false --format markdown document.pdf

# Text with the running headers and footers, the scripts and the stored part,
# and a line before each page saying which it is
gofastpdf --furniture --stored --part-markers --format text document.pdf

# Text with the scripts only, each on its page, and nothing else that is stored
gofastpdf --stored=macro --format text document.pdf
```

The flags for Markdown, HTML and text are those of every go-fast command: `--furniture`, `--stored[=kinds]`,
`--part-markers`, `--loc-markers` (a line before each block giving its place, as the JSON's `loc` has it; in HTML, data attributes),
`--fragment` (in HTML, one `<article>` in place of a page),
`--emphasis` (on by default, in Markdown and HTML: bold, italic, struck out, code, superscript and subscript text is written
as such, and in Markdown the characters of the text that would be read as markup within a line are escaped; `--emphasis=false` leaves both out and keeps the links),
`--exclude-display[=reasons]`, and `--children` (on by default: a line naming each attached file;
`--children=false` leaves them out; `--children=separate` writes each attached file, in every format, as a
document of its own after its PDF, with its `source.origin`, and JSON one line per document). The command
reads no attached file: each is listed only, and the umbrella command `gofast` of [go-fast](https://github.com/go-fast-docs/go-fast) reads documents with files of other formats in them (a Factur-X invoice's XML, for one). JSON always has everything, with what the file
declares about each block. A file that was read with warnings of severity error gets a line on standard
error naming them (`file.pdf: warnings: limit.exceeded; part of the file was cut or left out at a limit:
raise -max-text-bytes to read more of it`, go-fast-core's `Document.Remarks`, as in every
go-fast command; `--quiet` leaves that out); a file that cannot be read is reported there and makes the
exit status 1.

`--spans` reports bold, italic and the like, and links, as spans; it is on for Markdown and HTML, which write them,
unless `--spans=false` is given. `--images files` saves the pictures to files, which Markdown, HTML and JSON (`src`)
link to: in the folder `--images-dir` names, which stands for `--images files`, or beside the output,
`report.images` for `-o report.md`. A picture has one file, named after its bytes, and nothing in the folder
is ever replaced (go-fast-core's README, Images). A picture with no file, as without this option or one whose data
this library does not give, is the comment `<!-- image -->` in Markdown, with its alternative text on the next line.

`--timeout` is the longest one file may take, with the files embedded in it (a duration such as `10s`;
30s by default, `0` for no limit): one that takes longer fails with a line that names it and the limit,
nothing of it is written, and the next is read.
The default comes from measurement: on a Raspberry Pi 4 with 2 GB the slowest legitimate file that fitted in
its memory took 23.8 s beside other work; a PDF report of 423 MB, read there with `GOMEMLIMIT=1000MiB`, took
36.7 s and needs a longer `--timeout` on such a board.
`--max-decoded-bytes` and `--max-text-bytes` set the library's limits of those names
(`Limits.MaxDecodedBytes`, by default 1 GiB and 8 times the size of the file, and `Limits.MaxTextBytes`, 256
MiB and 8 times the size of the file): a document that passes one is cut there, with `limit.exceeded` (`0`
for the default, `-1` for no
limit).

`--version` prints the version.

### Library

```go
package main

import (
    "context"
    "fmt"
    "log"
    "os"

    gofastcore "github.com/go-fast-docs/go-fast-core"
    gofastpdf "github.com/go-fast-docs/go-fast-pdf"
)

func main() {
    // nil options: text and structure of every page, one worker per processor.
    doc, err := gofastpdf.ExtractFile(context.Background(), "document.pdf", nil)
    if err != nil {
        log.Fatal(err)
    }

    fmt.Println(doc.Markdown()) // or doc.Text(), or encoding/json

    // Blocks in reading order, with where they are on their page.
    for part, block := range doc.AllBlocks() {
        fmt.Printf("page %d %v: %.40q\n", part.Number, block.Loc.BBox, block.Text)
    }

    // Text that the file declares not shown, or drawn with no ink, is
    // extracted with the reason.
    for part, block := range doc.AllBlocks() {
        if block.Display != 0 {
            fmt.Printf("page %d, %s: %q\n", part.Number, block.Display, block.Text)
        }
    }
    // Leave out what the file switches off, and keep the text layer of
    // scans, which is drawn with no ink:
    doc.WriteText(os.Stdout, &gofastcore.RenderOptions{ExcludeDisplay: gofastcore.DisplayHidden})

    // What went wrong, per page and for the file.
    for part, w := range doc.AllWarnings() {
        if part != nil {
            fmt.Printf("page %d: %s: %s\n", part.Number, w.Code, w.Message)
        } else {
            fmt.Printf("%s: %s\n", w.Code, w.Message)
        }
    }
}
```

`gofastpdf.Extract(ctx, readerAt, size, opts)` does the same for anything that can be read at an offset.

#### Page by page

A file can also be opened and read a page at a time, without holding the document. A file
of any number of pages is read in bounded memory this way.

```go
f, err := gofastpdf.Open("document.pdf", &gofastcore.Options{Workers: 8})
if err != nil {
    log.Fatal(err)
}
defer f.Close()

fmt.Println(f.NumPages(), "pages;", f.Metadata().Title)

// The parts in page order, several pages read at a time, none kept.
for part, err := range f.Parts(ctx) {
    if err != nil {
        log.Fatal(err) // the context ended, or a limit was reached
    }
    index(part.Number, part.Text())
}

// One page by its number, from any goroutine.
page, _ := f.Page(12)
part, _ := page.Part()

// More than a part has: lines, their font and size, and the box of every word.
lines, _ := page.Lines()
for _, line := range lines {
    fmt.Println(line.Font, line.Size, line.Text)
    for _, word := range line.Words {
        fmt.Println("  ", word.Text, word.BBox)
    }
}
```

Options are `gofastcore.Options`: `Workers`, `Images` (a block for each image, which is the default; its data too; or none), `Password`,
`Keys` (private keys, for a file encrypted for a certificate), `Parts` (a range of pages), `Limits`, `Spans` and `Child` (an
extractor for attached files).
Settings that only PDF has are fields of `gofastpdf.Extractor`. The
[package documentation](https://pkg.go.dev/github.com/go-fast-docs/go-fast-pdf) says what each does for PDF.

## What it reads

- **Text** - fonts with and without ToUnicode maps, composite fonts, the standard encodings, the Adobe
  Glyph List; ligatures and Arabic presentation forms are written as their letters
- **Paragraphs and reading order** - lines are joined into paragraphs, and an entry of a table of contents
  that has a leader is one of its own; in a tagged PDF a paragraph (P) of the structure tree ends one
  where its last line ends a sentence; a word broken at the end of a line is whole again where the
  document has it whole elsewhere, and keeps its hyphen where nothing says; columns (where the page draws
  a line of each in turn on one baseline too), tables drawn by rows, and pages drawn out of order are put
  in reading order; in a tagged PDF the order of the structure tree decides where the white space of the
  page leaves it open; text written from right to left (Hebrew, Arabic) reads in the order it is written,
  with numbers and Latin words in it from left to right, and its columns from right to left; text in the
  vertical writing mode (Chinese, Japanese) reads down each column, and its columns, and the blocks of the
  page set side by side, from right to left
- **Running headers and footers** - titles, dates and page numbers that the pages repeat in their margins
  are tagged, and the renderers leave them out; those the file declares (Pagination artifacts in the margins)
  are taken as declared, on every page, a single page read by itself too; a paragraph split by a page break is joined again
- **Footnotes** - a small paragraph under the text of a page that starts with the mark of a note is a
  footnote block, with its mark as its marker; a number is taken for a mark only where the page also
  sets it raised, as a superscript, so the house number of an address at the foot of a letter is not;
  a paragraph that goes on to the next page is continued past the notes under it
- **Headings** - from the structure tree of a tagged PDF or the outline where they name them, otherwise by
  size and weight, with levels
- **Tables of tagged PDFs** - table blocks with the grid the structure tree gives: header rows, merged
  cells, and tables over several pages continued
- **Tables in files without tags** - found by the rules they are drawn with, a grid or only rules
  across the table, by the shaded boxes of their cells where each cell is drawn as one, or by how their
  text lines up in columns: cells of several lines, cells over several columns and header rows set in bold; columns
  of prose, boxes around paragraphs, lists, tables of contents set with dot leaders and code are not taken
  for tables; a table of contents without leaders is taken for a table of its titles and page numbers.
  A table found by how its text lines up is one block however many rows it has: the work of finding it
  grows with the rows in proportion, and what bounds it is what bounds the page: the text budget
  (`Limits.MaxTextBytes`) and the bound on the text of one page (16 MiB or 524,288 pieces).
  Looking for ruled tables costs about 5 percent; `Extractor.NoRuledTables` turns it off
- **Descriptions of figures** - in a tagged PDF, the first image of a figure has the alternative text the
  figure gives, once for the figure; with no image blocks (`--images none`, `ImagesNone`) the text is kept
  where that image stands, as a `note` of type `attribute` (`Alt`), with the reasons the image block would
  have (`hidden`, `no_ink`: What the file declares); an image of no figure, or of a
  figure with no alternative text, gives no block then. A figure with no image, a chart or a logo drawn with
  lines and areas, or text alone, has its description as such a note with every `Options.Images`: where an
  image in its place would stand, before the labels on it, with the box of what is drawn of it. A figure of
  which the page draws nothing gives none. For an XPS document see "XPS and OpenXPS", Images
- **Descriptions of formulas** - in a tagged PDF, the alternative text of a formula: words from Word ("cap S
  equals square root of ..."), the LaTeX source from LaTeX. The signs drawn stay in the text as they are, and
  the description follows the block that holds them, as a `note` of type `attribute` (`Alt`) with the box of the
  formula, once for each formula, in the order they are drawn; it is `hidden` or `no_ink` when all the formula's
  text is. A formula drawn without text, as an image or with lines, is described as a figure is
- **List items** - bulleted and numbered, with their markers and how deep they are nested; in a tagged
  PDF, the items of the lists of its structure tree, with their labels as markers, also where the bullet
  is drawn and not written
- **Bold, italic and links** - with `Options.Spans`: spans by the fonts of the words, and links to web
  addresses or to pages of the document (`#page=N`). A cell of a table whose text a link covers links
  there (`Table.Cells`), by the rule that makes a word a link's text; a link over several cells goes to
  the one it covers most, and a cell under several links takes the one that covers most of it. An image that is a link has its address in
  `Image.Href` with spans or without: by a tagged PDF's Link element around its figure, or by the link
  that covers it
- **Anchors** - the identifiers of the elements of a tagged PDF, and with `Options.Spans` the names of
  its destinations, on the blocks they name (`Loc.Anchor`)
- **What the file declares** - text that the file switches off or draws with no ink keeps its reason
  (`hidden`, `no_ink`) and is never dropped: see below. The text of a scan, drawn with no ink, has its
  headings, tables, lists and running headers and footers found as other text has
- **Encryption** - RC4, AES-128 and AES-256, with user and owner passwords, and files encrypted for a
  certificate, with the private key (`Options.Keys`); the crypt filters of versions 4 and 5 for streams
  (`/StmF`), strings (`/StrF`) and attached files (`/EFF`, `/StmF` when there is none), and the filter a
  stream names itself (`/Crypt`). A file that the password or the keys do not open is an error
  (`ErrPasswordRequired`, `ErrWrongPassword`, `ErrKeyRequired`), with one exception: a file that encrypts
  only its attached files (`/StmF` and `/StrF` are `Identity`) is read, since everything else in it is in the
  clear, and each attached file is listed by its name with `child.encrypted` (error), with or without a child
  extractor; nothing of it is handed on. The document says so itself too, for a consumer that looks at no
  attached file: `input.unread_content` (warning), "the file is encrypted and was not opened", with why, what
  was read and how many attached files were not opened. An attached file is the stream that a file
  specification names in its `/EF`, whatever the stream's `/Type` says. `Metadata.Encrypted` is set for every file that has an encryption
  dictionary, this one included; `input.decrypted` is there when a password or a key opened the file, and
  names the ciphers, that of the attached files where it is another. A crypt filter of the public-key
  handler whose attached files are for other recipients than the rest of the file is not read: those files
  are `child.failed`
- **Damaged files** - broken cross-reference data is rebuilt; a page that cannot be read is reported in
  its place and the rest is returned
- **Images** - a block for every image, where it stands among the text, with its position and size (an image
  in the cell of a tiling pattern once on a page, at the box of the largest area the pattern fills there); on
  request its data, which is the picture as the page shows it: the right way up, in its colours and with its
  mask (The data of an image, below)
- **Forms and annotations** - what a filled form field, a stamp or a note on the page displays is read as
  text of the page; what is written in a comment is a `note` block with its author and date, after the text a
  highlight, underline or strikeout marks (where a tagged PDF's tree puts it) and at the end of the page for
  a sticky note; what a link or
  another annotation that is not markup writes in its `/Contents` is an `attribute` note at its place; the value
  of a field that displays nothing is a block with the field's name; who signed a signature, why, where and
  how to reach them are `attribute` notes at its field, and so is a field's tooltip (`/TU`, what a screen
  reader says for it); the options of a list or combo box
  are a `choices` note. What a sound, movie, RichMedia or 3D annotation writes as its note (`/Contents`) is
  read like any other note
- **Outline, page labels, document information, attached files** - a page's label (`/PageLabels`: `xii`,
  `A-7`), the page a reader cites, is on every place on the page, as `Loc.PageLabel` (JSON `page_label`): each
  block, each row of a table (`Table.RowLocs`) and a file attached to the page (its `Source.Origin`); it is
  also the part's `Name` where it is not the page's number. It is given wherever the file states one, also
  where it is the page's number, and never where the file states none; a label longer than 256 bytes is the
  part's name only, and the page says so (`limit.exceeded`). XPS states no page labels (a `PageContent`
  names its page's part and size, a page is numbered by its place in the document), so its pages have none;
  the metadata packet (XMP) gives the
  lists of authors and keywords as the file declares them, and what the document information leaves out;
  attached files, and the files associated (`/AF`) with the document, its pages, annotations, XObjects or
  structure elements (a Factur-X invoice's XML), are handed to a child extractor that you supply, each once
- **What a file stores and shows nowhere** - scripts, what a Launch action would start, the metadata packet, entries of the file's own making
  in the document information, form fields on no page, the filled-in data of an XFA form, text after the
  last `%%EOF`: read as text, never run, with `Attrs["stored"]` saying what each is. A page's scripts are
  on the page; the rest is in a last part of kind `stored`. The renderers leave both out unless asked
  (`RenderOptions.Stored`, or `StoredKinds` for some kinds only; the command's `-stored[=kinds]`). Every
  value is kept, a number, a date or an identifier too, once: a value of the packet that the metadata
  holds in the field its property fills, or that an entry of the document information of the same name
  gives, is not given again, nor is the same text twice among the items of one property. What programs
  keep for themselves is kept too: identifiers, the history of saves, the PDF/A identification, the size
  and format of a thumbnail (not its picture); a field of a structure (an action or a program of the
  history, the width of a thumbnail) is kept each time it is written, and an address given in
  `rdf:resource` (a licence) is the value of its property. The document
  information's `Trapped` is `Metadata.Extra["trapped"]`, as written
- **Dates** - a date of the document information, the metadata packet or an XPS document's core properties
  that is not a date that can be read is kept as written in `Metadata.Extra`, under the name of its entry
  in lower case (`creationdate`, `moddate`; `createdate`, `modifydate`; `created`, `modified`), with
  `input.repaired`. When an XPS document was last printed (`cp:lastPrinted`) is in
  `Metadata.Extra["printed"]`, go-fast-rtf's key for it, as the file writes it (`2026-03-01T09:21:44Z`);
  one that is not a date that can be read is there as written too, with the same warning. The core
  properties' `dc:identifier` is in `Metadata.Extra["identifier"]`, go-fast-html's key for an e-book's;
  their `cp:version` is not read
- **Trees repaired are said** - page labels out of the order of the pages are read for the pages they
  name; a page tree that leads back to itself, lists a page again or has a `/Count` that is not its
  pages, and an outline that leads back to an entry, are read as written: each says so with
  `input.repaired`
- **What is not read is counted** - the document's warning `input.unread_content`, worded by go-fast-core's
  `UnreadContentMessage` ("2 audio or video clips, 1 3D model"), counts what it holds of kinds that are not
  read: a sound or movie annotation, a screen annotation that plays a rendition, a sound that an action
  plays (each an "audio or video clip", as go-fast-ooxml and go-fast-msbin name one); a RichMedia
  annotation; a 3D annotation ("3D model"); the template of a dynamic XFA form ("XFA form template
  (dynamic form text not read)"); each script of an XFA form's template ("XFA form script"); a script
  whose stream could not be decoded whole (what was decoded is given) and a Launch action that names what
  it starts by other than text. Each annotation counts once however often pages list it, and a screen
  once however many renditions play in it. As for scripts, the pages that are extracted, the catalog
  and the form fields are looked at
- **Lines and words** - `Page.Lines` gives every line with its font and size and the box of each word
- **Not read** - the template of an XFA form (its filled-in data is read; a dynamic form's template and the
  scripts of any form's template are counted in `input.unread_content`); sounds, movies, renditions, RichMedia and 3D models (counted, their
  `/Contents` read); scripts are read as text and never run; of a signature, its bytes, certificates and
  validity (who signed, why, where and how to reach them are read); the text and paths of a tiling pattern's cell (its images are listed); the appearances of
  an annotation other than its normal one (rollover, down); page thumbnails, article threads and
  page-piece data

## XPS and OpenXPS

An XPS document (the XML Paper Specification, `.xps`) or an OpenXPS document (ECMA-388, `.oxps`) is a
package of pages that are fixed layouts: text, paths and images at stated places. Every function and the
command take one as they take a PDF file. What a file is, is told by its content, never by its name;
`Source.Format` is `xps` or `oxps`.

- **The same reading as PDF** - once its text is placed, a page is read by the code that reads a PDF
  page: reading order, paragraphs, headings, lists, tables by rules, shading or alignment, running
  headers and footers, footnotes, paragraphs over page breaks, bold, italic, `Page.Lines`. Sizes and
  boxes are in points
- **Text** - placed by the advances a page states or by the font's own, read from the font in the
  package; text written from right to left is given in reading order; glyphs without text are read by
  the font's table of characters; ligatures and presentation forms are written as their letters. Text
  of font size 0 is read where it begins, as a PDF's is, and so is text whose size is missing or not a
  number of 0 or more (`input.repaired`); text drawn through a transformation with numbers past 1e9 is
  read, its boxes bounded at 1e9 points (`limit.exceeded`). A page with no valid width or height is read
  as 816 by 1056 units (US Letter) for what it lacks (`input.repaired`). Of alternate content, the first
  `mc:Choice` that requires only the XPS or OpenXPS namespace is read, else the `mc:Fallback`
- **Images** - a block where a path is filled with an image, named by the image's part, with its size in
  pixels as its beginning states it (PNG, JPEG, TIFF; none for JPEG XR, and none, with a warning saying
  why, where that beginning is damaged or a bound leaves it unread); on request its bytes as the package
  holds them (PNG, JPEG, TIFF, JPEG XR), but a PNG or JPEG that the page shows turned or mirrored is written
  again the way the page shows it, and its ID is the part's name with the position after it, as `-r90` (The data of an image, below); and what the file says it shows. An image the package does not
  have, or one outside it, is a block with its place and what the file says it shows, and no ID
  (`input.stream_damaged`, `input.external_reference`). With no image blocks (`--images none`,
  `ImagesNone`), what the file says an image shows is kept where the image stands, as a `note` of type
  `attribute` with the name of the attribute that says it in `attribute`
  (`AutomationProperties.HelpText`, or `AutomationProperties.Name` where there is no help text), once
  for each image that says it; an image that says nothing gives no block. An image drawn with an opacity
  of 0 is `no_ink`, and so is that note (What the file declares of display, below)
- **What the document declares** - its outline; with `Options.Spans` its links (to an address, or
  `#page=N`) and the names it lists as addressable (`Loc.Anchor`); its story fragments, used as the
  structure tree of a tagged PDF is: paragraphs, list items, tables, header and footer; what a
  signature definition says its signature is to mean, as a `note` at the point where the signature goes;
  the core properties as metadata. An outline title or a core property longer than 64 KiB is cut there
  (`limit.exceeded`); an outline level that is not a whole number from 1 to 64 is read as 64 when it
  is above, as the whole number below it when it is a fraction between 1 and 64, and as 1 otherwise
  (`input.repaired`)
- **What the file declares of display** - text with no fill, a fully transparent fill (an alpha of 0, in
  `ContextColor` too) or an opacity of 0 is `no_ink`, the opacity of the canvases around it and of the
  path whose visual brush holds it counted (a brush named in a resource dictionary is read where the
  dictionary stands); a fill that names a resource not defined where it is used is
  a fill, not `no_ink`, and the page says so (`input.repaired`); nothing else is looked at. An image
  (a path filled with one) is `no_ink` by the same opacities: that of its path, of the canvases around
  it, of the path whose visual brush holds it, or an opacity of 0 of its own brush; XPS has no other
  switch that says an element is not shown (no visibility attribute, no layers)
- **Nesting** - Canvas elements and the visuals of brushes are read as such to 255 inside one another,
  alternate content to 256; an element nested deeper is read, with all it holds, as the text of its
  Glyphs, placed as the element around it places what it holds (the transforms, clips, opacity, names
  and links of the elements in it not applied, its paths and resources not read, its alternate content
  read by its fallback), and the page says how many (`limit.exceeded`). Elements nested deeper than 512
  in a page, or in a resource dictionary of another part that it draws on, are read as any other,
  their end tags counted and not matched to their start tags (go-fast-core's `xmlscan` `DeepNames`),
  and counted in the scanner's `limit.exceeded`. Neither the stack nor the memory a reading takes
  grows with the depth of the page or of the dictionary
- **Text after the end of the archive** - kept in the stored part (`after_end`), with
  `input.trailing_data`, as go-fast-ooxml keeps it
- **Damaged and encrypted files** - a cut archive is read as far as it goes: the documents and pages
  that what is left lists, and of those the parts it holds; an archive cut before the part that lists
  its documents, which writers often store last, or one without it, has for its documents the
  FixedDocument parts it holds (by their content type, or named `.fdoc`), read in the order it stores
  them, and says so (`input.stream_damaged`); one with none that lists a page is refused. A package whose
  list of documents is read to its end and leads to no fixed document that it holds (empty, naming none,
  or naming only parts that are not there), or is of another kind, has the FixedDocument parts it holds
  for its documents in the same way, and says so (`input.repaired`). A package whose
  relationships (`_rels/.rels`) do not lead to the part that lists its documents (an archive cut before
  them, which writers often store last too, a package without them, or relationships that break off or name
  no fixed representation) is read by that part all the same, found by its content type, else by its name
  (`.fdseq`), else by the FixedDocument parts as above, and says which (`input.repaired`); its core
  properties, which the relationships name too, are found the same way, by their content type, else by
  their name (`.psmdcp`), and read, the document saying how they were found (when several parts have the
  type or the name, nothing says which holds them: none is read, and that is said), and it is OpenXPS when
  the first list read declares that namespace. Relationships that are whole, name no fixed representation
  and no part of an XPS document, and name the main part of a document of another kind (an Office
  document, a Visio drawing, a 3MF model, a NuGet package's manifest), by the type of a relationship or by
  the content type of the part they lead to, say what the package is: it is not read by the names of its
  parts. A relationship of any other type (core or extended properties, a thumbnail, signatures, a type
  that nothing knows) says nothing of what the package is. Relationship types are compared in small
  letters, without white space or a slash after them and with http for https; a fixed representation
  named so is read, and that is said (`input.repaired`). A part that lists documents or pages
  and has the root element of one, in the namespace of XPS, says that the package is an XPS document: with
  no page it is a malformed one, and a list that breaks off is the error, with its place. A zip archive in which no document is found that way, and that is
  no PDF file either, is refused as a zip archive that holds no XPS document (`ErrUnsupported`;
  `ErrMalformed` when the archive is cut short), not as a PDF file, the message saying what is the case
  (no relationships part, relationships that name no fixed representation, the main part of another kind
  of document, a part that the relationships lead to with the content type of one, or parts named as those of a
  document that lead to no page). A package without
  a table of content types is read by what leads to its parts and by their names, and says so
  (`input.repaired`, as go-fast-ooxml does). A list of documents
  or of pages that breaks off gives what it names before the break, and the sound documents are read; a
  page with broken markup keeps what stands before the break, as do the relationships of a fixed
  document or a page, the outline, the signature definitions and the core properties, each saying so; a
  resource dictionary of another part that the package lacks is said (`input.stream_damaged`); a document type
  declaration in any part, the table of content types and the relationships included, is passed over,
  nothing it declares read (`input.repaired` says so); text in a font
  the package lacks is still read (`xps.font_unreadable`); an encrypted package (rights management)
  is refused with what it is, and so is a package with an encrypted zip member that the document is not
  read without, its table of content types, its relationships or a list of its documents or pages
  (`ErrUnsupported`, as go-fast-ooxml refuses an Office package with one; zip encryption is not read); a
  page that is an encrypted member is a part that failed, and the other pages are read
- **Not read** - print tickets and thumbnails (printer settings, and a picture of a page); the signer,
  date and place of a signature definition; digital signatures; `.dwfx` and OpenXPS 3D. Neither XPS nor
  OpenXPS has audio, video or a model of its own, so an XPS document raises no `input.unread_content`

The package, its XML and the encrypted envelope are read by go-fast-core's `opc`, `xmlscan` and `cfb`,
which every go-fast library that reads packages shares.

## Output

```json
{
  "schema_version": "0.5",
  "source": {"format": "pdf", "name": "manual.pdf", "mime": "application/pdf", "size": 48213},
  "metadata": {"title": "Technical Manual", "authors": ["A. Writer"], "extra": {"producer": "..."}},
  "outline": [{"title": "Introduction", "level": 1, "part": 1, "y": 72}],
  "parts": [
    {
      "kind": "page",
      "number": 1,
      "width": 612,
      "height": 792,
      "blocks": [
        {
          "kind": "paragraph",
          "text": "Figure 1 shows the component breakdown...",
          "origin": "inferred",
          "loc": {"bbox": {"x0": 72, "y0": 96.4, "x1": 540, "y1": 136.4}}
        },
        {
          "kind": "image",
          "image": {"id": "obj-12", "mime": "image/jpeg", "width": 1024, "height": 768},
          "loc": {"bbox": {"x0": 100.5, "y0": 200, "x1": 400.5, "y1": 350}},
          "attrs": {"color_space": "DeviceRGB"}
        }
      ]
    }
  ]
}
```

Coordinates are in points on the page as it is displayed (crop box, rotation and user
unit applied), with the origin at the top left.

## The data of an image

With `--images data` (`ImagesData`) the first block that shows an image has its data, and the data is the
picture as the page shows it, however the file stores it.

- **The right way up** - the file places a picture on the page by a matrix, which can turn or mirror it, and
  the page can be turned as a whole: a scan is often stored upside down and turned over where it is drawn.
  The data is given as it is seen, in one of eight positions: the right angles, and each mirrored. A picture
  drawn at another angle is given in the nearest of them.
- **In its colours** - samples and JPEG are made gray or RGB by the image's `Decode` array and colour space. A JPEG
  of four inks (CMYK), which other programs show as a negative or not at all, is one of those. Inks are made the
  colours measured of them in print ([Fogra](https://www.fogra.org)'s data of offset printing, FOGRA47L): cyan is a
  printed cyan, not the (0, 255, 255) of a screen. White paper stays white, solid black is black, and black alone
  a gray without a tinge.
- **With its mask** - a soft mask, a stencil mask or a range of colours left out is the alpha of a PNG. A mask
  can have more pixels than its image: in a scan stored in layers the image is a coarse layer of colour, and
  the mask is the letters. The data then has the pixels of the mask, each in the colour of the pixel of the image it
  lies in.
- **The layers of a scanned page as one picture** - a scanner that keeps files small stores a page as an image of the
  paper and, over it, its ink: images seen through a mask of one bit a pixel, or stencils painted in the colour of
  the ink. None of them alone is the page. Where a page is stored so, there is one image block for all of them:
  its ID is theirs, in the order they are painted, joined by `+` (`obj-38+obj-39`), `"attrs": {"layers": "2"}` says how
  many they are, its place is that of the paper, and with `ImagesData` its data is one picture of the page, with as many
  pixels as the finest layer has where it lies: a JPEG, gray where every layer is, or a PNG where every layer is
  gray and has one bit a pixel, is a stencil or is of one pixel, which is a page in black and white. A page is taken for one when an image covers half of it or more, and
  each image painted after that one lies within it, to half a percent of the page, the same way up, is seen through
  such a mask or is such a stencil, and has nothing painted before it since the image before that could show: text
  with ink, a path or a shading. The page has no text, or is a scan that holds its text (`part.image_text`); it is a page of a PDF, not of an XPS document; and a picture of more than 64 images is not made.
  Nothing is decoded to find that out, so the blocks are the same without the data, but in one case: where the data is
  asked for and one of the layers cannot be made as the page shows it, or there is no room left for the picture of
  all of them, each image has its own block and its own data, as on any other
  page. The colour of a stencil is read where the page writes it as gray, as red, green and blue or as four inks, in
  a colour space of the device or an `ICCBased`, `CalGray` or `CalRGB` one, without the profile; a stencil in another
  colour space is no layer.

| In the file | Given as |
|---|---|
| JPEG that is this picture as it is: upright, gray or RGB, with no mask | the file's own bytes, not decoded. Only an orientation in its EXIF data, which a PDF viewer does not follow and other programs do, is set to upright in the copy |
| Any other JPEG | decoded and written again: JPEG of quality 92, with half the resolution in colour (4:2:0), and the colour profile of the first where the colours are still its own; with a mask PNG |
| Samples of 1 to 16 bits (gray, RGB, CMYK, Lab, indexed, inks), CCITT fax, JBIG2, stencil masks | PNG |
| JPEG 2000 | decoded and written again: JPEG of quality 92, or PNG where the image has a mask, opacity of its own (`SMaskInData`), a table of colours or is a stencil |

`width` and `height` are those of the picture as it is shown, with `--images meta` too: of its mask, where
that has more pixels. So is the `id`:
`obj-12` is the image of object 12 the way it is stored, `obj-12-r90`, `-r180` and `-r270` are the same turned
clockwise, `obj-12-m` is mirrored left to right, and `obj-12-m90`, `-m180` and `-m270` mirrored and then turned
clockwise. An image drawn in two positions is two pictures, and each has its data once in the document; equal
IDs are equal data. The bounding box is where the picture is on the page, and does not depend on any of this.

A picture is always given whole, so that a program sees all that is in its documents. What a page does not
show — the part outside a clipping path (`W`, `W*`) or a form's `/BBox` — is stated, not done: `crop` says,
as parts of the stored width and height (`left`, `top`, `right`, `bottom`) and the stored `width` and `height`
in pixels, what the page cuts off, so that a program can cut the part shown itself. It is nil where the page
shows all of the picture.

What cannot be done is said. A JPEG that is damaged, or that a limit leaves no room for, is given as the file
holds it (its block then gives the type, the size and the ID it is stored with, which `--images meta` cannot know), and so is a JPEG 2000 image that cannot be
decoded; a picture whose mask cannot be read is given without it, one whose mask
is too fine for the limits with its own pixels, and one whose
colours are mixed with those of a matte (`/Matte`) keeps them so. The page has the warning
`image.as_stored` with the number of such images and the reason for the first, and `limit.exceeded`
where it was a limit. An object of more than 65,536 elements that an image names as its colour space,
colour key, decode array or filters is not read: the image is read as if the entry were not there, and the
file says so with one `limit.exceeded`.

What is decoded for pictures is counted apart from what the pages take, so that asking for the data never costs a page or its text. It follows
from the limit on decoded bytes (`--max-decoded-bytes`), and so does the data handed on:

- **Work**: 16 times the limit may be decoded and made for pictures, so 16 GiB and 128 times the size of the file by default, and
  16 times whatever smaller limit is set. A letter page scanned at 600 dpi in black and white takes 4 MB of it, and one at 300 dpi in colour 59 MB
  as samples, or 34 MB as a JPEG that is written again: 1,000 pages of the first kind take a quarter of it. Once it is used up, a JPEG is given as the file
  holds it, and an image of any other kind has no data.
- **Data**: the data of all images together is at most the limit. The first image past it, in the order of the pages, and all
  after it have none.

The pages of the images that are cut say so (`limit.exceeded`).

Decoding a JPEG and writing it again takes from 4 (plain gray) to 66 milliseconds (noise with a mask, written as PNG) for a
million pixels on one core. The pictures are made beside the pages, and both share the workers: no more run
at a time than `--workers` says. Each is made once however many pages show it, and the result is the same for any number. Most documents have no such JPEG and
take no longer for it. A report of 2,410 pages, 423 MB, with 38,000 pictures in CMYK, most of them tiny:

| With the data of the images | 1 worker | 4 | 12 | 24 |
|---|---|---|---|---|
| Time | 20 s | 7 s | 4 s | 4 s |
| Peak memory | 1.8 GB | 2.0 GB | 2.4 GB | 2.6 GB |

On one core 7 of the 20 seconds go into the JPEG pictures that are decoded and written again. (At most 12 cores were used, for 24 workers too.)

## Scanned pages that hold their text

Many scans have text under the picture: a scanner or another program recognised it (OCR) and put it on the page,
where it can be searched and copied but not seen. **That text is somebody's OCR and can be wrong or incomplete.
The picture is the original. So by default you get both**: the text, marked `no_ink` where the file draws it so, and the picture.

Such a page says what it is:

- The page has the warning `part.image_text` (info): "pictures cover 100% of the page; 1975 of its 1975 characters have
  no ink or lie under a picture". It is given when pictures cover at least half of the page, and at least half of its characters
  are drawn with no ink, or 85% of them are either drawn with no ink or painted first and then covered by a picture. Spaces are not counted.
- Each picture with such text in its box says how many characters, on any page: `"attrs": {"text_under": "1975"}`.
  None there means no such text. A scan with none, or with very few, still needs OCR.

Both are facts of the file. Neither says that the text is right. A page of pictures with no text has `part.image_only`, as before.

To work with the text alone, and not pay for the pictures, hold them back: `Extractor.SkipScanImages`
(`--skip-scan-images 200`), off by default. With `ImagesData`, the pictures on pages with that warning and at least that many
such characters then have no data. They are not decoded, which saves time. They are still listed, with place and size, and say why they are
empty: `"no_data": "part.image_text"`; the warning says it too. Pages with fewer characters, scans without text and all other pages
keep their pictures. A picture that is also on such another page has its data there.

132 files that are mostly scans, 17,684 pages, read with `--images data` and one worker:

| `--skip-scan-images` | Time | Data of pictures | Pages held back |
|---|---|---|---|
| 0 (default) | 48 s | 1,082 MB | 0 |
| 200 | 27 s | 505 MB | 10,746 |
| 1 | 18 s | 341 MB | 12,376 |

**What you lose**: whatever is only in the picture. On about one in five of the scanned pages looked at for this, that was a figure or an equation;
on some it was a signature or a note by hand.

Not found: a scan whose picture covers less than half of the page, because it was cut to the printed area. In the other direction, a designed page
whose pictures cover it, with hardly any text but what is hidden, is marked too, which is why the setting takes a number: of 4,950 pages of brochures,
magazines, slides and picture books 54 had the warning, and one of them, a photographed flyer, 200 such characters or more. A picture that can be seen through (a stencil, a mask,
an opacity below 1, a blend mode, a pattern) is not taken to cover what was painted before it, and neither is one cropped to a shape other than a rectangle.
Of a picture cropped to a rectangle, the part that shows counts; of one cropped to another shape, the box of that shape counts as part of the page covered. In XPS the same holds, but only for text
with no ink: whether an XPS picture can be seen through is in its data, which is not read for this, and a picture counts whole there, cropped or not.

## What the file declares

This library extracts everything a file contains and reports what the file itself declares about it. It
does not judge whether a reader can see text, nor whether text is harmful; the absence of a reason says
nothing about either. Judging that is outside this library.

A block carries a reason in `Block.Display` only where the file states, by one switch or one value, that
its text, or its image, is not shown or is drawn with no ink. Following the file's own inheritance (forms,
transparency groups, membership dictionaries) is reading the declaration. An image has its reasons by the
switches that give text its own (optional content, the fill's opacity), read by the same code; the last
two rows of the table say which.

| Reason | What PDF declares |
|---|---|
| `hidden` | Optional content (a layer) that is off in the default configuration: `/OFF`, `/BaseState /OFF`, or a membership dictionary whose visibility expression (`/VE`), or else whose policy (`/P`), its layers make off |
| `hidden` | An annotation with the Hidden or NoView flag: its text, and the value of such a form field |
| `no_ink` | Text in render mode 3 (neither filled nor stroked), or 7 (clip only) when nothing is painted through the clip |
| `no_ink` | Text whose opacity is 0 for what its mode paints: `/ca 0` for the fill, `/CA 0` for the stroke, by its graphics state or its transparency group |
| `hidden` | An image drawn in optional content that is off (a marked sequence, a form, also through the forms it draws), in the appearance of an annotation with the Hidden or NoView flag or in optional content that is off, or an image XObject whose own `/OC` is off. An inline image and an image mask are images here |
| `no_ink` | An image painted with an opacity of 0: `/ca 0`, the fill's, which paints an image and an image mask, by its graphics state or its transparency group. `/CA`, the stroke's, says nothing of an image, and an image has no render mode |

An image of a tiling pattern's cell is one block for all the areas the pattern fills (Images, above): it has
a reason only when the reason holds for every one of them, or is said in the cell itself. With no image
blocks (`ImagesNone`), the note that keeps what the file says an image shows has the reasons the image
block has with them.

The searchable text of a scanned page is text in render mode 3 over the picture of the page, so it is
`no_ink`: leaving out `no_ink` leaves out a scan's text. The page says that it is such a page (Scanned pages that hold their text, above).

**Not judged:** colour against what is under the text, its size, where it is on the page or whether it is
on the page at all, what is painted over it, clipping paths, soft masks, blend modes, how much of the page
an image covers (the page gives some of this as numbers, with `part.image_text` and `text_under`, and no text gets a reason by it); of an image, also its own mask or soft mask, its samples (an image that is all one colour,
or all transparent) and its size. **Characters are kept** as the file gives them: zero-width characters, Unicode tag
characters and bidirectional controls stay in the text.

Nothing is left out: you decide, for instance with `RenderOptions.ExcludeDisplay`. Text with a reason is
laid out apart from the rest: its lines are never joined with those of text with other reasons, or none. The stored
part, the document information, the outline and the names of attached files are not shown on a page and
have no reason: where they are says what they are.

Text outside the page is in the document like any other, with the box that says where it is: the notes of
a printer beside the trim marks, text moved off a page and not deleted. It has no reason, since no switch
of the file says it is not shown. `Extractor.NoOffPageText` (`--exclude-off-page`) leaves out the text
that is wholly outside the visible box of its page; a run of text that is partly on the page stays whole.
That is a rule of position, which you choose, and not a judgement of this library: it is off by default.

## Warnings

A page that could not be read whole, or not as it is written, says so in its `warnings`, and so does the
document for what belongs to no page. Most codes are those all go-fast libraries share
([go-fast-core](https://github.com/go-fast-docs/go-fast-core), Warnings). These are this library's own:

| Code | The fact it states |
|---|---|
| `pdf.glyph_text_assumed` | characters of a font that does not say what its glyphs are were read as the characters their codes stand for |
| `pdf.glyph_text_by_outline` | glyphs the file gives no text were read by their outlines, those of the Noto Arabic fonts the library knows |
| `pdf.font_missing` | text is set in a font that the page's resources do not define |
| `pdf.content_stream_damaged` | a content stream is damaged; what came before the damage was read |
| `pdf.content_stream_unreadable` | a content stream could not be decoded, is not a stream, or is not in the file |
| `pdf.content_bytes_skipped` | bytes of a content stream are not valid syntax and were skipped |
| `pdf.object_unreadable` | an object could not be read |
| `pdf.page_tree_damaged` | a node of the page tree is not what it should be |
| `pdf.xref_section_unreadable`, `pdf.xref_entry_unreadable` | a section of the cross-reference data, or an entry of it, is unusable |
| `pdf.string_undecryptable` | a string of an encrypted file could not be decrypted |
| `xps.font_unreadable` | text of an XPS page is set in a font the package does not have or that cannot be read |

## Untrusted files

The library is made to be given files from anywhere. Every size that a file decides is bounded: the
input (1 GiB by default), what its streams decode to (1 GiB and 8 times the size of the file together, 64
MiB each; 16 times as much again for the data of images, where that is asked for, of which no more is handed on than the limit), the text and the blocks of the document (256 MiB and 8 times the size of the file), pages,
objects, nesting, the text and the shapes of one page. Decoded bytes and text
are counted for a document and the files attached to it together. Fonts, object streams and the pages of the page
tree count against the limit on decoded bytes, and the pages read side by side decode no more than what is left of
it together, and hold no more text than the limit on text, so the memory of a reading follows its limits whatever
the file stands for and however many workers read it, but for what [SECURITY.md](SECURITY.md) says is not bounded. For an XPS document the same limits bound what its package
decompresses to, counted page by page. A limit that cuts a document is reported as a warning or
an error, never passed over. When `Extract` fails because its input could not be read, `errors.Is` finds both `ErrMalformed` and the reader's own error; when the context is done, the error is the context's. The library sets no limit of time of its own: a program sets one by giving `Extract` a context with a deadline (`context.WithTimeout`), and a service that reads untrusted files must. Reading stops when the context ends, also inside a long page and, in `Extract` and `ExtractFile`, while a
file whose cross-reference data is unusable, or wrong about an object, is scanned for its objects. One opened
file can be read from many goroutines, and the result is the same for any number of workers.
[SECURITY.md](SECURITY.md) has the threat model, every default, and how to report a problem.

## How it is tested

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

## Limitations

- **Columns drawn row by row** - where a page draws a line of one column, then the line on its baseline in
  the other, the two are read apart only when both are columns of prose whose sentences run on from line
  to line, set apart wider than the spaces between their words, over more than three lines. A gutter
  narrower than the font size leaves the two strings one string as the page draws them, and the two lines
  are read as one
- **Paragraphs set double among lines set single** - two lines are one paragraph only if their baselines
  stand no further apart than the distance most common between the lines of the page outside its tables,
  as a multiple of the font size (where fewer than three pairs of lines show it, 1.2), and no further than
  the nearest lines over and under them, with a quarter of the font size to spare. Lines further apart than
  is common on the page are one paragraph only if they stand as evenly as the lines next to them and the
  sentence visibly runs on: the upper line ends in a letter or a comma, and the lower one begins with a small
  letter. A line in bold over one that does not start in bold is a heading and is not joined. Even spaces alone
  do not join lines, for the entries of a form have them too. So on a page where most lines are set single, a
  paragraph set double is cut where one of its lines ends with a sentence or the next begins with a capital, a
  digit or a letter of a script without small letters
- **Structure** - a table without tags is found only where its columns stand apart with white space,
  rules or the shaded boxes of its cells; one whose columns are set close together with none of these is
  paragraphs, a row a line with its cells apart by tabs. Headings are found by the outline and by type; a
  heading set like the text around it is not found. In a file without tags, list items are found by their
  markers; a list set without markers is paragraphs. A number or a letter is a marker where the page has
  the next or the one before it; by itself only before a letter, where a list or a paragraph starts, so an
  item alone on its page can be read as a line of the text above it; a number in square brackets
  (`[3]`, an entry of a list of references) never by itself. A footnote is found by its mark, its smaller type
  and its place under the text of the page; one without a mark, or set as large as the text, or marked
  with a number that the page nowhere sets raised, is a paragraph
- **Scripts written from right to left** - a line's direction is that of the letters at its ends or of
  most of its words, and in a paragraph that of most of the paragraph's text, so a paragraph of Hebrew or
  Arabic that is mostly Latin words can be read from left to right. Columns are read from right to left
  where most of their text reads so. Glyphs that a font leaves without a character are read by their
  outlines only for the fonts built in (Noto Sans, Naskh and Kufi Arabic, Regular and Bold, of one
  version each, which Firefox embeds), and the page has the warning `pdf.glyph_text_by_outline`; in
  other fonts they are not read
- **Fonts without any mapping** - the encodings and glyph names of embedded Type 1, CFF and TrueType
  programs are read, and the legacy Chinese, Japanese and Korean encodings are built in. What no table
  says cannot be read: Type 3 fonts, TrueType subsets without cmap and post tables, CID-keyed CFF fonts
  of no collection. Their glyphs are read by their codes where those are ASCII, or reported as unmapped
- **Characters U+0080 to U+009F** - go-fast-core's text conventions read these code points as windows-1252
  characters; this library does not. On a page they are U+FFFD, with the warning `text.unmapped_glyphs`,
  because there the number is a glyph's: four of the development files have them on their pages, 226 in all,
  from ToUnicode maps and `/ActualText`, every one for a bullet of a Wingdings font, for which the
  windows-1252 character is wrong or does not exist. In the strings outside the content of the pages they
  are removed and counted (`text.control_characters_removed`), and U+0085 becomes a space; three of the
  development files have 14, in meaningless characters at the end of descriptions of figures, and none of
  the 14 has a windows-1252 character
- **Vertical writing** - glyphs set down the page all advance by the font's default (`/DW2`); the
  advance of each glyph (`/W2`) is not read
- **Passwords** - for AES-256 (revisions 5 and 6) a password is used as UTF-8 as given, without the
  SASLprep normalisation the standard specifies; a password already in that form is unaffected
- **Images** - images that cannot be made PNG are listed without their data:
  samples of other than 1, 2, 4, 8 or 16 bits, samples of 1, 2 or 4 bits under the TIFF predictor, a Pattern colour space, inks whose function cannot be
  read or would take too long, damaged data, JBIG2 data with colours or in the template with 12 movable pixels; the warning `image.unsupported_encoding` says why. JBIG2
  data that is damaged in part gives what could be read of it, with `input.stream_damaged`. CMYK is made RGB by one formula for all files, without the colour profile a file may have,
  and CalRGB is read as RGB, so their colours are near but not as a profile would make them. A sampled function (type 0) that asks for
  cubic interpolation (`/Order 3`), in the function of a Separation or DeviceN colour space, is interpolated linearly, so the colours
  it gives can differ a little from those of a viewer that interpolates it as a cubic. JPEG 2000 that cannot be decoded, or
  that a limit leaves no room for, is given as the file holds it (`image/jp2`), and the warning `image.as_stored` says why (The data of an image, above)
- **Tagged PDF** - of the structure tree, headings, tables, lists, the descriptions of figures and formulas, where its
  paragraphs (P) end and the identifiers of its elements are read, and its order where the white space of
  a page leaves the order open; where white space separates blocks it decides, so a text box that a word
  processor puts in the tree where it is anchored is still read where it stands. The tree's nesting of lists is not used: their levels are found by indent
- **No OCR** - text that is under a scan is read as the file has it, right or wrong (Scanned pages that hold their
  text, above). A scan without a text layer gives its images and the warning `part.image_only`. A page
  has it when at least one image is drawn on it, nothing drawn on it gives a text block (text of spaces
  alone gives none; text with a display reason gives one) and no annotation or field of it gives a block.
  What the file says an image shows (a figure's `Alt`, an XPS image's `AutomationProperties` text) is the
  image's, not text of the page: such a page has the warning whether its images are described or not, with
  every `Options.Images`, `ImagesNone` (`--images none`) too, where the descriptions stand as notes. A
  page that failed, or that a limit on decoded bytes left partly unread, has neither it nor `part.no_text`.
  An XPS page is the same, with the notes of its signature definitions for the blocks of annotations and
  fields; one that failed, or of which the limit on decoded bytes left nothing read, has neither
- **Media and dynamic XFA forms** - sounds, movies, renditions, RichMedia and 3D models are not read,
  only counted (`input.unread_content`). Of an XFA form, the filled-in data is read (stored part); its
  template is not. A static form draws its captions and text on its pages, where they are read; a dynamic
  form, one whose catalog says `NeedsRendering true`, has pages that show only what a viewer without XFA
  shows, and its text is in the template: it is counted. A dynamic form whose catalog does not say so is
  read as a static one and not counted
- **XPS and OpenXPS** - an entry of the outline has its page but not its place on it. The content of a
  visual brush is read once, where the brush paints, however often it repeats; a visual brush that is a
  named resource is read where its resource dictionary stands. Glyphs set sideways are placed along
  their line as upright ones are, by the height of each. Paragraphs that the story fragments declare
  stay `inferred`, since their text is put together from the page. A table, a list or a header declared
  by story fragments is tested on documents made for the tests only: no public file has one

## How it works

```
PDF file → objects and cross-references → content interpreter → layout → document
           (internal/file, syntax)         (internal/extract)   (internal/layout)
```

1. **Nothing is decoded that is not needed:** image and font streams are not touched during text extraction, and a JPEG that is the picture on the page is handed on undecoded.
2. **Streams are decompressed by a decoder made for a slice in memory** (`go-fast-core/inflate`, written here and moved to go-fast-core for every library), about twice as fast as the standard library's, which has to serve a reader.
3. **Fonts are parsed once** per document and shared by all pages.
4. **Pages are independent:** each worker fills one part, and the parts are put together in page order.
5. **Drawing operators are skipped without converting their operands**, which keeps pages full of vector graphics cheap.
6. **The layout keeps the order in which a page draws its text wherever the geometry does not speak against it**, and uses it to choose between readings the geometry leaves open (a table drawn by rows against two columns).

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

## License

MIT License - see [LICENSE](LICENSE). Notices for the tables generated from published data are in [NOTICE](NOTICE).
Changes are listed in [CHANGELOG.md](CHANGELOG.md). Changes not yet released are in [`changelog.d`](changelog.d), one file for each.

Copyright (c) 2025 Andrew O'Shei
