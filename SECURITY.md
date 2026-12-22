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
- **stops.** Every loop over something a file decides is bounded, and the context is honoured: for every object
  of a PDF file that is looked up, in its pages and in what it says of itself (document information, outline,
  destinations, form fields, page labels, attached files, structure tree), so also before an object stream is
  decoded again; between pages, every 1,024 operators inside a page (inside one operator where one can be long: every 8,192 bytes of a
  string of a composite font, and every 4,096 codes where a string's codes are gone through one by one; and every
  1,024 tokens of the story fragments of an XPS page), before each content stream and form of a page is decoded,
  and, in `Extract` and `ExtractFile`, every 64 objects and before each object stream decoded while a file
  whose cross-reference data is unusable is scanned for its objects (`Open` and the methods of
  `File` and `Page` that take no context are not stopped). The same holds while a file is scanned for an object that its cross-reference data gets
  wrong or does not name: while the file is opened, its page tree included, the error of the context is the
  error of the opening, and after that a page that is given up gives up
  the scan it set off, which the next page that needs it makes. The search for the next object past those
  whose place is kept, and the look at the objects that are not closed where the next begins, ask the same.

  What reading the objects of a file costs is bounded by its size, in bytes parsed and bytes searched, added,
  but for the costs named after this list:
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
    An object is parsed four times at most, however often the pages read it, while what is kept for good fits:
    what is kept of the objects read is let go when it passes `ObjectCacheBytes`, and an object parsed for the
    fourth time is kept from then on, up to four times `ObjectCacheBytes` (16 MiB by default). An object weighs
    the bytes of its names and strings and 64 bytes for each of its values, at any depth. The first 65,536
    values of an object that has more are parsed twice, and counted once here.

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

  The header of an object is looked for in the first 4 KiB where the cross-reference data leads to, white space
  and comments included; an object whose header ends further on is found by scanning.

  **Four costs are of time only, are not bounded by the library, and are ended by the deadline of the caller. A
  service that reads untrusted files must set one**, on the context of `Extract`, `ExtractFile`, `Document` or
  `Parts`:
  - Objects that many pages name and that do not fit what is kept are parsed again and again. Of those with
    more than 65,536 values the last one parsed is kept too, so one of them costs little (400 pages and one
    object of 300,000 values, a file of 7 KB: 0.13 seconds, where it took 6), and two in turn do not: 200 pages
    that each name two objects of 1,048,576 values, a file of 12 KB, take 20 seconds with one worker.
  - Objects named in turn from object streams that are not kept together (`ObjectStreamCacheBytes`) have a
    stream decoded for each, and an object of a stream that is never closed is parsed to the end of the stream.
    400 objects in turn from two streams of 36 MiB, a file of 154 KB, take 5.9 seconds; a page that names 600
    objects that open a string in front of one of 1 MiB, a file of 7 KB, takes 0.8 seconds.
  - A name is looked for in a node of a name tree, which is parsed for each name if it does not fit what is kept.
    An outline of 100 entries onto a node of 50,000 names whose destinations are written `/XYZ 40 700 0`, a
    file of 918 KB, takes 1.7 seconds. The same node with destinations written `/Fit` fits, and takes 0.06
    seconds, as 20,000 entries onto a node of 20,000 names do (0.05).
  - Each word of a page is compared with each box of its links, with `Spans`, and each picture also
    without it: a page of 32,768 cells and as many links, a file of 322 KB, takes 2.9 seconds, and 4,000
    pictures drawn on a page that names one link of 64 boxes 4,000 times, a file of 1,266 bytes, 2.2. The context
    is looked at for each word and each picture. No list of what lies over what is kept: it took 16 bytes for
    each cell and link that lie over one another, 288 MiB for a file of 1 KB.

  With a deadline of 100 ms each of these files is given up within 160 ms, and so is every other that was made to
  test this, within 220 ms, but for the largest objects and the largest pages. One object, and
  one stream, is read to its end before the context is looked at again: with an object of 8.4 million values that is after 0.6 seconds.
  The search for tables looks at the context too, once in 32,768 steps. Without a deadline its time grows with the
  square of the columns, with the cube where level rules are drawn between the rows, and for tables drawn with
  upright rules with the square of the rows: 8 rows of 32,000 columns, a file of 17 KB, take 11 seconds, 8 rows of
  2,000 columns with a rule under each, 1.8 KB, 12, and 32,000 rows of text in 3 columns between two rules, 7 KB,
  5. So does the choice of the block that a named destination is at, with `Spans` (120,000 names and 60,000
  pictures on one page, 318 KB: 12 seconds), and of the link of a picture in a `Link` element (500,000 annotations
  in the element and 60,000 links on the page, 7 KB: 6 seconds). With a deadline of 1 second each of these files is
  given up within 0.2 seconds of it. What is done once for each piece of text of a page does not look at it: a page
  with 500,000 of them, about the most that are read, was given up 0.34 seconds after it.

  What describes a document (its outline, destinations, form fields and the like) is read once for a `File`: a
  caller that waits while another goroutine reads it is not stopped by its own deadline until that reading ends,
  so each caller of a `File` that is shared needs a deadline.
