// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

// Package gofastpdf extracts the text and structure of PDF files into
// the document model shared by the go-fast libraries
// (github.com/go-fast-docs/go-fast-core). It uses the standard library and
// go-fast-core only, starts no program, fetches nothing, runs
// nothing that a file contains, and does no OCR.
//
//	doc, err := gofastpdf.ExtractFile(ctx, "report.pdf", nil)
//	fmt.Print(doc.Markdown())
//
// # Two ways to read a file
//
// Extract and ExtractFile return the whole document at once: its parts,
// and with them the document information, the outline, the attached
// files and the warnings. That is the entry point every go-fast library
// has, and Extractor is its form as a gofastcore.Extractor.
//
// Open, OpenBytes and OpenReaderAt return a File, which reads nothing
// of the pages until it is asked:
//
//	f, err := gofastpdf.Open("report.pdf", nil)
//	defer f.Close()
//	for part, err := range f.Parts(ctx) {
//		...
//	}
//
// File.Parts hands out the parts in page order, reading several pages
// at a time, and keeps none of them: a file of any number of pages is
// gone through in the memory that the file, a few pages and a bounded
// amount of what was parsed take, plus about two hundred bytes for each
// page of the file. File.Page gives one page by its number, from any
// goroutine. Page.Lines gives more than the part has: the lines of the
// page with the font and size of each and the box of every word.
// File.Document is Extract on an open file.
//
// The parts are the same whichever way they are read, with one
// difference for image data, which Page.Part describes. What Extract
// puts in the document as a whole, a File gives by its methods
// Metadata, Outline and Warnings; the last is final only when every part
// has been produced, since a page can add to it.
//
// Reading stops when the context ends, between pages, inside a page
// whose content is long or is in many streams, and, in Extract and
// ExtractFile, while a file whose cross-reference data is unusable is
// scanned for its objects (Open has no context, and is not stopped).
// Nothing is printed: what goes wrong is an error or a warning in the
// result.
//
// Settings that only PDF has are the fields of Extractor, whose methods
// are the functions of this package: the size one stream may decode
// to, how much of what was parsed is kept, whether tables are looked
// for by their rules, and whether text wholly outside its page is left
// out.
//
// The command gofastpdf, in cmd/gofastpdf, writes files as JSON,
// Markdown or text.
//
// # XPS and OpenXPS
//
// The library also reads XPS documents (the XML Paper Specification,
// version 1.0) and OpenXPS documents (ECMA-388). Both are packages, zip
// archives of parts as a Word file is, whose pages are fixed layouts as
// those of a PDF are: runs of glyphs at stated places on pages of a
// stated size. Every function and method here takes them as it takes a
// PDF file, and what a file is, is said by its content: Source.Format is
// FormatXPS or FormatOpenXPS, by the package and not by the name of the
// file, and File.Format says the same of an open file.
//
// Their text is placed by the advances the page states or else by those
// of the font, which the package holds, and is then read as that of a
// PDF without tags is: put in reading order and made into paragraphs,
// headings, lists and tables, the pages compared for their running
// lines, footnotes found and paragraphs followed over page breaks. Text
// written from right to left is given by such a document in the order
// it is read. The size of a page is in points, its units of 1/96 inch
// converted, so that the PDF and the XPS of one document have the same
// boxes; a page that states no width or no height that is a number above
// 0 is read as 816 units wide or 1056 high for what it lacks, with
// input.repaired. Text whose font size is 0 is read at that size, where
// it begins, as a PDF's is, and so is text whose size is missing or is
// no number of 0 or more, with input.repaired. Text drawn through a
// transformation with numbers past 1e9, or that are not numbers, is
// read, a coordinate of its boxes beyond 1e9 or -1e9 points given as
// that bound, with limit.exceeded. The
// metadata is the core properties of the package; one longer than 64 KiB
// is cut there, with limit.exceeded.
//
// What the file declares of how text is drawn is as little as for PDF:
// text of an element without a fill, which by the specification has no
// visible effect, and text whose fill or opacity is fully transparent,
// has the reason DisplayNoInk. The opacities of the Canvas elements
// around text are counted, and that of the Path whose visual brush holds
// it, but for a brush named in a resource dictionary, which is read
// where the dictionary stands. A fill that names a resource ({StaticResource name}) that is
// not defined where it is used is a fill whose brush is not known: its
// text has no reason, and the page says the name is not defined
// (input.repaired), as it says of any such name. Nothing else is looked
// at. An image, a path filled with one, has DisplayNoInk by the same
// opacities: that of its path, of the Canvas elements around it, of the
// Path whose visual brush holds it, and an opacity of 0 of its own
// brush. XPS has no other switch that says an element is not shown.
//
// A page whose markup is damaged yields what stands before the damage,
// with input.stream_damaged, and so do the relationships of a fixed
// document or of a page, the outline, the signature definitions and the
// core properties; one of these that the limit on decompressed bytes
// cuts is read to the cut, with limit.exceeded. So do the list of the
// documents of the sequence and the list of the pages of each document:
// the documents and the pages they name before the damage are read, and
// the document says which lists break off (input.stream_damaged); a
// document whose list cannot be read at all has no pages, and the others
// are read. A package that does not have the part that lists its
// documents (an archive cut before it, as writers often store it last,
// or one that lacks it) has for its documents the FixedDocument parts of
// the archive, those its table of content types declares so and those
// named .fdoc, read in the order the archive stores them, and the
// document says so (input.stream_damaged). A package whose list of
// documents is read to its end and leads to no fixed document that it
// holds (it is empty, names none, or names only parts that are not
// there), or is of another kind, has them for its documents in the same
// way, and the document says so (input.repaired). A package whose lists
// name no page before their damage, or without the list of its
// documents and with no FixedDocument part that lists a page, is
// refused with ErrMalformed; one whose lists the limit on decompressed bytes cuts,
// with ErrLimitExceeded. A package whose relationships (_rels/.rels) do
// not lead to the part that lists its documents (an archive cut before
// them, as writers often store them last, a package without them, or
// relationships that break off or name no fixed representation) is read
// by that part all the same: the first part its table of content types
// declares a FixedDocumentSequence, else the first named .fdseq, else by
// the FixedDocument parts as above; the document says which
// (input.repaired). The core properties, which the relationships name
// too, are found the same way, by their content type or else by their
// name (.psmdcp), and read, the document saying how they were found;
// when several parts have the type or the name, nothing says which
// holds them, none is read and that is said. The format is then
// FormatOpenXPS when the root element of the first list read declares
// that namespace its default. Relationships that are whole, name no
// fixed representation and no part of an XPS document, and name the
// main part of a document of another kind (an Office document, a Visio
// drawing, a 3MF model, a NuGet package's manifest), by the type of a
// relationship or by the content type of the part they lead to, say
// what the package is, and it is not read by the names of its parts; a
// relationship of any other type, the core or extended properties, a
// thumbnail, signatures or a type that nothing knows, says nothing of
// what it is. The type of a relationship is compared in small letters,
// without white space or a slash after it and with http for https, and
// a fixed representation named so is read and said (input.repaired).
// Relationships of the package that break off after they
// name that part are read up to the damage (input.stream_damaged). A zip
// archive in which none of this finds a document is read as a PDF file,
// which a zip archive can hold unpacked, and when it is none either it
// is refused as a zip archive that holds no XPS document:
// ErrUnsupported, or ErrMalformed when the archive is cut short. So is
// a whole archive in which nothing but the name or the content type of
// a part says XPS and no page is found by it; a part that lists
// documents or pages and has the root element of one says XPS, and
// such a package with no page is a malformed XPS document. The message
// says what is
// the case: no relationships part, relationships that name no fixed
// representation, the main part of a document of another kind, or
// parts that lead to no page. The
// table of content types must be sound in a whole archive; a cut
// archive's table is read up to the cut, and a package without one is
// read by the relationships and references that lead to its parts and
// by their names, and says so (input.repaired). A resource
// dictionary of another part, or an image, that the package does not
// have is said by the page (input.stream_damaged). A document type
// declaration in a part is
// passed over and the part read on, in the table of content types and
// the relationships too, which go-fast-core reads itself: nothing it
// declares is read or acted on, and input.repaired says so, each
// declaration once. A tag longer than go-fast-core's
// limit on one token (16 MiB) is cut there and read past, with
// limit.exceeded. Text in a font that the package lacks is read all the
// same, with WarnFontUnreadable. The envelope of an encrypted package,
// which a document under rights management is in, is refused with
// ErrUnsupported and what it is. A package with an encrypted zip member
// that the document is not read without (its table of content types,
// its relationships, a list of its documents or of its pages) is
// refused with ErrUnsupported too: the archive is whole, and zip
// encryption is not read. A page that is such a member is a part with
// part.failed.
//
// The paths of a page are followed as those of a PDF page are: the thin
// boxes and lines that run along its axes are the rules of tables, and
// the filled boxes the grounds of their cells, when they are painted. A
// path without a fill or a stroke paints nothing, and neither does one
// whose brush is a fully transparent colour or whose opacity is 0, which
// is how the areas of links are written. A path filled with an image is
// an image block where the path is: its ID is the name of the image's
// part, its bytes with ImagesData are those of the part (PNG, JPEG, TIFF
// or JPEG XR, as Image.MIME says), but for a PNG or JPEG that the page
// shows turned or mirrored, which is written again and named as the image
// of a PDF is (Options.Images, below); and its text is what the file says
// the image shows (AutomationProperties.HelpText, or Name). An image
// that the package does not have, or one outside it, is an image block
// too, with its place and its text and nothing else. With ImagesNone
// there are no image blocks, and what the file says an image shows is
// kept where the image stands, once for each image that says it: a
// block of kind note, of type attribute, with the name of the attribute
// that says it in Attrs["attribute"], "AutomationProperties.HelpText"
// or, where there is no help text, "AutomationProperties.Name"; an
// image that says nothing gives no block. What an image says it shows
// is the image's, not text of the page: a page of images alone has
// part.image_only whether they say it or not, with image blocks and
// with ImagesNone. Brushes,
// geometries and transformations named in a resource dictionary are
// followed, in the page or in a part of its own; a dictionary or an
// image outside the package is never fetched, and the document says
// input.external_reference. The content of a visual brush is read where
// the brush paints, once however often it repeats; when the brush is a
// named resource it is read where its dictionary stands.
//
// What a document declares of its structure is used. Its outline (the
// DocumentStructure part of each fixed document) is Document.Outline,
// each entry with the page it points at, by number or by a name the
// document lists as addressable; the place on the page is not given. A
// title longer than 64 KiB is cut there, with limit.exceeded, and a level
// that is not a whole number from 1 to 64 is read as 64 when it is above,
// as the whole number below it when it is a fraction between 1 and 64,
// and as 1 otherwise, with input.repaired.
// With Options.Spans, an element that names an address (NavigateUri, on
// text, on a path or on the Canvas around them) makes the words it
// covers a link, to the address as written or, for a place of the
// document, to "#page=N", and a cell of a table whose words it covers
// links there (Table.Cells), as in a PDF; and a name the document lists as addressable
// is the Loc.Anchor of the block that begins there. An image that such
// an element covers has the address in Image.Href, with spans or
// without.
//
// The story fragments of a page are used as the structure tree of a
// tagged PDF is. Lines the fragments declare to be one paragraph are
// one, and lines of two are two, however the page sets them; the
// paragraphs stay OriginInferred, since their text is still put together
// from the page, and so they are compared from page to page as any
// others. A declared list item is a list item with its marker, and a
// declared table a table with its merges, both OriginNative; a table
// that the page does not bear out, its cells not standing where its
// rows and columns say, is text again. The order of the fragments is
// evidence of the order of reading where the page leaves it open. What
// stands in a fragment declared the header or the footer of its page is
// a header or a footer block, OriginNative.
//
// What a signature definition says its signature is to mean (its
// Intent) is a note of the page the definition names, or of the first
// page of its document: a block of kind note after the content of the
// page, as what an annotation of a PDF says is, whose box is the point
// where its SpotLocation says the signature goes (StartX, StartY). Of
// alternate content (AlternateContent), the first Choice whose Requires
// names only the namespaces of XPS and OpenXPS is read, else the
// Fallback (ECMA-376 Part 3); a prefix is looked up in the declarations
// of the Choice, of the AlternateContent and of the Canvas elements and
// the FixedPage around them.
//
// A character reference that names no character XML allows (&#0;, a
// surrogate, a number past U+10FFFF) is read as U+FFFD, and so is a byte
// of a part written in UTF-8 that is part of no character. The page
// whose parts have such references or bytes says how many, each in a
// warning text.unmapped_glyphs of its own; the document says it of its
// properties, its outline and its signature definitions.
//
// The limit on decoded bytes bounds what the package decompresses to.
// It is counted page by page in the order of the pages, each page with
// its markup, its story fragments and the resource dictionaries it draws
// on, and a font with the first page that uses it, so that a document
// the limit cuts ends at the same page for any number of workers. Bytes
// after the end of the archive are reported (input.trailing_data).
//
// Not read: print tickets and thumbnails, which are printer settings
// and a picture of the page; of a signature definition, who is to sign,
// by when and where; digital signatures.
//
// # The document
//
// A document has one part per page, of kind page, numbered as the
// pages are in the file also when only a range is extracted. A part's
// Width and Height are the page as it is displayed, in points: the crop
// box, turned by the page's rotation and scaled by its user unit. Every
// box of a block is in that space, with its origin at the top left. A
// page label that differs from the page's number is the part's Name.
//
// Text blocks are paragraphs, in reading order. A PDF without tags
// does not say where a paragraph ends or in which order a page is read,
// so both are worked out from where the text is, and every text block
// has OriginInferred.
//
// A tagged PDF says which paragraph (P) its text is in, and that is
// taken where it ends a paragraph: lines that the layout would join are
// two paragraphs where the tree puts them in two, or one in a paragraph
// and one in none, and the first ends a sentence (its last character, past
// closing quotation marks and brackets, is a full stop, a question or an
// exclamation mark of any script, a colon or a semicolon). Where the
// first line does not end a sentence the layout's paragraph stands, and
// lines of one P are joined only as the layout joins them: files tag
// each line as a paragraph, or a heading or a label with the paragraph
// beside it, and say no more than that there. The blocks stay
// OriginInferred.
//
// A table of a tagged PDF, which the structure tree says is one (Table,
// with rows TR and cells TD and TH), is a block of kind table with
// OriginNative. Its grid is the tree's: a cell takes the first column
// its row leaves free, RowSpan and ColSpan make merges, and the leading
// rows in THead, or all of TH, are HeaderRows. The visible text of each
// cell is laid out by itself; text in a cell that the file declares not
// shown or drawn with no ink stays out of the table, a block of its own
// with its reason, as such text is anywhere. A table over
// several pages is a block on each, with the rows that are on that page,
// and the block on a later page is Continued. A table whose text the
// page does not bear out, a row reaching into the next or cells that do
// not follow each other across the page, is taken for a tree made badly:
// its text is laid out as if the tree had no table there.
//
// Elsewhere a table is found by how its text lines up, and its block has
// OriginInferred. Its rows are lines on one baseline; its columns are
// the white space that runs down between their cells, at the same place
// in every row; a cell that reaches over that space spans columns, as a
// merge. A region is a table only when it has two columns or more and
// three rows or more, most rows have text in several columns, the cells
// are short and lined up in their columns, and it is none of these:
// columns of prose, a list with bullets or numbers, a table of contents,
// code with its comments, names set in columns to be read down each,
// labels on a picture, or one label set again beside itself (the time
// scale of a schedule). A line set under a row closer than the rows are
// to each other continues that row's cells. The header rows are the
// first rows when they are all in bold and the rows under them are not,
// but for a fifth of their cells: bold used for emphasis here and there
// makes no header. Tables of the same columns set side by side, lists of
// different lengths each with a name and a value, are a table each, read
// down. Only the page's text is looked at, in no cell of a tagged table:
// text without a display reason, and text drawn with no ink, as a
// scan's, which keeps its reason on the table (see What the file
// declares).
//
// Before that, a table drawn with rules is found by them, and its block
// has OriginInferred too. The thin lines and bars a page paints along
// its axes are joined where they meet into a grid; its columns lie
// between its upright rules and its rows between its level ones, and a
// rule missing inside it joins two cells into one over several columns
// or rows. Text goes to the cell that holds the middle of each piece of
// it; a line that the grid's edge cuts through stays out of the table.
// Text that the page draws in one go across an upright rule, the
// entries of two cells set apart by a gap, is cut where the rule passes
// between its strings, which the interpreter knows exactly; a space
// inside a string is not cut. Where a table is ruled between its columns
// and not between its rows, each line of text in a band of the grid is a
// row, unless its lines run on as sentences do. Where entries of several
// lines stand beside codes of one, each line of the first column begins
// a row instead: lines of four words or fewer, each with a line of the
// next column beside it, where no entry goes on from one row to the
// next. A grid is a table when it has two columns and
// two rows or more, at least two rows with text in two cells, text in
// a quarter of its cells or more, and cells that are not paragraphs of
// prose (30 words at the median), and it is not the frame of a page or
// lines on a picture. The header rows are found as for tables found by
// alignment. A page that draws a great many lines, a map or a hatching,
// is not followed past 131,072 path operators. Extractor.NoRuledTables
// leaves ruled tables out, and saves what following the paths costs. A table whose columns
// stand apart neither with white space nor with rules is not found: its
// text is in paragraph blocks, a row a line with its cells apart by tabs.
//
// A paragraph that starts with the marker of a list item is a block of
// kind list_item: a bullet, a dash, or a number or letter that counts
// ("3.", "(a)", "iv)", "4.2.1"). The marker is in Block.Marker, out of
// the text, and Ordered says whether it counts; the renderers put it
// back in front. Every line that starts with a bullet, a dash before a
// letter or a number of several levels starts an item. One that starts
// with another number or a letter does when the page has the next marker
// or the one before it, in the same form, at the start of another line
// ("3." with "2." or "4."). A marker by itself does only before a letter,
// and only where it is the first of a list ("1.", "a)", "(i)") under a
// line that ends a sentence, or where its line would start a paragraph
// without it: "(515) 281-8373" is not an item, nor is a line of prose
// that breaks before the number of a page ("Id. at", "72. The court"),
// and an item alone on its page, set like the text above it, can be
// missed.
// Level is how deep the item is nested, by how far right its marker
// stands against the items before it on the page. Not markers: a
// decimal number, a year, an initial ("J. Smith"), an em dash (prose
// starts lines with it), an asterisk (more often a note), and a line
// with a tab after the marker, which is a row of a table. A numbered
// line set as a heading is a heading and keeps its number as Marker.
//
// A footnote is a block of kind footnote, inferred: a paragraph that
// starts with the mark of a note (a number of up to three digits before
// a letter that is not small or a quote, or up to three of the signs
// * † ‡ § before a letter), that is set smaller than the text of the
// document, and that has, in its column, text of the document above it
// and none below it. The mark is in Block.Marker, out of the text, and
// the renderers put it back in front. A note without a mark, as one that
// goes on from the page before, and a note set as large as the text
// stay paragraphs.
//
// In a tagged PDF, a paragraph whose text is all in one item of a list
// of the structure tree (LI, in L) is a list_item with OriginNative.
// The layout starts a paragraph at each item and never joins the lines
// of two items, so that an item whose bullet is drawn and not written
// is an item of its own; a second paragraph of the same item stays a
// paragraph. The marker is the item's label (Lbl) where the text starts
// with it; else a marker as above, where a capital before a full stop
// ("C.", "IV.") and an asterisk count too, or a mark by itself at the
// start: a symbol, a character that could not be read (U+FFFD), the
// "o" that word processors set as a bullet. An item with no written
// marker has none, and the renderers set a dash in front of it.
// Ordered is what the list's ListNumbering attribute says, or else
// whether the marker counts. Level is found by indent, as above:
// programs nest the lists of the tree in more than one way. Paragraphs
// outside the items of the tree can still be items by their markers.
//
// Headings are blocks of kind heading. In a tagged PDF, a block whose
// text is all part of one heading of the structure tree (H1 to H6, or H
// at the depth of the sections around it, through the role map) is that
// heading with OriginNative, and a page with such a heading has no
// other heading by type. A block that an entry of the
// outline names, on the page the entry points at, is a heading at the
// entry's level with OriginNative: the file says it is one. A level
// deeper than six, which an outline or nested H elements can give, is
// 6, with the real level in Attrs["level"] and the warning
// structure.heading_level_clamped on the part. Otherwise a
// short block is a heading when it is set at least 15 percent larger
// than the text of the document, or bold on one line where the text is
// not bold; its level is from its size, 1 for a title set about twice
// as large as the text, down to 4 for bold at the size of the text. A
// page with more such blocks than it can have headings, a map or a
// diagram, gets none by type. The size of the text of the document is
// the size most of it is set in, counted over the pages put in order so
// far and those that wait after them; a page read by itself uses its
// own.
//
// Running headers and footers are blocks of kind header and footer: text
// that the pages repeat at their top or bottom, a title, a date, a page
// number. Where the file declares them, text in an artifact of
// pagination (marked content /Artifact with /Type /Pagination) standing
// in the tenth of the page at its top or bottom, they are laid out apart
// from the page's text and have OriginNative, on every page, one read by
// itself too; such an artifact elsewhere on the page (programs mark the
// end of a cell that runs past the page so, or a watermark) is text of
// the page. Otherwise they are found by comparing each page with up to
// four pages on each side of it, among which the declared ones count.
// The renderers of the shared model leave them out unless
// RenderOptions.Furniture asks for them. A paragraph that a page break
// splits is marked Continued on the page where it goes on, and the
// renderers run its two pieces into one. The footnotes under the first
// piece do not end it: the block continues the paragraph, the nearest
// block of its kind before it, and the renderers write the paragraph
// whole and the footnotes after it.
// Both are decided as the pages
// are put in order, by Extract, File.Parts and File.Document; a page read
// by itself with File.Page is compared with nothing and has neither, but
// for the headers and footers it declares.
//
// What the annotations of a page display is part of the page: the
// value shown in a form field, a note written on the page, a stamp.
// Their appearances are read after the content of the page, as a
// viewer paints them, and their text is in the paragraphs like any
// other. Two more things an annotation holds are text, and are blocks
// of their own:
//
//   - What is written in a markup annotation (a sticky note, a
//     highlight, a stamp: ISO 32000-1, 12.5.6.2), which a viewer shows in
//     a window beside the page or in a list: a block of kind note, of
//     type comment, with its author and date where the file has them:
//     the date in RFC 3339, or as written, with input.repaired, where it
//     is not a PDF date that can be read.
//     The note of one that marks text (a highlight, an underline, a
//     strikeout, a squiggly line) goes after the block it marks: in a
//     tagged PDF, after the content that comes before its Annot element
//     in the order of the tree; otherwise after the block its
//     QuadPoints cover most. The others (a sticky note, a stamp) stand
//     at a point of the page, and go after its other blocks.
//   - What an annotation that is not markup (a link, a screen, a 3D
//     model) writes in its Contents, which describes it for a reader who
//     cannot see it: a note of type attribute (gofastcore.NoteAttribute)
//     with Attrs["attribute"] "Contents", at the place of the
//     annotation, as the value of a field is.
//   - The value of a form field whose appearance shows nothing, which a
//     viewer would draw by itself: a paragraph at the place of the
//     field, after the text that starts above it, with the full name of
//     the field under the key "field" (gofastcore.AttrField). A choice gives the
//     text of the option as it is displayed, a check box or radio
//     button that is on the name of its state. A push button has no
//     value, and the value of a password field is not read. A signature
//     is not text; what it says of itself in words (Name, Reason,
//     Location, ContactInfo) is a note of type attribute each, at the
//     field, with the field's name and the entry in Attrs["attribute"].
//   - A field's alternate name (TU), what a screen reader says for it and
//     often its label: a note of type attribute, Attrs["attribute"] "TU",
//     with the field's name, before its value, once for the field.
//   - The options of a choice field, a list box or a combo box: a note of
//     type choices (gofastcore.NoteChoices), one option per line as it
//     is displayed, in the order of the file, with the field's name,
//     after the block of the field's value where there is one. It is
//     there once for a field however many widgets show it, and has no
//     display reason for being a list: a reader who opens it sees the
//     options.
//
// Both have OriginNative: the file says what they are. An annotation
// whose flags say it is not shown (Hidden, NoView), or that is in
// optional content that is off, has its text, displayed or written,
// with the reason hidden.
//
// # Anchors
//
// Loc.Anchor is a name the file gives a block. A named destination,
// which links of the document and links to it from outside use
// (#nameddest=), names a place on a page; the block that begins there,
// a little below the place and not to its left, has the name, with
// Options.Spans. A destination that names a page, a place inside a
// block, a place no block begins near, or a running header or footer
// names no block. Finding every named destination means reading an
// object for each, as long as some pages take in a file with many,
// which is why it comes with the links. In a tagged PDF, an element of
// the structure tree with an identifier (/ID) gives it to the first
// block of its content, whatever the options; where both name a block,
// the destination wins. A name longer than 512 bytes is left out.
//
// # What a file stores and shows nowhere
//
// A PDF can carry text that nobody who opens it sees: scripts, a packet
// of metadata in XML, entries of the file's own making in the document
// information, fields of a form that no page shows. A program that reads
// the extracted document reads it all the same, so it is extracted and
// marked with what it is in Attrs["stored"] (gofastcore.AttrStored),
// with no display reason: where it is says what it is. Nothing of it is
// run or followed.
//
//   - A script that an action of a page or of an annotation on it would
//     run is a code block on that page, after its other blocks: stored
//     "macro", with Language "javascript". So is what a Launch action
//     would start or open, without a language: a line for each of its
//     file (F), the entries of its parameters for Windows (Win: F, D, O,
//     P) and those for other systems (Mac, Unix), as "Launch" and the
//     keys, then the value ("Launch Win P: /c calc"). Of a script whose
//     stream could not be decoded whole, what was decoded is given.
//   - What belongs to the file and to no page is in one part of kind
//     stored, after the pages and numbered after them: the scripts that
//     the document names or that its own actions and its form would run,
//     and what their Launch actions would start ("macro", with the name
//     the document gives a script); entries of
//     the document information other than the standard ones
//     ("custom_property", as "name: value", with the name in
//     Attrs["name"]); what the metadata packet says that Metadata does
//     not ("custom_xml", as "property: values"); and the values of
//     fields of the form that are on no page ("form_field", with the
//     field's name).
//   - The data of an XFA form, which only Adobe's viewer shows: each
//     value filled in, as "form_field" with the path of its element as
//     the field's name (form1.address.city). A value that the form
//     also has in an ordinary field, as a static XFA form does, is read
//     there and not said again. The template of the form, its captions
//     and its static text, is not read: a static form draws them on its
//     pages, where they are read; that of a dynamic form is counted in
//     input.unread_content, and so are the scripts of the template of
//     either.
//   - What follows the last %%EOF of the file, padding aside, when it is
//     text: UTF-8, or Latin-1 without control characters ("after_end").
//     An update added to a file ends in a %%EOF of its own, so only what
//     follows the last one counts. The warning input.trailing_data says
//     how many bytes follow the end, also when they are not text.
//
// The stored part, and a page's scripts, have no display reason: they
// are where they are, which says what they are. A page's scripts are the
// only blocks of a page with Attrs["stored"]; so that every stored datum
// is found, look at the attribute of every block, not only at the stored
// part. The renderers of the shared model leave out the stored part and
// a page's scripts unless RenderOptions.Stored asks for them, or
// RenderOptions.StoredKinds for some kinds ("macro" for the scripts
// alone); a script then stands in its place on its page.
//
// Every entry of the document information of the file's own making is
// kept, whatever its value (words, a number, a date, an identifier, a
// yes or a no), and so is every value of the metadata packet, but these:
// a value that the metadata holds in the field its property fills
// (dc:title and the title, dc:creator and the authors, a date and the
// same time in the same zone, and so on), which is given there; a value
// of a property that has the name and the value of an entry of the
// document information of the file's own making (Acrobat writes each in
// both), which is given there; pdf:Trapped where the document
// information states the same; the same text twice among the items of
// one property (a field of a structure, which is the value of an
// attribute or the text of an element that is not of the syntax of RDF,
// is kept each time it is written: two saves of a history are two); and
// the picture of a thumbnail (xmpGImg:image, base64), whose size and
// format are kept. What a program keeps for itself is kept as any value:
// identifiers, the history of saves, what the document was made from,
// the PDF/A identification. The values of a property are the text in it
// and the values of the attributes of it and of the elements in it (a
// structure written in attributes, stRef:documentID="..."), in the order
// of the packet; an address given in rdf:resource is the value of its
// element, as its text would be, and the other attributes of the syntax
// of RDF and of XML (rdf:about, rdf:parseType, xml:lang) are not values.
// A value of the data
// of an XFA form is its text as written: the pieces of text in the
// element joined with nothing, rich text (XHTML) with its white space
// made one space and a line for each paragraph and line break; text an
// element has beside the elements in it is a value of its own, where it
// stands. The stored part is
// there only when the whole document is read: Options.Parts and
// Limits.MaxParts leave it out, and File.Parts gives it last. Its text
// is bounded (16 MiB) and counted against the limit on text.
//
// The document information becomes Metadata: the title; the author as
// one entry, not split; subject and keywords; the creating program as
// Application and the producing one as Extra["producer"]; whether the
// document was trapped for printing as Extra["trapped"], as written (a
// value other than the names True, False and Unknown is said with
// input.repaired, and one with no text is not kept); the dates;
// the language of the catalog; and whether the file was encrypted
// (input.decrypted). A date that is not a date that can be read
// (D:YYYYMMDDHHmmSSOHH'mm', of which everything after the year may be
// missing, and nothing more) is kept as written in Extra under the name
// of its entry in lower case ("creationdate", "moddate"), and the
// document says so (input.repaired, info); so is a date of the packet
// (xmp:CreateDate, xmp:ModifyDate, as "createdate", "modifydate"), and
// one of the core properties of an XPS document (dcterms:created,
// dcterms:modified, as "created", "modified"). When an XPS document was
// last printed (cp:lastPrinted) is in Extra["printed"] as the file
// writes it, with the same warning when it is not a date that can be
// read, and the dc:identifier of its core properties in
// Extra["identifier"]; their cp:version is not read. The
// metadata packet (XMP) adds to it. Its lists of authors (dc:creator)
// and of keywords (dc:subject) are the authors and the keywords, an
// entry for each item as the file declares it, unless the information
// was changed after the packet (ModDate later than xmp:MetadataDate);
// its pdf:Keywords is one entry where it has no list. What the
// information leaves out is taken from the packet: the title, the
// subject (dc:description), the programs, the dates and the language.
// Properties are known by their namespace, whatever their prefix. The
// bookmarks become Outline, each with the page it points at and how far
// down that page. Files attached to the document or to a page become
// Children.
//
// # Options
//
// The options are those of gofastcore.Options. Here they mean:
//
//   - Workers: pages read and pictures made (Images, below) at a time,
//     together, by Extract and by File.Parts. The result is the same for
//     any number.
//
//   - Images: with ImagesMeta, which is what options mean that name no
//     mode, an image block stands where each image
//     is, with its size in pixels as the page shows it (an image in the cell of a tiling
//     pattern once on a page, at the box of the largest area the
//     pattern fills there; the cell's text is not read); its ID is "obj-" and the number of
//     the image's object, or, for an image inside a content stream,
//     "inline-", the number of its page, a hyphen and its count on that
//     page. With ImagesData the first block of each image also has its
//     data, which is the picture as the page shows it: turned and
//     mirrored by the matrices that place it and by the page's /Rotate,
//     in its colours, with its mask. It is given in one of eight
//     positions, the right angles and each mirrored, and for an image
//     drawn at another angle in the nearest. An image that is not shown
//     as it is stored has its position after the number in its ID: "-r90",
//     "-r180" or "-r270" for one turned clockwise, "-m" for one mirrored
//     left to right, "-m90", "-m180" or "-m270" for one mirrored and then
//     turned clockwise. So one drawn in two positions is two images, each
//     with its data once, and equal IDs are equal data. A JPEG that is
//     the picture as it is (upright, gray or RGB, no mask) is given as
//     the bytes of the file, but for an orientation in its EXIF data,
//     which is set to upright; any other is decoded and written again, as
//     PNG with a mask and else as JPEG, of quality 92. A picture whose
//     mask has more pixels than it has is given with those of the mask,
//     each in the colour of the pixel it lies in. JPEG 2000 is decoded
//     and written as JPEG of quality 92, or as PNG where the image has a
//     mask, opacity of its own (SMaskInData), a table of colours or is a
//     stencil; what cannot be decoded is given as the file holds it.
//     The images of a scanned page stored in layers, its paper and over
//     it its ink through masks of one bit a pixel, are one block and one
//     JPEG, or PNG for a page in black and white, with Attrs["layers"] and an ID that joins theirs by "+"
//     (merged.go says which pages are taken for one).
//     Samples, of 1 to 16
//     bits, and CCITT fax and JBIG2 data are PNG. Where the data is not the picture
//     as the page shows it, the page has the warning image.as_stored,
//     which says why. The size, the type and the ID are those of the data given:
//     for a JPEG that could not be decoded, or whose own header says
//     another size than the PDF, they can differ from those of
//     ImagesMeta, for which no data is looked at. The samples are made
//     colours by their Decode array and colour space: gray, RGB, CMYK
//     (made RGB from the measured colours of the inks of a common way of
//     printing, without the file's profile), Lab, an ICC profile by its
//     number of components, a table of colours (Indexed), or inks
//     (Separation, DeviceN), made colours of one of these by the file's
//     function of their tints: sampled,
//     exponential, stitching or PostScript calculator. A soft mask, a mask image or a range of colours
//     masked makes the PNG's alpha. A stencil mask, which paints in the
//     colour current where it is drawn, is black where it paints and
//     white elsewhere. Damaged fax data gives the rows before the damage,
//     the rest white; damaged JBIG2 data the regions that can be read,
//     with input.stream_damaged. An image inside a content stream is read as an
//     image object is: its abbreviated keys, filters and colour spaces
//     written out, a colour space it names looked up in the resources,
//     and its data running to EI, or as far as its /L says. Images that
//     cannot be made PNG have no data:
//     samples of other than 1, 2, 4, 8 or 16 bits, a colour space that
//     is not read (Pattern, an ICC profile of other than 1, 3 or 4
//     components and no alternate, inks whose function cannot be read
//     or would take too long), damaged samples, JBIG2 data with
//     colours, in the template with 12 movable pixels or inside a
//     content stream. Their page gets
//     image.unsupported_encoding, which says why. With ImagesNone there
//     are no image blocks. In a tagged PDF the first image drawn as part
//     of a figure that the structure tree describes (/Alt) has that
//     description as its text, once for the figure; with ImagesNone the
//     description is kept where that image stands, as a block of kind
//     note, of type attribute, with "Alt" in Attrs["attribute"] (text the
//     file keeps for a reader who cannot see the figure, as it is for an
//     annotation's /Contents); an image of no figure, or of a figure
//     with no description, gives no block. A figure drawn with no image
//     has its description as such a note with every value of Images,
//     where an image in its place would stand, with the box of what is
//     drawn of it. A formula drawn without text is described as a figure
//     is; the description of one drawn as text is a note of the same
//     type after the block that holds the text, with the box of the
//     formula. The description of an image is the
//     image's, not text of the page: a page of images alone has
//     part.image_only whether its figures are described or not, the
//     same with every value of Images, ImagesNone too. A page is one of
//     images alone when at least one image is drawn on it, no text
//     block comes of what is drawn on it (text of spaces alone gives
//     none; text with a display reason gives one), and no annotation
//     or field of it gives a block; a page that failed, or that a
//     limit on decoded bytes left partly unread, has neither
//     part.image_only nor part.no_text. An XPS page is the same, with
//     the notes of its signature definitions for the blocks of
//     annotations and fields; one that failed, or of which the limit
//     on decoded bytes left nothing read, has neither. An XPS document's images are kept
//     the same way, by what each says it shows (above, where the paths
//     of an XPS page are described). A block for every image costs under one percent of the time
//     on most documents, and up to as much again on a page that is
//     nearly all images.
//
//   - Password: tried as the user password and as the owner password.
//     The empty user password is always tried.
//
//   - Keys: private keys, for a file encrypted for a certificate (the
//     public-key security handler, /Adobe.PubSec). Every key is tried on
//     every recipient the file names. Keys are RSA: the file's envelope
//     holds its key encrypted with RSA, with PKCS #1 v1.5 or OAEP, and
//     the envelope's own content in AES or triple DES. An envelope in
//     RC2, which old versions of Acrobat wrote, is ErrUnsupported. A
//     file that no key opens is gofastcore.ErrKeyRequired; a password
//     does not open it. Child is given these keys wrapped: each is a
//     crypto.Decrypter that asks the key given here, and not a value of
//     its type (an *rsa.PrivateKey is not found by a type assertion,
//     nor is crypto.Signer); a nil key is given as nil.
//
//     A file that encrypts only its attached files (its /StmF and /StrF
//     are Identity, and /EFF names the crypt filter of its embedded
//     file streams) is read when no password and no key opens it: all
//     of it but those files is in the clear. Each of them is then
//     listed by its name with child.encrypted (error), with or without
//     Child, and nothing of it is handed on; the document has
//     input.unread_content (warning), which says that the file is
//     encrypted and was not opened, why, what of it was read, and how
//     many attached files were not opened. An attached file is the
//     stream that a file specification names in its /EF, whatever the
//     /Type of the stream says.
//
//   - Parts: a range of pages, for Extract, File.Parts and
//     File.Document. A range that holds no page of the file is
//     gofastcore.ErrNoPartsSelected. File.Page gives any page.
//
//   - Limits: MaxInputBytes (default 1 GiB) is checked before the input
//     is read. MaxDecodedBytes (default 1 GiB and 8 times the size of
//     the file) bounds what the streams of a document decode to, what
//     each of their filters makes of the data, taken together and
//     counted in page order: the document ends before the page that
//     would exceed it.
//     Fonts, object streams and the pages of the page tree count
//     against it too, and the pages read side by side decode no more
//     than what is left of it together. The first page of a document
//     that is not attached to another is read as far as the limit
//     goes, so that the document has a part. What is decoded for the
//     data of images is counted apart from this, so that no page is
//     lost to it: 16 times the limit, whatever the limit is, may be
//     decoded and made for them, past which a JPEG is given as the file
//     holds it and another image has no data, and the data given is at
//     most the limit, past which no image has any.
//     MaxTextBytes (default 256 MiB and 8 times the size of the file)
//     bounds the text of a document: the
//     titles of its outline, the names that page labels give its parts,
//     and the text of its blocks. Every block counts as its text and
//     128 bytes more, about what a block takes written down, so that a
//     document of very many blocks without text, such as a page that
//     draws one image a hundred thousand times, is bounded as well. The
//     page that reaches the limit is cut before the block that does not
//     fit, and nothing after it is read.
//     MaxParts keeps the first pages of the range. MaxDepth bounds how
//     deep attached files are followed. A limit that cuts the document
//     adds limit.exceeded; File.Parts ends with ErrLimitExceeded there.
//
//     Decoded bytes and text are counted for a document and the files
//     attached to it together, through the budgets of gofastcore that a
//     context carries: an attached file is read within what its
//     document has left, and this package reads within what it is given
//     when it is itself the Child of another extractor.
//
//     Both are counted where the pages are put in order, a page at a
//     time, and not while a page is being read: pages are read side by
//     side, and counting them as they finish would make the place of
//     the cut depend on which finished first. What pages share (an
//     object stream, a font, the structure tree) is read the same way
//     whichever worker reads it, and counted with the first page in
//     page order that uses it; what a page reports, its warnings and
//     the files it attaches, is added when it is put in order, so that
//     a page read past the cut adds nothing. What is held and not yet
//     counted is the pages being read and those waiting to be handed
//     on, at most three for each worker, each of at most 16 MiB of text.
//
//   - Child: the extractor for attached files. Without one they are
//     listed with their names and sizes, and nothing of them is decoded.
//     The attached files are those of the document's EmbeddedFiles, of
//     file attachment annotations, and the files associated (/AF, PDF
//     2.0 and PDF/A-3) with the document, a page, an annotation, an
//     XObject the page draws or a structure element of its content:
//     each once, however many of these name it.
//
//   - Spans: gives the text blocks spans of bold and italic, by the
//     fonts of their words, and of links. A link is a link annotation of
//     the page: the words it covers, each word as a whole, go to the
//     address of its URI action, or, for a destination in the document,
//     to "#page=N" (the open parameter of a PDF for page N). Links to
//     other files, links that are hidden and addresses over 4 KiB have
//     no span. Link targets count against Limits.MaxTextBytes. A word
//     is placed by its share of the characters of its run, and a word
//     that the joining of lines changed may have no span. Spans take a
//     tenth more time on pages of text, up to a third on short
//     documents. With Spans, the names of the destinations of the
//     document are also anchors: see "Anchors".
//
//     A cell of a table, of any kind, links where a link over its
//     words goes, by the same rule: Table.Cells has its address, at its
//     top left. A link over several cells goes to the cell it covers
//     most, by the area of its boxes over the words of each, and a cell
//     that several links go to takes the one that covers most of it;
//     of equals, the first. Its address counts against
//     Limits.MaxTextBytes too.
//
//     An image that is a link has its address in Image.Href whatever
//     Spans says, as the image's own: the link that a tagged PDF's Link
//     element holds with the image's figure, else a link annotation
//     that covers the image by the rule that makes a word its text (of
//     several, the one that covers the most of it). An XPS image is a
//     link when the path that draws it, or what is around it, names an
//     address. Its address counts against Limits.MaxTextBytes too.
//
// # Text
//
// The text of a block follows the conventions of the shared model. The
// lines of a paragraph are joined with one space. A hyphen at the end
// of a line is the line break's, and is left out, where the document
// writes the word whole elsewhere and nowhere with the hyphen inside a
// line: "décla-" and "ration" are "déclaration". Otherwise it stays and
// the next line follows without a space, so that "well-" and "known" are
// "well-known". A page read by itself (Page.Part) has only its own words
// for this. A soft hyphen at the end of a line, between the
// letters of a word, is dropped and the word joined again; anywhere else
// it stays.
// Ligatures are written as their letters, and so are the Arabic
// presentation forms, the forms of letters at the start, in the middle
// and at the end of a word. A character the file gives no meaning for is
// U+FFFD, and so is a glyph of a page whose text is a control character,
// U+0080 to U+009F included (text.unmapped_glyphs). What /ActualText says
// of the content of a page is text of the page.
//
// The strings of the file outside the content of its pages (the document
// information and the metadata packet, the outline, page labels, names,
// the notes and form fields of a page, link addresses, the descriptions
// and identifiers of the structure tree, stored data) have no control
// characters but line breaks and tabs. A carriage return is a line
// break; a vertical tab, a form feed and U+0085 are white space and
// become a space; a language escape (ESC, a language code, ESC) is not
// text and is left out. Any other control character, C0 or C1, NUL and
// the zero bytes a C program leaves at the end included, is removed, and
// text.control_characters_removed (info) says how many: once for the
// document, for its information, outline, page labels, names and
// attached files; once for a page, for its notes, fields, links and
// structure; once for the stored part. A byte that PDFDocEncoding leaves
// undefined among 0x00 to 0x17, and 0x7F, is the control character of
// that number. Bytes that are not text in their encoding are U+FFFD.
//
// Two characters in a block's text are put there by this package. A tab
// stands where two pieces of a line are more than twice the font size
// apart: a label and its value, the cells of a row. A line break stands
// between two such rows, which are kept in one block. Text set with its
// letters apart is read as its words when the rest of its line shows
// that it is one; a line that consists of nothing but single letters
// evenly apart is read as a word, which is wrong for a row of separate
// letters.
//
// The order of reading is found by cutting the page along the white
// space between its blocks. Where a page can be cut in more than one
// way, the cut is taken that agrees best with the order in which the
// page draws its text: a page drawn column by column is read by
// columns, a table drawn row by row is read by rows. In a tagged PDF
// the order of the structure tree takes the place of the order drawn,
// each block by the first of its content in the tree, and a block the
// tree does not place right after the block drawn before it. The white
// space still decides where it separates blocks: a text box at the top
// of a page, which a word processor puts in the tree where the box is
// anchored, is read first, and a page drawn from top to bottom in one
// column is read so.
//
// The characters of the text are what the file says each glyph is: a
// font's ToUnicode CMap, its encoding and the names of its glyphs, or
// codes that are Unicode already. For the fonts of Chinese, Japanese and
// Korean, the CMaps the specification predefines for the legacy
// encodings (Shift-JIS, EUC, GBK, Big Five, UHC and the others) are
// built in, from Adobe's published resources: they give a code's CID,
// and with it its width, and the CID's character in its collection
// (Adobe-GB1, -CNS1, -Japan1, -Korea1, -KR) gives the text where the
// file does not. Adobe's CMaps whose codes are UTF-8 (UniJIS-UTF8-H and
// the others) are read as UTF-8, with the CIDs that their twins with
// UTF-16 codes give the characters. A CIDFont of type 2 whose CIDs are of no collection
// takes the characters of its glyphs from the cmap of its TrueType
// program, or their names in its 'post' table, read the first time a
// code has no text otherwise; a glyph neither gives a character has the
// text of the glyph with its outline in a known font. The known fonts
// are Noto Sans, Noto Naskh and Noto Kufi Arabic, Regular and Bold, of
// the versions the table was made from: Firefox embeds subsets of them
// whose ToUnicode CMap gives U+0000 (read as no text) to the pieces a
// letter is drawn in, its body without its dots and the dots, and the
// pieces are put together into the letter. A simple font without a ToUnicode CMap
// that names no encoding has its program's: the encoding of a Type 1 or
// CFF program, as glyph names, unless most of its letters are not their
// codes' (names scrambled by the program that made them); for a symbolic
// TrueType program, the glyph its symbol or Macintosh cmap gives each
// code and that glyph's character, or WinAnsiEncoding when it reaches
// its glyphs by Unicode only. A name in /Differences that says nothing
// by itself is looked up in a TrueType program's 'post' table. A glyph
// of which nothing is known is U+FFFD.
//
// A line with letters of a script written from right to left (Hebrew,
// Arabic and the others) is read in the order it is written, whatever
// order the page draws it in: from left to right as it is seen, word by
// word, or glyph by glyph from right to left. The line is put together
// from where its glyphs stand, and the Unicode bidirectional algorithm
// gives the order of reading: numbers and Latin words read from left to
// right within it, spaces and punctuation take the direction of what
// surrounds them, and a glyph that stands for more than one letter (a
// ligature of lam and alef) keeps its letters in their order. The line
// reads from right to left when the letters at both its ends are of
// such a script, or else when most of its words are. Brackets read from
// right to left are mirrored where the file gives the glyph drawn and
// not the character it stands for, which is told by which reading pairs
// them. The paragraphs of such lines are found as for others, with the
// start of a line at its right, and blocks side by side, the columns of
// a page, are read from right to left where most of their text reads
// so. The algorithm resolves a paragraph, not a line: a number at the
// start of a line takes the type of the letter before it in its
// paragraph, on the line before, so
// that after an Arabic letter it is an Arabic number and the sign after
// it (75%) stands left of it. A mark (a vowel sign, a hamza, the dots
// of a letter drawn in pieces) that the page draws by itself on the
// glyph before it, however far up or down, is read with that glyph, and
// a letter and the hamza on it are the letter with hamza. Text given
// for glyphs (ActualText) in such letters reaches over all the glyphs it
// is given for, in whatever order they are drawn.
//
// # What the file declares
//
// Text is extracted whether or not a reader sees it. Where the file
// itself declares, by one switch or one value, that text is not shown
// or is drawn with no ink, the text's block (Block.Display) has the
// reason; following the file's own inheritance, through forms, groups
// and membership dictionaries, is reading the declaration. Nothing else
// gives a reason. The caller decides what to do with the text, for
// instance with RenderOptions.ExcludeDisplay.
//
//	hidden   content in optional content (a layer) that is off in the
//	         document's default configuration (/OFF, /BaseState /OFF,
//	         or a membership dictionary whose visibility expression,
//	         /VE, or else whose policy, /P, its layers make off); the text of an annotation whose flags are Hidden or
//	         NoView, and the value of such a form field
//	no_ink   text in render mode 3, neither filled nor stroked, or 7,
//	         clip only, when nothing is painted through it; text whose
//	         opacity is 0 for what its mode paints (/ca for the fill,
//	         /CA for the stroke), by its graphics state or that of the
//	         transparency group it is drawn in
//
// An image has its reasons by the switches that give text its own,
// read by the same code: hidden when it is drawn in
// optional content that is off (a marked sequence, a form, the forms a
// form draws), in the appearance of an annotation whose flags are Hidden
// or NoView or that is in optional content that is off, or when it is an
// image XObject whose own /OC is off; no_ink when the opacity it is
// painted with is 0, which for an image, an inline image and an image
// mask is the fill's (/ca), by the graphics state or the transparency
// group. The stroke's opacity (/CA) and the render mode say nothing of
// an image. An image of a tiling pattern's cell, which is one block for
// all the areas the pattern fills, has a reason only when it holds for
// every one of them or is said in the cell itself. With ImagesNone the
// note that keeps what the file says an image shows has the reasons the
// image block has with image blocks.
//
// The searchable text of a scanned page is text in render mode 3 over
// the picture of the page: it is no_ink (the page has the warning
// part.image_text, below), and leaving out no_ink leaves
// out a scan's text. Text drawn with no ink is the page's text as text
// without a reason is: its headings, tables, lists, notes, running
// headers and footers and words broken at the end of a line are found
// as theirs are, and its blocks keep the reason. Text that the file
// switches off (hidden) is laid out, and none of that is looked for in
// it.
//
// Not judged: colour against what is under the text, its size, where it
// is on the page or outside it, what is painted over it, clipping
// paths, soft masks and blend modes, how much of the page an image
// covers (part.image_text and Attrs["text_under"], below, give some of
// this as numbers, and no text gets a reason by it); of an image, also its own mask or soft mask, its samples and
// its size. Text with a reason is laid out apart from the rest: its lines
// are never joined with those of text with other reasons, or none. The absence of a
// reason says nothing about whether text can be seen. Characters are
// kept as the file gives them, zero-width characters, tag characters
// and bidirectional controls included. Judging text by what it may do
// to a reader or a program is outside this package.
//
// Text outside the page is in the document like any other, with the box
// that says where it is, and without a reason. Extractor.NoOffPageText
// leaves out the text that is wholly outside the visible box of its
// page: a rule of position that the caller chooses, off by default.
//
// # Warnings
//
// The codes of the shared model are used where they apply. Those that
// need a word about PDF:
//
//	input.repaired            the cross-reference data was unusable, or
//	                          wrong about some object, and the objects
//	                          were found by scanning the file; or it
//	                          gives an object an index in its object
//	                          stream where the stream has another, and
//	                          the object was found by its number. A
//	                          stream whose /Length is wrong or missing
//	                          was ended at its endstream keyword, or one
//	                          with no such keyword was read as long as
//	                          its /Length says. Objects have bytes
//	                          inside an array or a dictionary that are
//	                          no part of a value, which were read past;
//	                          the message counts the objects and the
//	                          places. Objects have a string, an
//	                          array or a dictionary that is not closed
//	                          where the next object begins (found by
//	                          scanning: nor, as an object ends, anywhere
//	                          after; led to by the cross-reference data:
//	                          where the next place it gives begins,
//	                          the file stating two things that do not
//	                          agree), and were read as far as there;
//	                          the message counts them, and names the
//	                          first of those that the cross-reference
//	                          data leads to with its two places. All
//	                          of these at
//	                          severity info. Also, at
//	                          severity warning, what the metadata packet
//	                          (XMP) and the packets of an XFA form break
//	                          of the rules of XML, and the document type
//	                          declarations with an internal subset passed
//	                          over in them, nothing they declare read; of
//	                          an XPS document, the same of its parts.
//	                          And, at severity warning, naming the font
//	                          by its object number where it has one: the
//	                          entries of a font's
//	                          ToUnicode or encoding CMap that break the
//	                          rules of CMaps, counted, a range whose two
//	                          codes differ in length read by their
//	                          values, a text that is not well-formed
//	                          UTF-16 read as far as it goes, an entry
//	                          that cannot be read left out; a composite
//	                          font whose encoding is a CMap this package
//	                          does not have, or none, and how its codes
//	                          were read
//	input.stream_damaged      the stream of the metadata packet (XMP) or
//	                          of a packet of an XFA form could not be
//	                          decoded to its end, or its XML could not
//	                          be read to its end; the message says which,
//	                          and where and why, and what was read
//	                          before it is used; a warning. Also the
//	                          ToUnicode stream of a font, named by its
//	                          object number where it has one, that could
//	                          not be decoded, or not to its end (what
//	                          was decoded before the damage is read), or
//	                          that decodes and holds no CMap: the text
//	                          of the codes it gives none is read as that
//	                          of a font without the stream. Also the
//	                          CMap stream that is the encoding of a
//	                          composite font and could not be decoded
//	                          (the message says how its codes were
//	                          read), or not to its end. One of the two
//	                          cut at the limit for one stream is
//	                          limit.exceeded. Also the JBIG2 data of an
//	                          image or of its mask that is damaged, or
//	                          has parts that are not read: the image is
//	                          given as far as it could be read. In an
//	                          XPS document, also a part that is damaged
//	                          or missing (see above)
//	input.ambiguous           the file had to be read by scanning and
//	                          defines an object more than once. The last
//	                          definition is read, as it is the newest in
//	                          a file that was saved in steps. Or the
//	                          cross-reference table of a hybrid section
//	                          and its cross-reference stream (XRefStm)
//	                          put an object in two places: a reader of
//	                          tables only and one of streams read
//	                          different objects; the table's is read
//	input.active_content      JavaScript (in the name tree, on opening
//	                          or closing, on a page, a link or a form
//	                          field, and that of an action that plays a
//	                          rendition) or an action that starts a
//	                          program.
//	                          The message, worded by go-fast-core's
//	                          ActiveContentMessage, counts the scripts
//	                          and the Launch actions (read as text into
//	                          the stored part, or on their page), each
//	                          once however often it is named; a script
//	                          whose stream could not be decoded whole and
//	                          a launch that names what it starts by other
//	                          than text are counted apart, and in
//	                          input.unread_content too
//	input.external_reference  a stream or an image whose data is in
//	                          another file, a page of another document
//	                          shown in this one, an action that goes to
//	                          another file, sends a form or loads data,
//	                          a launch that names a file. A link to an
//	                          address is an ordinary link and is not one.
//	                          The message, worded by go-fast-core's
//	                          ExternalReferenceMessage, gives the number
//	                          of places and what they are; each counts
//	                          once however often it is drawn or named:
//	                          an object by its number, an action written
//	                          in an annotation that is also a form field
//	                          once. In an XPS document, each element that
//	                          names a resource outside the package
//	input.unread_content      the document holds content of a kind that
//	                          is not read: a sound or a movie annotation,
//	                          a screen annotation that plays a rendition,
//	                          a sound that an action plays (each an
//	                          "audio or video clip", as go-fast-ooxml and
//	                          go-fast-msbin name one), a RichMedia
//	                          annotation, a 3D annotation ("3D model"),
//	                          the template of a dynamic XFA form, one
//	                          whose catalog says NeedsRendering true, and
//	                          each script of the template of an XFA form,
//	                          static or dynamic, with code in it, a
//	                          script whose stream could not be decoded
//	                          whole, and a Launch action that names what
//	                          it starts by other than text. The
//	                          message, worded by go-fast-core's
//	                          UnreadContentMessage, gives each kind with
//	                          how many there are; each annotation counts
//	                          once however often it is listed, and a
//	                          screen annotation once however many
//	                          renditions play in it. The note of such an
//	                          annotation (its Contents) is read as of any
//	                          other. An XPS document has no such content
//	input.trailing_data       bytes other than padding follow the last
//	                          %%EOF of the file, or the end of the
//	                          archive of an XPS document; the message
//	                          says how many. Their text, where they are
//	                          text, is in the stored part
//	                          (Attrs["stored"] is after_end), which then
//	                          has the warning; otherwise the document
//	                          has it. A warning, as go-fast-ooxml gives
//	                          it: bytes that are not text are left out
//	input.decrypted           the file was decrypted, and
//	                          Metadata.Encrypted is set. The message
//	                          names the security handler, its revision
//	                          or sub-filter, the cipher (RC4 with the
//	                          length of its key, AES-128, AES-256; that
//	                          of the attached files too, where /EFF
//	                          gives them another or none), and
//	                          what opened it: the user or the owner
//	                          password given, the empty user password,
//	                          or which of the private keys given. A file
//	                          that opens with the empty user password is
//	                          encrypted all the same. Metadata.Encrypted
//	                          states what the file is, and is set for
//	                          every file with an encryption dictionary:
//	                          also for the one that encrypts only its
//	                          attached files and that nothing opened,
//	                          which has no input.decrypted, as nothing
//	                          of it was decrypted, child.encrypted on
//	                          each of those files, and
//	                          input.unread_content on the document
//	text.control_characters_removed
//	                          control characters were removed from the
//	                          strings outside the pages' content; see
//	                          the text above
//	part.image_text           images cover at least half of the page, and
//	                          at least half of its characters, spaces
//	                          not counted, have no ink, or 85 percent of
//	                          them have no ink or lie under an image
//	                          painted after them that hides what is
//	                          below it (no stencil mask, no mask of
//	                          any kind, an opacity of 1, the normal
//	                          blend mode, not in a pattern; for an XPS
//	                          page, whose images are not read for this,
//	                          only text with no ink counts; of an image
//	                          that is clipped to a rectangle, what
//	                          shows; one clipped to another shape hides
//	                          nothing): what a
//	                          scanned page that holds its text looks
//	                          like. The message gives the share of the
//	                          page and the numbers; info, whatever
//	                          Options.Images is. Such text comes from
//	                          the text recognition of another program
//	                          and can be wrong, so the text and the
//	                          images are both given. An image on any
//	                          page has the number of such characters in
//	                          its box in Attrs["text_under"], none
//	                          meaning 0. Extractor.SkipScanImages holds
//	                          back the data of the images of pages with
//	                          this warning; they then have
//	                          Attrs["no_data"], with this code, and the
//	                          message says so
//	image.as_stored           the data of an image is not the picture as
//	                          the page shows it: a JPEG or JPEG 2000 that
//	                          is not decoded is given as the file holds
//	                          it, a picture whose mask cannot be read
//	                          without it (Options.Images, above)
//
// Scripts and actions are looked for on the pages that are extracted
// and in the catalog and the form fields; no script is read. So are the
// annotations and actions that input.unread_content counts.
//
// limit.exceeded, an error, reports what a limit cut of the output: of
// the Limits, and of the fixed bounds of this package that SECURITY.md
// lists, such as the annotations read on a page or the length of a name.
// Two bound the work of objects found by scanning: those not closed
// where the next object begins are read past it for twice the size of
// the file and 4,096 objects, and what is past that is left out of the
// others; the scan of a file whose cross-reference data is unusable ends
// at 16 times its size, and objects of the file may not have been found
// (the message counts the objects found that were not looked at for an
// object stream).
// It is given once for each limit, on the part or the document that was
// cut, with a count ("names longer than 1024 bytes were cut there (2
// names, 600 bytes left out)"). A bound on what is used only inside the
// package, such as the saved graphics states, gives none, and no other
// code is given for a cut: without limit.exceeded nothing was cut. Of
// the other warnings of the document as a whole, eight of a code are
// kept, in the order of their messages, and one more counts the others.
//
// Codes that only this package uses, each for a fact about the file:
//
//	pdf.glyph_text_assumed          characters of a font that does not
//	                                say what its glyphs are were read as
//	                                the characters their codes stand for
//	pdf.glyph_text_by_outline       glyphs the file gives no text were
//	                                read by their outlines, which are
//	                                those of the Noto Arabic fonts the
//	                                library knows
//	pdf.font_missing                text is set in a font that the
//	                                page's resources do not define
//	pdf.content_stream_damaged      a content stream is damaged; what
//	                                came before the damage was read
//	pdf.content_stream_unreadable   a content stream could not be decoded,
//	                                or the object that a page names as
//	                                one is not a stream, or is not in the
//	                                file (one that the file has as null is
//	                                no content, and nothing is said)
//	pdf.content_bytes_skipped       bytes of a content stream are not
//	                                valid syntax and were skipped
//	pdf.object_unreadable           an object could not be read
//	pdf.page_tree_damaged           a node of the page tree is not what
//	                                it should be
//	pdf.xref_section_unreadable     a section of the cross-reference
//	pdf.xref_entry_unreadable       data, or an entry of it, is unusable
//	pdf.string_undecryptable        a string of an encrypted file could
//	                                not be decrypted
//
// # Errors
//
// An error means that there is no document. It wraps one of the errors
// of the shared model: ErrMalformed for input that is not a readable
// PDF, including one without pages, or that cannot be read; ErrPasswordRequired and
// ErrWrongPassword; ErrKeyRequired for a file encrypted for a
// certificate that no key of Options.Keys opens (a file that encrypts
// only its attached files is read without them, see Options above);
// ErrUnsupported for an
// encryption this package does not have, for an XPS package with an
// encrypted zip member that the document is not read without, and for
// a zip archive that holds no XPS document and is no PDF file; ErrLimitExceeded for input larger than MaxInputBytes;
// ErrNoPartsSelected. When the input could not be read, errors.Is finds
// both ErrMalformed and the reader's own error; when the context is done,
// the error is the context's. A file that can be read in part is not an error:
// a page that cannot be read is a part with part.failed, in its place.
package gofastpdf
