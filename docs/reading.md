# What it reads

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
  (`hidden`, `no_ink`) and is never dropped: see [What the file declares](display.md). The text of a scan, drawn with no ink, has its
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
  mask ([The data of an image](images.md))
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