- **parses one object of more than 65,536 values at a time**, however many pages are read side by side. Each page
  had one of its own, so that a file of 5 KB took more than 2 GB with 8 workers, and a deadline ended it only
  after that. What remains is the cost of one such object: one of 8.4 million values, a file of 35 KB, takes about 2
  GB at the peak, with 1 worker or with 24. An object has at most `MaxDecodedBytes` divided by 64 bytes of
  values, 16.8 million by default, which would take about 4 GB (not measured: twice the one above). A service
  that reads files from strangers sets `MaxDecodedBytes` lower: at 64 MiB an object has 1 million values at most.
- **bounds its memory** by the limits below, with one exception. Each is a number that a caller can lower. The
  objects that are kept weigh five times `ObjectCacheBytes` and one object at most, with their strings, and the one of more than
  65,536 values parsed last is kept beside them until the next one takes its place or the file is closed: a file
  of 3.3 KB, 100 objects that lead to one string of 1 MiB, holds 1.1 MiB after it is read once, and 19 MiB
  after six readings. The exception is a name tree that is not in order, or does not have a name that is
  looked for: it is read whole, once, and the destinations in it are kept as the file gives them, outside these
  limits. 60 nodes that open in front of one
  array of 30,000 numbers, a file of 1.2 KB, take about 160 MiB at the peak, and 90 MiB are held for as long as the
  file is open.

  While a page is laid out, each piece of its text takes memory, 0.9 to 2.5 KB in the files tried: 296 MiB for 128,000
  pieces in columns side by side, a file of 9 KB, and so about 1.3 GB for the 524,288 that are read of a page. The
  upright rules of tables cut such pieces, at up to 524,288 places more, and each part takes about 1 KB: 83 MiB for
  80,000 parts, and so about 0.5 GB more (both extrapolated, not measured). To that the search for tables adds up to
  about 25 MiB for a grid just under its bound, however few pieces are in it, one grid at a time, and each table it
  finds holds 16 bytes for each cell, 4 MiB at the most, beside what its pieces take: 8 tables of 500 rows and 500
  columns, a file of 34 KB, take 45 MiB, 3 KB for each piece with the tables counted in. The tables that the file
  declares on a page are made until they alone pass `MaxTextBytes`, where the page is cut. One cell that says what it
  spans is enough for a table, so a small file reaches that, and what they hold is more than what is counted: 218 MiB
  under a limit of 128 MiB for tables of 500 rows and 500 columns, a file of 138 KB, and 221 under one of 64 for
  tables of 1,024 rows and one column, 525 KB. At the default limit that is about 450 and 900 MiB (extrapolated, not
  measured). All of this is for each page that is read at the same time. A caller that reads untrusted files should
  bound the memory of the process from outside.
