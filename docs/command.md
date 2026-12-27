# The command

## Command line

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
`--exclude-display[=reasons]`, `--exclude-notes[=kinds]` (leave out comments and other notes), and `--children` (on by default: a line naming each attached file;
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
is ever replaced (go-fast-core's documentation, Images). A picture with no file, as without this option or one whose data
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
