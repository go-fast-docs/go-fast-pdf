# Security

go-fast-pdf is made to be given files from anywhere: an upload, a crawl, an attachment of an email.
This document says what it promises for such a file, what it does not, what the limits are, and how to
report a problem.

## What a file can and cannot do

The input is treated as written by someone who wants the program that reads it to crash, to hang, to
use all the memory of its machine, or to return something other than what the file says.

The library

- **runs nothing that a file contains.** JavaScript, actions and launch commands are not run, evaluated or
  followed. Their presence is reported as the warning `input.active_content`, and the text of a script, and
  what a launch would start, is extracted as a code block whose `Attrs["stored"]` is `macro`, so that a
  consumer can see what it is. The scripts of an XFA form's template are not read; they are counted in
  `input.unread_content`, as are a script whose stream cannot be decoded whole and a launch that names what
  it starts by other than text.
- **reads the metadata packet and the data of an XFA form as text and nothing more.** It is XML: tags, attributes, text and the five
  entities of XML are read, by the scanner of go-fast-core that the go-fast libraries share. No schema, no entity of the file's
  making, nothing fetched. A document type declaration is passed over: nothing it declares is read or acted on, and a
  reference to an entity it declares is kept as written.
- **fetches nothing and opens no other file.** A file that refers to data outside itself gets
  `input.external_reference`, and that data is not read.
- **starts no program and writes no file.**
- **does not panic.** An error in one page is a part with the warning `part.failed`, in its place; the
  other pages are returned. Behind that, recovers turn a defect that was not found into a warning whose
  message says "internal error", and not the end of the process:
  - each page, from its content to its layout, tables and annotations, is read under one: the page is
    a part with `part.failed` and no blocks;
  - so is each image: its block stays without data, and the page has `part.failed`;
  - so is the catalog (document information, outline, page labels, structure tree, the list of
    attached files): none of it is read, and the document has `pdf.object_unreadable`;
  - so is each attached file: it is a child with `child.failed`;
  - so is the opening of the file (the header, cross-reference and repair of a PDF file, the package of an
    XPS document): the file is refused with `ErrMalformed`, and the error says "internal error". A panic of
    a private key that the caller gave to open a file (`Options.Keys`: a `crypto.Decrypter` can be a token
    or a service) is not one of the library and nothing wrong with the file: it reaches the caller with the
    value the key raised, also where the key was given to the extractor of an attached file and panicked
    there.

  Outside them runs what reads only blocks already made: the comparison of pages for running headers and
  footers, headings and lists. The fuzz targets fail on "internal error", in a warning or in the error of
  opening, so the recovers hide nothing from them; `FuzzOpen` and `FuzzRebuild` of `internal/file` call
  the opening with no recover around it.