- **gives the same result for any number of workers**, also where a limit cuts the document.

It does **not**

- judge what the text says. Extracted text is data from an untrusted file, and so are the document
  information, the outline, page labels and the names of attached files, which no page displays. A
  consumer that gives them to a language model should treat all of them as it treats the text.
- judge whether text can be seen, or whether it is harmful. It reports what the file declares (text in a
  layer that is off, an annotation that is not shown, text drawn with no ink) and nothing else: colour,
  size, position and what covers the text are not looked at. Detecting threats is outside the library.
- decode a JPEG that is the picture on the page as it is. With `ImagesData` its data is
  handed on as it is in the file (but for an orientation in its EXIF data, which is set to upright), and whatever decodes it next is given untrusted bytes; so is JPEG 2000 data that cannot be decoded here (`image/jp2`). Samples, CCITT
  fax, JBIG2 and JPEG 2000 data are decoded here, into PNG or JPEG, within the bounds below. With `ImagesData` alone, a JPEG that the page turns, masks
  or gives other colours is decoded too, by Go's `image/jpeg`, within the bounds below, which are looked at in
  its header before anything is allocated; so is the JPEG of a soft mask, after its header is checked to be
  of the mask's size.
- extract attached files itself. They go to the `Child` extractor that the caller supplies, at most
  `Limits.MaxDepth` levels deep.

## Limits

The file is read into memory whole, so the memory of a call is the size of the file plus a working set
that the limits bound, but for the names above. A service should set
`MaxInputBytes` to what it is willing to hold, pass a context with a deadline, and bound the number of files
it reads at once.

Two defaults grow with the size of the file, so that a large file that is full of text or of pictures is read
whole: `MaxDecodedBytes`, 1 GiB and 8 times its bytes, and `MaxTextBytes`, 256 MiB and 8 times its bytes. A
hostile file gains by it too: one of 100 MB may have 1.87 GB (1.75 GiB) decoded, where it was 1.07 GB (1 GiB). The
dearest content tried, pages of text in tables with ruled lines, all drawn from one stream of 39 KB, takes
1.37, 2.74 and 5.14 seconds of processor time for 32, 64 and 128 MiB decoded, so about 70 seconds for 1.87 GB if it goes
on so (about 40 for 1 GiB), shared by the cores. What is decoded for the data of images, where
`ImagesData` asks for it, has a count of its own, of 16 times the limit: a caller who sets `MaxDecodedBytes` to 64 MiB
allows 1 GiB of it. The times that follow were measured when it was 8 times the limit, and what fills it takes up to twice as long now. The dearest file tried, 168 KB of pictures in CMYK with one bit for each ink, took
100 seconds of processor time at the default limits, in 1.5 GB of memory; with one picture of such samples turned on its side it would
be about 130 for each GiB of the limit, and in the colours of Lab, in JPEG or black and white 8 pixels wide 30 to 95. The cores share that where there is more than one
picture. JBIG2 data made to be slow takes
100 to 165 seconds for each GiB of the limit (a file of 6 MB whose pictures are many regions of a few bytes; one of 280 KB, pictures refined again and again: 105 to 125), and
is decoded by one core at a time. A deadline ends it inside a picture, within 10 milliseconds of it where it was tried. With the 30 seconds that the commands allow a file it ends there, with no
document. The data handed on has a bound as well, the limit itself. What each step from the page to the picture counts for is below (Pictures). That data is held in the document, and a deadline does not bound it: noise made 128 MiB of it in a
second with 4 cores. A service that reads files from strangers sets both limits
itself, beside the deadline.

Limits of `gofastcore.Limits`, set through `Options.Limits`:

| Limit | Default | What happens at the limit |
|---|---|---|
| `MaxInputBytes` | 1 GiB | `ErrLimitExceeded`, before the input is read |
| `MaxDecodedBytes` | 1 GiB and 8 times the size of the file | The document ends before the page that would pass it, with `limit.exceeded`. Every filter of a stream counts with what it puts out, or takes in where that is more. Counted in page order: the content of each page and what it draws, each font's CMaps and program once, with the first page that uses it, each object stream whole and once, with the first page that uses it (or, read for no page, when it is first used: one that does not fit what is left then is not read), and 280 bytes for each page of the page tree. One page decodes no more than 512 MiB, nor more than the limit, and the pages read side by side no more than what is left of it together. The first page of a document that is not attached to another is read as far as the limit goes, with `limit.exceeded` on it, rather than leave the document with no part. A content stream that the limit cuts is read up to the cut, and the warning gives the bytes read; a font that decodes nothing when it is loaded (one of the standard 14 with no program, or one whose program is read only where its text needs it) takes no room and is still used, while one that decodes anything is not loaded once the page has used its limit, and neither its text nor any after it is read |
| `MaxTextBytes` | 256 MiB and 8 times the size of the file | The titles of the outline, the names of the parts, and for every block its text and 128 bytes are counted, with 48 bytes for each row of a table, 16 for each cell and 24 for each cell that is a link. The page that reaches the limit is cut before the block that does not fit, with `limit.exceeded`; nothing after it is read and attached files are listed only. The pages after it that were already being read add nothing, neither warnings nor attached files. Before a page is laid out, its text with 128 bytes for each piece of it is held to the limit: a page that passes it is cut there, with `limit.exceeded`, and ends the document. The pages read side by side hold no more of such text together than the limit, besides the first of them |
| `MaxParts` | none | The first pages of the range are returned, with `limit.exceeded` |
| `MaxDepth` | 4 | Attached files further down are listed and not extracted |

Limits of `gofastpdf.Extractor`:

| Field | Default | What happens at the limit |
|---|---|---|
| `MaxStreamBytes` | 64 MiB | A stream that decodes to more is cut there; its page gets `limit.exceeded` |
| `ObjectStreamCacheBytes` | 64 MiB, or `MaxDecodedBytes` if less | Decoded object streams beyond it, with their tables, are decoded again when needed |
| `ObjectCacheBytes` | 4 MiB | Parsed objects beyond it are let go and parsed again when needed; an object parsed for the fourth time is kept from then on, beside it, up to four times `ObjectCacheBytes`; past that it is kept as any other. The weight is 64 bytes for each value and the bytes of names and strings (above) |

Bounds that are fixed:

| What | Bound |
|---|---|
| Objects in a file | 8,388,607, the most the format allows. The table of where they are is no longer than 65,536 entries or eight times the entries the file gives, whichever is more, at 32 bytes each (16 for where the object is, 16 for what is kept of it once it is read): 268 MB for the most objects. An object numbered beyond it is kept by itself |
| Where the `endstream` keywords are, kept for a file with a stream whose `/Length` is wrong or missing | 4 bytes for each 256 bytes of the file (8 in a file of 4 GiB or more): 1/64 of its size, whatever it holds. Nothing in a file whose lengths are right |
| The places of the cross-reference data, put in order when an object needs them | 16 bytes for each object of the table while they are made, and 16 at most after |
| Where the objects begin, kept for a file that was scanned | 4 bytes for each object header (8 in a file of 4 GiB or more), for the first 65,536 headers of the file or one for each 32 bytes of it, whichever is more: 1/8 of its size at most, or 256 KiB. Past them, where the next object begins is found by searching the file from the object. While the file is scanned, 24 bytes for each header it has, in a list made at that length, are held and then released: three times the size of a file of nothing but the shortest headers |
| Values of the arrays and dictionaries of one object, keys included | `MaxDecodedBytes` divided by 64 bytes, and 65,536 at least; past it the object is cut, with `limit.exceeded` |
| The colour space, colour key, decode array or filters of an image, where one is an object of more than 65,536 elements | Not read: the first 65,536 elements are read once, the image is read as if the entry were not there, and the file says so with one `limit.exceeded` |
| Objects of one object stream | What its header holds: an object stream whose /N says more is read for the numbers it has, and decoded no further than `MaxDecodedBytes` allows |
| Pages | 1,048,576 |
| Nesting of arrays and dictionaries | 100 |
| Nesting of forms drawn inside forms | 16, and 10,000 forms on one page |
| Saved graphics states, open marked-content sequences | 4,096 each; of the states, nothing is reported (they place text and are not in it) |
| Text of one page | 16 MiB, in 524,288 pieces, and `MaxTextBytes` as said above |
| Images listed on one page | 100,000 |
| Work of saying how much text is under each image of one page | 16,777,216 comparisons of an image with a piece of text. Past it only the largest images, one at least, are compared and say it, with `limit.exceeded` |
| Tiling patterns whose cell is read for its images, on one page | 256 |
| Rules of tables recorded on one page | 65,536; 16,384 for one path. Past 131,072 path operators, or 32,768 segments along an axis, a page's paths are not followed further |
| Work of finding the grids of rules on one page | 262,144 comparisons; 16,384 cells for one grid |
| Pixels of an image whose data is handed on | 268,435,456, and 1,048,576 on a side |
| What is decoded for the data of images | 16 times `MaxDecodedBytes`, whatever that is, so 16 GiB and 128 times the size of the file by default, counted apart from the pages in their order, with the object streams that only the data needs, so that asking for the data costs no page and no text, whatever the number of workers. Past it the images that follow have no data, but for a JPEG or a JPEG 2000, which is given as the file holds it, with `limit.exceeded` on their pages. The bytes of the JPEG and JPEG 2000 images, and of the images of an XPS package, as they are read, have a count of their own, `MaxDecodedBytes`. A document and those embedded in it, of whatever kind, share the first count and that of the data handed on, which are go-fast-core's (`DecodeBudget.TakePicture`, `TakePictureData`). The count of the bytes read is shared by a PDF and those embedded in it; one embedded in another kind of document has it by what is left of the limit that the two share, and what it takes is gone for what is read after it. Each picture counts for 1,024 bytes, what is decoded for it and the pixels made of it (Pictures, below). The whole sum is in images.go, at `rowBytes`, and for JPEG and PNG files go-fast-core's (`picture.Floor`) |
| Data of images handed on | `MaxDecodedBytes`, for all images together. The first that does not fit, in the order of the pages, and all after it have none, with `limit.exceeded` on their pages. No more is held at any time, besides the pictures being made |
| A JPEG that is decoded to be given as the page shows it | 268,435,456 pixels, 100 scans, 1 GiB of memory for its samples and the pixels made of them, all reckoned from its header before it is decoded. It counts as above, with the bytes of its file, the samples of its blocks, or the bytes of the pixels made of it where those are more, and a quarter of the samples again for each scan after the first, whether it proves damaged or not. A JPEG past a bound is given as the file holds it, with `limit.exceeded` and `image.as_stored` |
| A JPEG 2000 image that is decoded | 268,435,456 pixels, 1,048,576 on a side, samples of 16 bits, 1 GiB of memory for its samples and what decoding them takes, asked for before it is allocated. It counts against the room for pictures, with its samples, the pixels made of them and its mask; past it the image is given as the file holds it (`image/jp2`), with `limit.exceeded` and `image.as_stored`. The work of finding its packets is bounded by its pixels and its bytes, and by 134,217,728 steps. Data past those bounds, or that needs Part 2 or the high-throughput coder of Part 15, is given as the file holds it (`image/jp2`), with `image.as_stored` |
| The layers of a scanned page made one picture | 64 images for one picture; a page with more is left as it is. The picture has at most 268,435,456 pixels, fewer than its finest layer where that would be more. Such pictures have room of their own, as much as the room for pictures is when the document begins (16 times `MaxDecodedBytes` for a document read alone), for a PDF document and those embedded in it: a picture counts with four bytes a pixel, one a pixel where it is gray, and a JPEG that is decoded for it with four a pixel more. Where that room is used up each layer is given apart, as it would be without this, so no image is without its data for it. The layers are found by what the page draws and by their dictionaries, with nothing decoded |
| A picture whose mask has more pixels than it has | Given with the pixels of the mask, at 4 bytes each besides 5 for each of its own (none where it is of one colour), within the bounds above; past them with its own pixels, with `limit.exceeded` and `image.as_stored` |
| Pictures made at a time | No more than `Workers` together with the pages being read. The samples that wait to be made and what is made take no more than 1 GiB together, besides one picture that takes more, which is made alone |
| Width of a row of CCITT fax data | 1,048,576 pixels |
| JBIG2 data of an image or of its mask | 1,048,576 pixels for the width and the height of each of its regions, symbols and patterns. What it decodes to while it is read (the page, its regions, the symbols and patterns they are drawn from) is held to `MaxStreamBytes`, or to what is left of the work if less, before memory is taken for it, and the pixels gone over to 8 times as many, where a row, a symbol, a segment and a reference to one count as some pixels even if they have none, a bit of its codes as 6, and one of an integer or of the number of a symbol as 1, also where it takes no codes (so a picture of nothing but noise can have 70 million pixels at the default); past either the image has no data, with `limit.exceeded`. One such image is read at a time. The decoded globals (`/JBIG2Globals`) are kept until an image with others, or the end of the reading: `MaxStreamBytes` at most. While the globals of the next image are read, those before are still held, with the data that the new ones are decoded from; the image is decoded after that: 286 MiB resident was the most that files made for it reached at the defaults |
| Functions of the colour spaces of images (Separation, DeviceN) | Each function object is read once for a reading of a document, and once more for the data of images, and no deeper than 8 functions within functions; 1,024 functions stitched by one, 32 in an array; 4,194,304 values read from their dictionaries over the document, and as many again for the data of images. A sampled function has at most 4,194,304 samples and 12 inputs; a calculator program 1 MiB and 65,536 operators, a stack of 100. Samples and programs count with what is decoded for the data of images, and 64 MiB of them are kept for the functions referred to again |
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
| The grid of a table | 262,144 cells, rows times columns; the rows are lines of text for a table that is found by how its text lines up, or by rules between its columns alone. In the structure tree, and in an XPS document's story fragments, 1,024 rows or columns spanned by one cell. A larger grid is not given as a table, also where it is mostly empty and would be none: its text is laid out as the rest of the page is, with `limit.exceeded` |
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
what a block takes written down (the documents of 3,150 real files write 157 bytes a block). Under a
limit of 256 MiB, the default for a small file, a document has at most two million blocks, and it holds about five times the
limit in memory (an image block was measured at 662 bytes), and with `ImagesData`, whose blocks hold the data of
small inline pictures too, up to 16 times. The largest real document met so far, 21
pages that draw 271,808 images, takes an eighth of 256 MiB. The default grows with the size of the file
(8 bytes for each of its bytes), so a service that reads files from strangers sets `MaxTextBytes` itself.