- **stops.** Every loop over something a file decides is bounded, and the context is honoured: between
  pages, every 1,024 operators inside a page (inside one operator where one can be long: every 8,192 bytes of a
  string of a composite font, and every 4,096 codes where a string's codes are gone through one by one; and every
  1,024 tokens of the story fragments of an XPS page), before each content stream and form of a page is decoded,
  and, in `Extract` and `ExtractFile`, every 64 objects and before each object stream decoded while a file
  whose cross-reference data is unusable is scanned for its objects (`Open`, which takes no context, is not
  stopped there). The same holds while a file is scanned for an object that its cross-reference data gets
  wrong or does not name: while the file is opened, its page tree included, the error of the context is the
  error of the opening, and after that a page that is given up gives up
  the scan it set off, which the next page that needs it makes. The search for the next object past those
  whose place is kept, and the look at the objects that are not closed where the next begins, ask the same.
  So does the reading of objects, for a page and while the file is opened: before an object is read, when
  1 MiB or more has been read and decoded for objects since it was last asked. One object, and one object
  stream, is read to its end.

  What reading the objects of a file costs is bounded by its size, in bytes parsed and bytes searched, added,
  but for one cost, which is named after this list:
  - Opening a file by scanning it: at most 16 times its size, and one object more. That is the two passes
    that find the objects, the search for the trailers, a look at the beginning of each object for each of
    the four things looked for (cross-reference streams, a catalog, an encryption dictionary, object
    streams), the parsing of those that have one, and the look at objects that are not closed where the next
    begins. The bound is enforced: a file made to take more (objects that each say they are all four, around
    others that are not closed: 16.3 times is the most such a file was made to take) has the scan ended
    there. It is then read by what was found, and the document says (`limit.exceeded`) that objects of it
    may not have been found, with how many of the objects found were not looked at for an object stream.
    A file as writers damage them takes about 7 times.
  - The scan for an object that usable cross-reference data gets wrong or does not name, made once: at
    most 11 times its size (6.7 is the most a file was made to take).
  - After that, reading every object once: at most 8 times its size (2.4 is the most a file was made to take).
    What is kept of the objects read is let go when it passes `ObjectCacheBytes`, and an object parsed for
    the fourth time is kept from then on, up to four times `ObjectCacheBytes` (16 MiB by default). While
    that has room, an object is parsed four times at most by one reader; each page that is read at the same
    time can parse it once more.
  - Past that, reading objects again, and reading the same bytes as many objects: at most 1 GiB and 4,096
    times the size of the file for one reading of the document, with the files attached to it, and as much
    for its opening and for what belongs to no page; at most 128 MiB and 256 times the size of the file for
    one page, and no more than 1 GiB. An object counts as the bytes read for it, those before it and a
    header that is none included, and 64 bytes for each of its values, at any depth, and 512 where
    something was wrong with it; an object stream counts as what it decodes to. Each reader (a page, the
    document as it is read page after page, the file as it is opened and described) holds what it read
    last, and is charged for what it would read if it ran alone and kept nothing else: 64 bytes for an
    object that it holds, and all of it for any other. An object that counts up to 16 KiB is held only once
    the reader was charged 1 MiB (a page) or 64 MiB (the document, the file), and is charged for each time
    until then. So the count does not depend on what was kept, nor on the number of workers. What is read
    once for the file (a font, a form) is charged to each page that uses it for the bound of the page, and
    once for that of the document; with more than 1,024 fonts, a font is charged for every page. A page
    that reaches its own bound is read as far as that goes and says so, and the pages after it are read.
    The document ends with the page that reaches the bound of the document, and says so; what it says about
    itself ends where the bound is reached, with a warning that names what is missing. All of these are
    `limit.exceeded`. Of 2,614 real files none reaches a bound: the page that counts the most takes 20
    percent of its bound, that of the next file 3.5, and the document that does 1.4 percent. Two files made
    for it do reach that of the document: one of 4.7 MB, 5,000 pages with 10 links each into a tree of
    100,000 names, 1,000 to a node, ends after 3,765 pages, for such nodes are parsed again for almost
    every link, and one of 1.2 MB, 1,000 pages that each name the same 100,000 objects, after 292. Without
    the bound they took 10 and 55 seconds. What is counted takes up to 2.8 seconds for each GiB, on one
    core of a desktop computer. 400 pages that each name one object of 300,000 values, a file of 5 KB, took
    8.3 seconds, and take 0.08 seconds, for the object is held. With three such objects (8 KB) they took
    23.8 seconds, and end after 19 pages and 1.1 seconds. 400 pages that each name 100 objects of 4,000
    values (1.1 MB) took 2.3 seconds, and end after 379 pages and 1.4 seconds; with 70 such objects all 400
    are read, in 0.1 seconds. 1,600 objects named in turn from two object streams of 36 MiB, a file of 97
    KB, took 28 seconds, for each stream was decoded again for every object, and end at the bound of the
    page, after 0.14 seconds.

  An object found by scanning is parsed no further than the next object, unless it is not closed there and
  closes further on as an object does (a string can hold what reads as the header of an object): it is then
  read to where it closes. What is parsed past the next object is bounded for the file, by twice its size
  and by 4,096 objects, used in file order; past that, objects are read as far as the next object, and the
  document says what the bound left out (`limit.exceeded`). An object that usable cross-reference data leads
  to ends where it closes, or at the latest where the next place that data gives begins: for an object whose
  header stands alone after white space, the next place where the header of the object the data names there
  stands so; for any other, the next place at all. Text that reads as a header inside an object ends
  nothing, and a closed object is read whole, whatever the other objects of the file are. One that is not
  closed there is read as far as there (`input.repaired`, naming the first such object, where it begins and
  where it was cut: the file states two things that do not agree). Such objects, never closed, were parsed to the
  end of the file, and a file of many of them cost their number times its size (8,000 in 534 KB: 1.3
  seconds on one core); reading every object that the data leads to now parses the file twice at most
  (once, for objects whose headers stand alone), the white space and comments before their headers aside.
  The places are put in order once, when an object is first found not closed within 1 MiB, holding what reads
  as a header, or with something other than white space before its header; a file whose objects are closed,
  with no such text in them, does not need them.

  Where the header of an object should be, what is there is read no further than it takes to tell that it
  is none: an object number, a generation and `obj`, with numbers of 64 characters at most (one of 65 is
  none). White space and comments before and between them can be of any length; they are read, and counted
  as above. (Any token was read to its end, a number, a word or a string as well as white space: 4,000
  entries of the cross-reference data that lead into 800 KB of digits took 6.7 seconds whatever the
  deadline, and take 5 ms; 800 KB of white space took 1.5 seconds, and takes 0.8, or ends at the deadline.)
  The objects inside an object stream have no headers: one that opens a string, an array or a dictionary
  and never closes it is parsed to the end of the decoded stream, and any number of them can begin at the
  same bytes. Each is counted for what is read of it.

  These bounds grow with the size of the file: at 2.8 seconds for each GiB, a file made for it can take 3
  seconds and 11 more for each MB of its size, and as much again before its pages are read. A caller that
  reads untrusted files should pass a context with a deadline, and bound the time of a call from outside as
  well. A deadline of 100 ms ended such files within 165 ms.
- **bounds its memory** by the limits below. Each limit of the first two tables is a number that a caller
  can lower. What is kept of parsed objects for all readers is at most, as counted above, five times
  `ObjectCacheBytes` and one object for each page read at the same time. Each page that is being read holds
  the objects it used last, up to eight times `ObjectCacheBytes` (32 MiB by default) and two objects more,
  and the object streams it used last, up to `ObjectStreamCacheBytes` and two streams more: together never
  more than the bound on a page, for all it holds was charged to it. So `Options.Workers` pages are read in
  that many times as much at most. Each reading of the document holds as much as a page can, without that
  bound, and so does the file, with twice `ObjectCacheBytes` of objects, until it is opened and while it is
  described. What they hold is for the most part what is kept for all: the 40 largest of 1,104 real files
  and five made with long outlines, tags and forms take as much memory together as before it, within 2
  percent, with 1, 4 or 8 workers; the one that takes the most more takes 107 MB, from 68. The count is
  what an object holds, but for what the allocator rounds up: up to 9 percent of a long string, and a third
  of an object that is a single number or short string, 96 bytes that count as 73. The bytes of a string
  that had to be copied, because it was written with an escape in it or in hexadecimal, are among the bytes
  read for it, and one that is not a copy is in the file or in a decoded object stream, which the object
  then keeps: each stream once, so together no more than `MaxDecodedBytes`, for an object of a stream that
  is decoded again holds copies and not the stream. A file of 3.3 KB, 100 objects that lead to one string
  of 1 MiB, held 102 MiB for as long as it was open, and holds 1.1 MiB.
- **gives the same result for any number of workers**, also where a limit cuts the document.

It does **not**

- judge what the text says. Extracted text is data from an untrusted file, and so are the document
  information, the outline, page labels and the names of attached files, which no page displays. A
  consumer that gives them to a language model should treat all of them as it treats the text.
- judge whether text can be seen, or whether it is harmful. It reports what the file declares (text in a
  layer that is off, an annotation that is not shown, text drawn with no ink) and nothing else: colour,
  size, position and what covers the text are not looked at. Detecting threats is outside the library.