### Pictures

What a file commands between an image drawn on a page and its data in the document, with `ImagesData`, and what bounds it. The *work* is the 16 times
`MaxDecodedBytes` of the table above.

| Step | What the file says | What bounds it |
|---|---|---|
| The image is drawn | How often, and with what dictionary | 100,000 images on a page. The dictionary of an image is read once for a page; the picture is made once for each position it is shown in |
| The objects its dictionary names are read | How many values they have, and how many images name them | An object of more than some 1,000 values counts for the work with its weight each time it is read for a picture (64 bytes for each value). An object stream that only the data of images uses counts for it too, once |
| Its streams are decoded: samples, mask, JPEG, table of colours, samples and programs of functions | How many filters, and how much each makes of how little | Every filter counts with the bytes it puts out, or takes in where those are more, whatever comes of it; none puts out more than is left of the work. The content of pages, fonts, and attached files are counted the same way |
| A JPEG or JPEG 2000 file, or a part of an XPS package, is read | How long it is | `MaxDecodedBytes` for all of them. One that is read again, for another position, counts for the work |
| CCITT fax data is decoded | The rows and columns | 1,048,576 pixels a row; each row counts rounded up to a byte, and the data as the file holds it as well |
| JBIG2 data is decoded, as a picture or as a mask | The size of the page, of its regions and symbols, and how often they are drawn | The bounds above. It counts with its samples, or an eighth of the pixels gone over if that is more, a bit of its codes counting as 6 and one of an integer as 1 (with the globals 1.18 times the samples for scanned pages), and its data as the file holds it. The globals count the same way, once for images that follow each other with the same ones |
| A JPEG is decoded, as a picture or as a mask | Its size, its sampling and the number of its scans | 268,435,456 pixels, 100 scans, 1 GiB of memory. The samples of its blocks count, and a quarter of them again for each scan after the first |
| The colour space is read | Functions within functions, a table of colours made by one, the arrays `/Decode` and `/Range` | The bounds on functions above; a table takes the work of its function for each colour, up to 256, and 4 bytes for each. Of the arrays only the numbers that belong to a component are read |
| The colours are made | The number of pixels, and how dear one is | The bytes of the pixels made: none for samples written as they are (a stencil, gray of up to 4 bits, a table of colours of up to 8: a black-and-white page of 300 dpi takes about 1 MB), one for each pixel of other gray and of one ink, four in colour or for a table of colours or an ink of 16 bits, five with a mask; 12 more for each in Lab. The operations of functions have their own count |
| A mask finer than the picture gives its pixels | The size of the mask | 4 bytes for each pixel of the result besides |
| The picture is turned and written as PNG or JPEG | How many rows it has, and how wide they are | 16 bytes for each row of a PNG, as it is shown. The rows that the encoder holds are part of the memory of the picture |
| It waits for the page it is on | How many wait | 1 GiB for all that is being made and waits, or one picture that takes more |
| It is handed on | How much it is | `MaxDecodedBytes` for all together; the memory kept for one is no more than an eighth larger than its data, besides what Go's allocator rounds up |

A context that is cancelled, or a deadline, is looked at in every one of these steps and within the long ones. The
last step of a progressive JPEG, which makes its samples of its coefficients, cannot be stopped: it takes
half a second for the largest that the bounds allow. Not counted is the compressed data of a part of an XPS package:
a part whose data is nothing is read to its end, and a hostile archive can have many parts that are the same bytes: 100 such
parts of one archive of 10 MB took 3 to 4 seconds. The deadline bounds it.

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
  resource dictionaries it draws on, and a font with the first page that uses it. The data of images,
  when it is asked for, has counts of its own, as in a PDF. One page may not pass the limit by itself. So a document that the limit cuts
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
- **Images** are not decoded, but for one case. The size of a PNG or JPEG image is read from its header by
  Go's `image` package (`DecodeConfig`), that of a TIFF image from its first directory. With `ImagesData` the
  bytes of the part are handed on as they are, and whatever decodes them next is given untrusted bytes. A PNG
  or JPEG that the page shows turned or mirrored is decoded by the same package and written again, within the
  bounds on the JPEG pictures of a PDF (a PNG counts for 1,024 bytes, 16 for each row read and each written, and 1, 4 or 8 a pixel, with a table of colours, of up to 8 bits and of 16, and is decoded
  only where there is room for three times its pixels).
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