- decode JPEG or JPEG 2000. With `ImagesData` their data is handed on as it is in the file, and whatever
  decodes it next is given untrusted bytes. Samples and CCITT fax data are decoded here, into PNG,
  within `MaxDecodedBytes`; the one JPEG decoded is a soft mask's, after its header is checked to be of
  the mask's size.
- extract attached files itself. They go to the `Child` extractor that the caller supplies, at most
  `Limits.MaxDepth` levels deep.

## Limits

The file is read into memory whole, so the memory of a call is the size of the file plus a working set
that the limits bound. A service should set
`MaxInputBytes` to what it is willing to hold, pass a context with a deadline, and bound the number of files
it reads at once.

Limits of `gofastcore.Limits`, set through `Options.Limits`:

| Limit | Default | What happens at the limit |
|---|---|---|
| `MaxInputBytes` | 1 GiB | `ErrLimitExceeded`, before the input is read |
| `MaxDecodedBytes` | 1 GiB | The document ends before the page that would pass it, with `limit.exceeded`. Counted in page order: the content of each page and what it draws, each font's CMaps and program once, with the first page that uses it, each object stream whole and once, with the first page that uses it (or, read for no page, when it is first used: one that does not fit what is left then is not read), and 280 bytes for each page of the page tree. One page decodes no more than 512 MiB, nor more than the limit, and the pages read side by side no more than what is left of it together. The first page of a document that is not attached to another is read as far as the limit goes, with `limit.exceeded` on it, rather than leave the document with no part. A content stream that the limit cuts is read up to the cut, and the warning gives the bytes read; a font that decodes nothing when it is loaded (one of the standard 14 with no program, or one whose program is read only where its text needs it) takes no room and is still used, while one that decodes anything is not loaded once the page has used its limit, and neither its text nor any after it is read |
| `MaxTextBytes` | 256 MiB | The titles of the outline, the names of the parts, and for every block its text and 128 bytes are counted. The page that reaches the limit is cut before the block that does not fit, with `limit.exceeded`; nothing after it is read and attached files are listed only. The pages after it that were already being read add nothing, neither warnings nor attached files. Before a page is laid out, its text with 128 bytes for each piece of it is held to the limit: a page that passes it is cut there, with `limit.exceeded`, and ends the document. The pages read side by side hold no more of such text together than the limit, besides the first of them |
| `MaxParts` | none | The first pages of the range are returned, with `limit.exceeded` |
| `MaxDepth` | 4 | Attached files further down are listed and not extracted |

Limits of `gofastpdf.Extractor`:

| Field | Default | What happens at the limit |
|---|---|---|
| `MaxStreamBytes` | 64 MiB | A stream that decodes to more is cut there; its page gets `limit.exceeded` |
| `ObjectStreamCacheBytes` | 64 MiB, or `MaxDecodedBytes` if less | Decoded object streams beyond it, with their tables, are decoded again when needed |
| `ObjectCacheBytes` | 4 MiB | Parsed objects beyond it are let go and parsed again when needed; an object parsed for the fourth time is kept from then on, beside it, up to four times `ObjectCacheBytes`; past that it is kept as any other. An object weighs the bytes read for it and 64 for each of its values (above) |

Bounds that are fixed:

| What | Bound |
|---|---|
| Objects in a file | 8,388,607, the most the format allows. The table of where they are is no longer than 65,536 entries or eight times the entries the file gives, whichever is more, at 32 bytes each (16 for where the object is, 16 for what is kept of it once it is read), and up to 48 where the table was made longer as it was read (44 measured for 300,000 objects): 403 MB at most for the most objects. An object numbered beyond it is kept by itself |
| Where the `endstream` keywords are, kept for a file with a stream whose `/Length` is wrong or missing | 4 bytes for each 256 bytes of the file (8 in a file of 4 GiB or more): 1/64 of its size, whatever it holds. Nothing in a file whose lengths are right |
| The places of the cross-reference data, put in order when an object needs them | 16 to 20 bytes for each object of the table, and 16 more while they are made |
| Objects read for one page | 128 MiB and 256 times the size of the file, and no more than 1 GiB, counted as said above; the page is cut there, with `limit.exceeded`, and the pages after it are read |
| Objects read for one reading of a document, and for its opening and what belongs to no page | 1 GiB and 4,096 times the size of the file for each of the two; attached PDF files that this library reads as its `Child` take what they read from what their document has left. The document ends there, with `limit.exceeded`; where no page can be read for it, `ErrLimitExceeded` |
| Where the objects begin, kept for a file that was scanned | 4 bytes for each object header (8 in a file of 4 GiB or more), for the first 65,536 headers of the file or one for each 32 bytes of it, whichever is more: 1/8 of its size at most, or 256 KiB. Past them, where the next object begins is found by searching the file from the object. While the file is scanned, 24 bytes for each header it has, in a list made at that length, are held and then released: three times the size of a file of nothing but the shortest headers |
| Values of the arrays and dictionaries of one object, keys included | `MaxDecodedBytes` divided by 64 bytes, and 65,536 at least; past it the object is cut, with `limit.exceeded` |
| Objects of one object stream | What its header holds: an object stream whose /N says more is read for the numbers it has, and decoded no further than `MaxDecodedBytes` allows |
| Pages | 1,048,576 |
| Nesting of arrays and dictionaries | 100 |
| Nesting of forms drawn inside forms | 16, and 10,000 forms on one page |
| Saved graphics states, open marked-content sequences | 4,096 each; of the states, nothing is reported (they place text and are not in it) |
| Text of one page | 16 MiB, in 524,288 pieces, and `MaxTextBytes` as said above |
| Images listed on one page | 100,000 |
| Tiling patterns whose cell is read for its images, on one page | 256 |
| Rules of tables recorded on one page | 65,536; 16,384 for one path. Past 131,072 path operators, or 32,768 segments along an axis, a page's paths are not followed further |
| Work of finding the grids of rules on one page | 262,144 comparisons; 16,384 cells for one grid |
| Pixels of an image whose data is handed on | 268,435,456; its pixels, at one byte each for gray or a table of colours and four with a mask or in colour, count against `MaxDecodedBytes` |
| Width of a row of CCITT fax data | 1,048,576 pixels |
| Functions of the colour spaces of images (Separation, DeviceN) | Each function object is read once for a reading of a document, and no deeper than 8 functions within functions; 1,024 functions stitched by one, 32 in an array; 4,194,304 values read from their dictionaries over the document. A sampled function has at most 4,194,304 samples and 12 inputs; a calculator program 1 MiB and 65,536 operators, a stack of 100. Samples and programs count against `MaxDecodedBytes`, and 64 MiB of them are kept for the functions referred to again |
| Work of those functions | 268,435,456 operations over one image, 1,073,741,824 over a reading of a document; the colour of each sample, or of each set of samples among the last 4,096, is made once. An image past it is not delivered, with `limit.exceeded` |
| A TrueType program read for its cmap | 32 MiB, and 1,048,576 characters of the subtable read; its /CIDToGIDMap 128 KiB |
| Fonts kept for one file | 1,024 |
| Outline items | 131,072, 64 levels deep |
| Attached files | 4,096, and 4,096 associated (`/AF`) with the XObjects of one page; the name and the stated type of each are held to 1,024 bytes |
| Annotations looked at on one page, form fields in a file | 65,536 each, each field and each list of kids that is an object of its own read once however often it is named; a form field's name from 32 levels of fields, and 4,096 options of a choice field |
| Actions chained to an action (`/Next`) | 32 levels, and the first 32 of one list of next actions; each action object, and each list that is an object of its own, looked at once for a page, for its annotations and for the document |
| Text written in the annotations, held as values by the fields, and in the scripts of one page | 16 MiB |
| Text of what the file stores and shows on no page (the stored part) | 16 MiB, a string or a stream taking room for three times its bytes until it is read; the metadata packet and an XFA form's template, each read on its own, where it decodes to at most 5,592,405 bytes (a third of 16 MiB) and to no more than the limit for one stream, else left out; 4,096 scripts, 1,024 entries of the document information and properties of the metadata packet; 16,384 values of one property and 65,536 of the packet; of XFA form data, 64 levels and 4,096 pieces of text of one field; 256 attributes of an XML element |
| Name trees and number trees | 65,536 nodes, 1,048,576 entries, 32 levels |
| Names (attached files, form fields, authors, keys of the document information) | 1,024 bytes |
| Names that are anchors (named destinations, identifiers of structure elements, an XPS document's link targets) | 512 bytes; a longer one is no anchor, and is counted |
| Of the structure tree, on one page | 65,536 marked-content identifiers; 65,536 bytes of a figure's description |
| The grid of a table of the structure tree (or of an XPS document's story fragments) | 262,144 cells, rows times columns; 1,024 rows or columns spanned by one cell. A larger table is its text, as paragraphs |
| Codespace ranges of one CMap | 256; those past them are counted with `limit.exceeded` |
| Elements of the arrays of one operator, text of one code in a ToUnicode map, an inline image's dictionary, a link's address | 1,048,576; 4,096 bytes (the text is cut there, not dropped); 65,536 bytes; 4,096 bytes |
| Warnings of one file | 8 of each code, in the order of their messages, and one more that counts the others |

A limit that cuts something of the output is reported: as an error where there is no document, and where
there is one as `limit.exceeded`, an error, once for each limit on the part or the document it cut, with
a count of what was cut or not read. That includes every fixed bound above that leaves out text, a name,
a value or an address. A bound on what is used only inside the library (the saved graphics states, the
widths of a font, the grids of rules, the fonts kept) changes at most how a page is laid out, and is not
reported. No other code is used for a cut, so a document without `limit.exceeded` lost nothing to a
limit; one that was cut is never returned as if it were whole.

**Counted together with attached files.** Decoded bytes and text are counted for a document and the
files attached to it together, through the budgets of go-fast-core that the context carries. An attached
file is read by the `Child` extractor within what its document has left, and this library reads within
what it is given when it is itself the child. So a file that attaches four thousand files, each just
inside a limit, costs one limit and not four thousand.

**Where the counting happens.** Pages are read side by side. Decoded bytes and text are counted when a
page is handed on in page order, so that the place where a document is cut does not depend on the
number of workers. What pages share (an object stream, a font, the structure tree, the named
destinations) is read the same way whichever worker reads it first, and counted with the first page in
page order that uses it; what a page reports (its warnings, the files it attaches) is added only when it
is handed on, so that a page read past the place where the document is cut adds nothing. What is held and not yet counted is the pages being read and those waiting to be
handed on: at most three for each worker, each of at most 16 MiB of text.

**Blocks count as text.** A block takes memory beyond its text: its place, its kind, and for an image
its size and identifier. A file can draw one small image a hundred thousand times on every page with a
few bytes of content for each. So every block takes 128 bytes from `MaxTextBytes` beyond its text, about
what a block takes written down (the documents of 3,150 real files write 157 bytes a block). At the
default of 256 MiB a document has at most two million blocks, and holds at most about five times the
limit in memory (an image block was measured at 662 bytes). The largest real document met so far, 21
pages that draw 271,808 images, takes an eighth of the default.

## Encrypted files

A password is used to derive the file's key. It is not logged and is not put into any error, warning or
result; an open `File` holds its options, the password among them, until it is closed.
A file encrypted with a method this library does not have is `ErrUnsupported`.

A file encrypted for a certificate is opened with a private key from `Options.Keys`, a `crypto.Decrypter`,
so a key can stay in hardware or in another process: the library asks it to decrypt one small key per
recipient and never sees the private key itself. The file's envelopes are read as DER with
`encoding/asn1`; at most 1,024 envelopes of at most 1 MiB each are tried. A key is taken as the right one
only when both layers of padding check and the content has the length of the file's seed; a key that
does not fit gives `ErrKeyRequired`, never text decrypted with a wrong key.

## XPS and OpenXPS

An XPS or OpenXPS document is a zip archive of XML parts, fonts and images. What is said above of a PDF
file holds for one, with these particulars.

- **The archive and its XML** are read by go-fast-core (`opc`, `xmlscan`). A document type declaration
  in a part is passed over: nothing it declares is read or acted on, and a reference to an entity it
  declares is kept as written, in the table of content types and the relationships parts too, which
  `opc` reads itself (with go-fast-core v0.6.4; before, they were read to the first declaration that
  declares anything and no further). No entity of
  the file's making is expanded, and nothing a part names outside the package is fetched: a resource
  dictionary or an image at an address outside it gets `input.external_reference`. A tag, processing
  instruction, document type declaration or character reference longer than 16 MiB is cut there and
  read past, with `limit.exceeded`.
- **The limit on decoded bytes** (`Limits.MaxDecodedBytes`) bounds what the package decompresses to. It
  is counted page by page in the order of the pages: the markup of a page, its story fragments and the
  resource dictionaries it draws on, a font with the first page that uses it, and the data of an image
  when it is asked for. One page may not pass the limit by itself. So a document that the limit cuts
  ends at the same page for any number of workers, and a font that pages share is read the same way
  whichever worker reads it. The parts that belong to no page (the table of content types,
  relationships, the lists of documents and pages, which the package counts as it opens; then the
  outline, the core properties, the signature definitions and what is read of an image to find its
  size, counted against what the opening left) are bounded by the same number.
- **Further bounds**: 1,048,576 members of the archive and as many pages; 65,536 documents of the
  sequence (past them, `limit.exceeded`; one the package does not have, `input.stream_damaged`); 262,144 addressable names;
  fonts (below); 16,384 named resources and 64
  resource dictionaries of other parts for a page, nested 4 deep; Canvas elements and the content of
  visual brushes read as such nested 256 deep, alternate content 256 deep (an element nested deeper
  is read without recursion, as the text of its Glyphs, with `limit.exceeded`); 16,384 links and 16,384 addressable names of a page, and a link's address of
  4,096 bytes; of a page's story fragments, 131,072 named elements, a name of 512 bytes and 65,536 table
  cells; 131,072 entries of the outline; 1,024 signature definitions with 1 MiB
  of text; 1 MiB read of one image and 64 MiB of all images together to find their sizes (an image
  whose size these, or `MaxDecodedBytes`, leave unread is given none, with `limit.exceeded` on its page,
  as one damaged where its size is written is with `input.stream_damaged`). The text and the shapes of
  one page are bounded as those of a PDF page are.
- **A page** is read under a recover, as a PDF page is: a defect ends that page with `part.failed`, not
  the process. A page whose markup breaks off keeps what stands before the break, with
  `input.stream_damaged`.
- **Fonts** are read for the widths of their glyphs and for which character a glyph shows: the tables
  `head`, `hhea`, `maxp`, `hmtx`, `vhea`, `vmtx`, `cmap`, `name` and `OS/2`. No glyph is drawn and no
  instruction of a font is run. A font part is decompressed once for a document, whatever face of it is
  named, as far as 32 MiB and no further than `MaxDecodedBytes` allows: a program longer than the limit
  is not used, and a face of one longer than 32 MiB only when every table it reads lies in its first
  32 MiB (else it is left out, as below). A face keeps a copy of what it reads and no more: the advances
  of the glyphs as far as the program says it has them, the two subtables of the cmap it looks characters
  up in as far as their own counts reach (a subtable of format 12 that says it has more than 1,114,112
  groups, one for each character, more than one can have, is read to that many, with `input.repaired`),
  and the character of each glyph. The parts of a glyph made of other glyphs are followed nine deep
  (the glyph and eight levels of parts) and no further, however long the chain a program writes: a
  glyph is read 9 times at most to hash the outlines of a program, and once when all its parts are
  followed.
- **Bounds on the fonts of a document**: 4,096 font parts, 4,096 faces, and 256 MiB of the programs and
  of what their faces keep, all together; a part the package does not have takes no room. Of one page,
  4,096 fonts named (past them, `limit.exceeded` with the number of elements set in them), and 64 names of
  fonts that cannot be read told apart (past them, one font stands for the rest of the page's). Which fonts
  the bounds of a document leave out is decided in the order of the pages, as `MaxDecodedBytes` is: those
  the first page names come first, in the order it first names them, then those of the next page that no
  page before it named. The pages read side by side are each given the fonts the document has read so far;
  as the document is put together in page order each page's fonts are checked against that order, and a
  page given others is read again with those. So the fonts left out, and the pages they are left out of,
  are the same for any number of workers; a page read by itself (`Page`) is given its fonts as the first
  page of a document is. A page with fonts left out has `limit.exceeded` with their count, and
  `xps.font_unreadable`; the text set in them is placed by the advances the page states. No XPS file of
  the shared corpus comes near a bound (the most: 20 font parts and faces, 1.66 MB of programs).
- **Memory for fonts**, at most: what the document keeps, 256 MiB as counted above (each program by the
  bytes read, each face by what it keeps, with the face itself and the fonts of its four styles, 25,200
  bytes); for a reading of the pages of a document whose fonts pass a bound, what the order of the pages
  gives and the document does not keep, which that reading keeps for the pages it reads again until it ends, 256 MiB
  more; and for each worker, the program it is reading, 32 MiB and 1 byte, the face it is reading from
  it, 27,551,881 bytes (two cmap subtables of format 12 of 1,114,112 groups, 262,140 bytes of advances
  each way and 262,144 of characters; less than 1 MiB more while it lists the characters), and the fonts
  of the text a page sets in fonts that cannot be read, 65 of 6,112 bytes. Besides these, the names of
  the font parts (a zip archive allows 65,535 bytes each), and what Go's allocator rounds up. A reading
  that reaches no bound keeps nothing more than the document does.
- **Images** are not decoded. The size of a PNG or JPEG image is read from its header by Go's `image`
  package (`DecodeConfig`), that of a TIFF image from its first directory. With `ImagesData` the bytes
  of the part are handed on as they are, and whatever decodes them next is given untrusted bytes.
- **An encrypted package** (the envelope of a rights-managed or password-protected document, a compound
  file) is refused with `ErrUnsupported`. Its streams are listed by go-fast-core's `cfb`; nothing of it
  is decrypted and no server is contacted.

## How this is tested

- Every pull request that changes code fuzzes the targets of `.github/fuzz-targets.txt` for 30 seconds each; the Nightly workflow fuzzes each for 30 minutes, twice a week at most. A release is
  preceded by a longer campaign. Every input that found something is a regression test.
- A soak test reads 3,186 files (the public corpus, and 1,536 further documents that are never used
  for anything else), each in a process of its own under a time limit of a minute and a memory ceiling
  of 1 GiB.
- Tests with files made for the purpose check each bound: pages of a hundred thousand pieces of text,
  images, shapes or names, forms that draw themselves, objects that contain themselves, decompression
  bombs, an outline of a hundred thousand items.
- The suite runs under the race detector on four platforms, and as a 32-bit build.
- For XPS: the fuzz targets `FuzzXPSPage` and `FuzzXPSStructure` give the markup of pages, story
  fragments and outlines to the whole library, and `FuzzIndices`, `FuzzPathData` and `FuzzFace` the
  parsers under it; each bound above has a test with a document made for it; and the public XPS files of
  the shared go-fast corpus are read cut short and with bytes changed, 1,600 copies.

## Reporting a problem

Please report a crash, a hang, unbounded memory, or a way to make the library return text that a file
does not contain, through **GitHub's private vulnerability reporting**: on the repository page, Security,
then "Report a vulnerability". A file that shows the problem is the most useful thing to attach. If the
file is not yours to share, a description of how it was made helps as much.

Problems that are not security problems (wrong text, wrong reading order, a missing feature) are
ordinary issues.

Supported: the latest release.
