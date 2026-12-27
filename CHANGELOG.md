# Changelog

## v0.19.0 (2026-12-27)

- **The licence is the Apache License 2.0**, where it was MIT. Commercial use, changes and forks are free as before, and nothing you build with it has to be opened. New are a grant of patent rights, credits in `NOTICE` that stay with every copy, a note in files that somebody changed, and the plain statement that the licence gives no right to the go-fast name and logo ([TRADEMARKS.md](https://github.com/go-fast-docs/go-fast/blob/main/TRADEMARKS.md)). Releases up to v0.18.1 stay under MIT.
- **New option `--exclude-notes[=kinds]`** in the command: Markdown, HTML and text without comments and other notes. It comes with go-fast-core v0.19.0 (was v0.16.0).

## v0.18.1 (2026-12-27)

- **The README lists the warning codes of this library** and what each states.
- **Old records of speed are removed** (`bench/*.txt`, one for each phase and release); `bench/compare.sh` measures against a commit.
- **Comments and names say what is so now.** Comments that named phases of the work, tests that no longer exist or people are corrected, and parameters, results and functions nothing used are gone.
- **The code is written as Go 1.26 has it.** `go fix` was run over it (`min` and `max`, ranges over numbers and the like). Nothing it gives changes.
- **The workflow that fuzzes is named Weekly.** It was still named Nightly, and has run once a week since 2026-12-24.
- **The command's `-timeout` comes from go-fast-core**, as in every go-fast command. What it does is the same.
- **Two passages written out twice are there once:** the reading of the codes of a long string that can be called off (`internal/font`), and the taking of the grids of ruled and of shaded tables (`internal/layout`). What the library gives is the same.
- **On go-fast-core v0.16.0** (was v0.15.2), which counts a reference to white space outside the root element of an XML file (`&#32;`) as text outside it.
- **The README is short, and what it said in detail is in `docs`**, in a file for each subject: the command, the library, how each kind of file maps, the warnings, the limits, speed. The detailed text is what it was, but for its references to other sections, which are links now.

## v0.18.0 (2026-12-26)

- **The descriptions of formulas in tagged PDFs are read.** The `/Alt` of a `Formula` element (words from Word, the
  LaTeX source from LaTeX) follows the block that holds the formula, as a `note` of type `attribute` with the box of
  the formula. The text of the formula stays as it was. A formula drawn as an image gives its description to the image,
  as a figure does.
  - New test `TestFormulaDescription`: it failed before the change.
- **The description of a figure that has no image is given.** A chart or a logo drawn with lines and areas, or a figure
  of text alone, had its `/Alt` read and left out. It is now a `note` of type `attribute`, where an image in its place
  would stand, with the box of what is drawn. Where the figure has an identifier and text of its own, the identifier
  (`Loc.Anchor`) is now on the note, the first block of the figure, and no longer on that text.
  - New tests `TestFigureWithoutImage` and `TestFigureWithoutImageIsNoText`: both failed before the change.
- **The descriptions of figures and formulas are read up to 16 MiB for a page.** One string that very many figures
  refer to was read again for each: a file of 2.3 MB with 20,000 of them took 1.3 GB of memory, and now takes 60 MB.
  Those past the bound are counted in `limit.exceeded`.
  - `TestLimitStructure` has the case: it failed before the change.
- The warning about a description longer than 64 KiB says "descriptions of figures and formulas".

## v0.17.2 (2026-12-25)

- **Faster on batches: what pictures need is worked out only for pictures.** Since v0.13.0 the clips of a page, the search for scans and the crop of pictures had made reading slower. A clipping path is now read when a picture is drawn under it, not when it is set; a page whose text all has ink and lies over its pictures is not searched for text under them; a picture that its clip shows whole is not measured against it; and long arrays and lists of pictures grow in fewer steps. The output is the same, byte for byte, on both halves of the public corpus and on 2,000 further files. The open half, 24 documents at once, takes 160 ms, from 173 ms; with one worker the command takes 3% less.
  - `TestImageClip` has the clips held back, each also read at once; new `TestImageClipAppearance`, `TestInked` and `TestStackHoldsNothing`.
- Built on go-fast-core v0.15.2, which builds the text of blocks faster. The output is the same.

## v0.17.1 (2026-12-24)

- **Text drawn out of its order is read where it stands.** A link that a program draws after the text on both sides of it was put behind that text where it ended exactly where the text began: `, page 453523 mai 2023` for `23 mai 2023, page 4535` in files of the French Assemblée nationale (dompdf). It was taken for text written from right to left; that now takes letters of such a script, or a piece of a word.
  - New `TestLinkDrawnAfterItsLine`; it failed before the change. A comma that touches the word before it has no space put before it.
- **A line justified by character spacing alone is read as words.** `dalle ore 9:30` was `dalle or e 9 : 3 0`. It is so where the line is one string with spaces of its own; letters set apart in several strings are read as before.
  - New case in `TestLetterSpacing`.
- **Glyph names that are character codes in hexadecimal are read** (`G61` is `a`), as printer drivers of Windows write them. They were unmapped or read by the glyph's own code. They are read as windows-1252 and counted in `pdf.glyph_text_assumed`: letters of another code page come out as those of windows-1252.
  - New case in `TestSimpleFonts`.
- **A stream whose keyword has a space after it, before the end of the line, is read.** Its first byte was taken to be the space, and a compressed page came out empty.
  - New cases in `TestStreamData`.
- On 2,000 PDFs of the two rounds of the benchmark 15 files change, 9 of them in one or two places.
- Of the public corpus one file scores lower, and its baseline says so: `perf_text_transformed.pdf`, a page of invented words for measuring speed. Its line `nefiorpe gravipholu sinsinberit` is now read as the file has it, and the reference has it in pieces.
- Built on go-fast-core v0.15.1.

## v0.17.0 (2026-12-23)

- **The entries of a list of references, `[1]`, `[2]`, ..., are list
  items**, each with its number as its marker. They were paragraphs, and two
  entries became one where the last line of the first was full. A number in
  square brackets is a marker only where the next or the one before it starts
  a line of the page too, and not where a sentence that cites it runs on from
  the line above. Of 2,089 PDFs, 26 change, in the kind and the bounds of
  blocks only: their text is the same.
  - New cases in `TestMarkerOnlyInAList`, `TestListMarker` and `TestMarkers`;
    those of a list failed before the change.

## v0.16.3 (2026-12-23)

- **Labels and numbers of matplotlib figures set in a font without glyph names are read.** Matplotlib names the glyphs of such a font by their numbers in the font (`uni00000026`), which was read as a character of Unicode: `Class of the digits` came out as `�&l�D�V�V` and the values of a heat map were lost. A name with U+0000 in it now names no character, and the text is read by its codes, with `pdf.glyph_text_assumed`, as other tools read it.
  - Of 2,089 files, 1 changes.

## v0.16.2 (2026-12-23)

- **On go-fast-core v0.15.0.** What the library reads and writes is
  unchanged. `Options.Rounded`, new in core, is passed on to embedded
  documents: spreadsheets now have every digit their files store, and the
  option gives the numbers as the cells show them.

## v0.16.1 (2026-12-22)

- **A heading in bold is not joined to the text under it where the two stand as far apart as lines set double.** v0.16.0 joins lines
  further apart than is common on the page where the sentence visibly runs on, and a heading that ends in a letter seemed to run on
  into a line that begins with a small one: 13 headings of a specification of 453 pages were part of the paragraph after them. A
  line in bold is no longer joined so to one that does not start in bold. Nothing else changes: the Markdown of 1,066 development
  files is the same, and so are the paragraphs of the 845 tagged files that they are scored on.
  - New cases of `TestParagraphs`; the one with such a heading failed before the change.

## v0.16.0 (2026-12-22)

- **The command writes HTML**: `-format html`, a page for one document and one page of all for several. It has what the Markdown has,
  and merged cells, underlining, the numbers of a list and the places that links lead to (go-fast-core's README, HTML).
  `-fragment` writes an `<article>` in place of a page, and with `-images files` or `data` drawings of Windows (WMF, EMF) are SVG.
- go-fast-core is v0.14.0.
- **Paragraphs set double on a page of lines set single are whole more often**, as in court opinions with long quotations. How far
  apart two lines of a paragraph may be was judged by the most common distance of the page alone. Now lines that stand closer
  together than the rest of the page end their paragraph at a wider space, and lines further apart than is common are joined
  where they stand evenly and the sentence visibly runs on (README, Limitations). Held against the paragraphs that 615 tagged
  files declare, files of a public web crawl that were scored once and not looked at: of the 83 with many lines set wide 48 are
  better and 4 worse, of the 532 others 28 better and 12 worse. A tenth fewer paragraphs are cut where they should not be.

Pictures, in the order the changes were made. Each is measured against the one before it, so the figures of the last
ones (`-images data`, scanned books in layers) are those of this version.

- **A JPEG 2000 image is given as the page shows it, a JPEG, or a PNG where it has transparency** (README, `image.as_stored`). With `ImagesData` its data was the JPEG 2000 data of the file, which few programs open, without its mask and without the colour space of the PDF. It is now decoded (`internal/jpx`) and written as a JPEG of quality 92, or as a PNG where the image has a mask, opacity of its own (`SMaskInData`), a table of colours or is a stencil. A colour space in the image's dictionary is used in place of the one in the data, and a mask whose own data is JPEG 2000 is read.
  - What cannot be decoded is still given as the file holds it (`image/jp2`), and the page says why with `image.as_stored`; where the room for pictures is used up, it is given as the file holds it, with `image.as_stored` and `limit.exceeded`. Decoding these images counts against the room for pictures, as it does for the others. Data that is damaged in part is given as far as it could be decoded, with `input.stream_damaged`.
  - New `TestJPEG2000Images`, `TestJPEG2000Turned`, `TestJPEG2000ColourSpace`, `TestJPEG2000Masks`, `TestJPEG2000NotDecoded`, `TestJPEG2000Limit`, `TestJPEG2000LimitTwoImages` and `TestJPEG2000Meta`.
  - Measured with the data of the images, against v0.15.0. Over 175 scanned documents, 42 hold 12,773 JPEG 2000 images: 7,647 are now JPEG or PNG, and each opens with the size its block states; 5,126, in 16 books, are past the room for pictures at the default limits and are given as the file holds them, as before. The pages that say `image.as_stored` go from 6,090 to 2,600. Over the 1,089 development files, 13 hold 27: 26 are converted, and one of 212 million pixels is not. No image that had data is without it, and nothing but the images and what is said of them differs. In two files an image of samples has its mask, which is JPEG 2000 data, where it was given without it.
  - What it costs, where the data is asked for: a book of 774 pages and 39 MB, whose 1,548 images are JPEG 2000, of which 595 fit the room for pictures, takes 70 s of processor time where it took 0.7 s, 1,917 MB of memory where it took 117 MB, and its JSON is 1,019 MB where it was 17 MB. Most of that is the letters of the pages, which are an image of colour with a finer mask and are written as PNG with the pixels of the mask. Without the data (`-images meta`, the default) nothing is decoded.
- A scanned page stored in layers is one picture. A scanner that keeps files small stores a page as an image of the
  paper and, over it, its ink: images seen through a mask of one bit a pixel, or stencils painted in the colour of
  the ink. Such a page was given as its images, none of which is the page. It is now one image block: its ID is
  theirs joined by `+` (`obj-38+obj-39`), `"attrs": {"layers": "2"}` says how many they are (go-fast-core's
  `AttrLayers`), and with `ImagesData` its data is one picture of the page with as many pixels as the finest layer
  has: a JPEG, gray where every layer is, or a PNG of a few tones for a page in black and white. A page is taken for
  one by what it draws and by the dictionaries of its images, with nothing decoded (README, "The layers of a scanned
  page as one picture"). Where the data is asked for and a layer cannot be made as the page shows it, or the room for
  such pictures is used up, each image is given for itself as before; that room is apart from the room for
  pictures, so no image is without its data for it (SECURITY.md).
  - Measured against the code before it, with `-images data` at the default limits: of 175 scanned documents 41 have
    such pages, 7,903 of them. 4,845 are given as one picture (4,353 JPEG, 492 PNG), each of which opens at the size
    it states; the others are given as before, for the room (most in books whose JPEG 2000 layers are not decoded
    for the same reason). No image that had data is without it, and the text of all 41 is the same. Their output
    is 6,158 MB, from 15,547 MB, in 362 s, from 354 s. One book of 774 pages: 42 s of processor time from 72 s,
    878 MB of memory from 1,917 MB. One of 486 pages in black and white: 5.7 s from 2.9 s, 293 MB from 204 MB, with
    data of the same size. Of 1,089 other PDF files and 185 brochures none has such a page, and the output of the
    1,089 is the same.
- The colour that a page fills with is followed where it is written as gray, as red, green and blue or as four inks
  (`internal/extract`), for the stencils above.
- **Pictures are made faster where a document has many large ones: those made at the same time may take 1 GiB together,
  from 256 MiB.** The pictures of two pages scanned at a high resolution filled the 256 MiB, so that the other workers
  waited, however many there were. It concerns `ImagesData` only: without the data of images no picture is made. What is
  given is the same.
  - Measured with `-images data` at the default limits, four processors for each file: 41 scanned books whose pages are
    stored in layers took 359 s, from 481 s, the slowest 17.9 s, from 24.7 s; 185 brochures took 44 s, from 50 s. The cost
    is memory: the most that one of these files took is 1,820 MB, from 1,094 MB, and the most that one took beyond before
    is 920 MB. The output of all 226 is the same. Without the data of images, neither the time nor the memory of 1,130
    files changed.
- **The pictures of a book take less time where its pages are stored in layers, and more of its pages are one picture.**
  - The ink of such a page is drawn through its mask without a picture of the whole page being made of it first, and of the
    paper, which has fewer rows, each row is made once.
  - Decoding JPEG 2000 goes past the bands in which the file has nothing, as those of ink mostly are.
  - JPEGs are written by go-fast-core's `picture.WriteJPEG`, in less than half the time. The bytes of the pictures that are
    written as JPEG are others than before for it, and the same with every version of Go; without it the output of 1,315
    files is the same, byte for byte.
  - The room for making pictures is 16 times `MaxDecodedBytes`, from 8, and so is the room for pages in layers.
  - Measured with `-images data` at the default limits, four processors for each file, on 41 scanned books in layers: 7,185 of
    7,903 pages are one picture, from 4,845, and 1,417 images are left as JPEG 2000, from 5,136, in 299 s, from 375 s. The
    slowest book takes 21.2 s, from 18.9 s. With the room as it was, and without the pages of the next entry, it is 201 s. The output is 8.3 GB, from
    6.0 GB, for the pages it has more of as pictures.
  - New `TestSeenThrough`, `TestEmptyRows` and `TestEmptyBands`, which hold the short ways against the long ones.
- **A page is one picture also where one of its layers was given on a page before.** A mark that is on every page of a book,
  as a library's is, has its data once, on the first page that shows it alone, and no page after that one was put together
  with `ImagesData`, though the blocks said that it was without: 463 pages of two of the 41 books. It is read again for them.
  - New `TestLayersGivenBefore`; it failed before the change.
- A damaged JPEG 2000 image that has lost most of its tiles is decoded faster: a tile the file has nothing of is painted by its first
  row. 95 bytes that say they are 65,535 tiles took 0.6 s and take 0.1.

## v0.15.0 (2026-12-20)

- **Pins go-fast-core v0.12.1 (from v0.10.0)**: `gofastpdf` takes its shared flags for formatting and pictures (README; go-fast-core's README, Inline Markdown, Images and Commands).
  - **The JSON has schema version 0.5**: `id`, `width`, `height` and `data` of an image are those of the picture as the page shows it, as the entry on that says.
  - **Markdown has the formatting and the links of the document: `-spans` is on for it, and `-emphasis` with it.** `-emphasis=false` leaves out bold, italic and the like and keeps the links; `-spans=false` leaves out the links of text too, and gives the text as it was but for pictures and the end of a heading like `Code #`, now `Code \#`. No option brings back two things: the line of a picture with no address was `![](its ID)`, a link that led nowhere, and is `<!-- image -->` with the alternative text on the next line; and a link to a script (`javascript:`, `vbscript:`, `data:`), which `-spans` wrote, is its text alone. The Markdown a Go program gets has the formatting when it sets `Options.Spans`, and the escapes in any case; `RenderOptions.NoEmphasis` leaves both out.
  - The Markdown of the 1,089 development files is 9.6% smaller, for the lines of pictures; formatting, links and escapes make 0.6% of it. Writing it takes 1.7 seconds of processor time, where it took 2.0.
  - **`-images files` and `-images-dir` save pictures to files, which Markdown and JSON link to.** A picture has one file, named after its bytes; nothing in the folder is ever replaced or removed; a document whose picture cannot be saved fails and is not written.
  - New `TestPicturesAndFormatting` in the command.
- **go-fast-core v0.11.0: pictures go by the rules all the libraries share.** The eight positions, the colours of the inks of print, the header and the cost of a JPEG, the turning of the PNG and JPEG images of XPS pages, the room for pictures and the code `image.as_stored` are now go-fast-core's (package `picture`). They were copies here. Over 1,089 development files and 175 scanned documents no text, no picture and no ID differs.
  - The message of `image.as_stored` is the one the other libraries have: "the data of 2 images is not as the document shows them; of the first: …".
  - **One room for pictures over documents of every kind**: a PDF attached to a message or a Word file now shares the 8 times `MaxDecodedBytes` of that message or file for what is decoded for pictures, and its `MaxDecodedBytes` for the data handed on. It had 8 times what that document had left, and an eighth of what it used was taken from the text of the files after it.
  - A JPEG that is decoded counts for the bytes of its file too. A PNG image of an XPS page that the page turns counts for 1,024 bytes and its own bytes when it is opened, then for 8 times its bytes, its pixels, and 16 for each row and for each of the pixels along its longer side; it counted for 1,024, its pixels and 16 for each row before and after it is turned. In none of the files tried does a picture reach a limit by this.
  - A PNG image of an XPS page that the page turns keeps what the file says of its colours (`gAMA`, `iCCP` and so on), which was lost. One picture of the 11 XPS files tried has this.
  - The notice of Fogra's measurements is in the `NOTICE` of go-fast-core, where the table is now.
- **A picture that a page crops says so in `Image.Crop`** (`Options.Images` at `ImagesMeta` or `ImagesData`). A page often draws a picture whole and lets only a part show, through a clipping path (`W`, `W*`) or a form's `/BBox`, and nothing said what the page left out. The picture is still given whole, as it is stored, so no pixel is ever cut, and `Image.Crop` states what the page cuts off: `Left`, `Top`, `Right` and `Bottom`, each the part of the stored width or height, from 0 to 1, and `Width` and `Height` of the stored picture in pixels, so that a program can cut the part shown itself. The crop is the smallest rectangle along the rows and columns of the picture around what the box of the clip lets show; of a clip that is no rectangle the box around it counts. What else hides a part — the edge of the page, what is painted over it, its mask — is not stated, and a picture that tiles an area is not said to be cropped. `Image.Crop` is nil where the clip cuts nothing, and the ID, the size and the data are unchanged.
  - Of the 51,844 pictures that 1,066 development files give, 1,015 state a crop, in 52 files; 52 of them show less than half of the picture. The sides are those of the picture as it is stored, also where the page turns it: its `Image.Width` and `Image.Height` are then those of the picture turned, and `Crop.Width` and `Crop.Height` those of the picture stored.
  - New `TestCutOf`, `TestImageCrop`, `TestImageCropOnPage` and `TestImageCropJSON`.
- `ImageCrop` and `picture.Cut.Of` of go-fast-core v0.12.0 state a crop of this kind.
- **An object of more than 65,536 elements that an image names as its colour space, colour key, decode array or filters is not read.** It was parsed whole again for each image that named it: a file of 6 MB with 200 small images took 3.5 to 8.3 seconds to read, and takes 0.03 to 0.07 now. The first 65,536 elements are read once, and the image is read as if the entry were not there; the file says so with one `limit.exceeded` (`some objects of more than 65536 elements were named as the colour space, colour key, decode array or filters of an image, where only a small one has a meaning; they were not read (4 objects)`). New `TestResolveSmall` and `TestBigObjectNamedByImages`; they failed before the change.
- **JBIG2 images are given with their data, as PNG.** They were listed with their size and `image.unsupported_encoding`, so the pages of many scanned documents could not be handed to OCR. With `ImagesData` they are now decoded, as images, stencils and masks (also of JPEG images), and shown as the page shows them, like any other picture. With `ImagesMeta` their media type is now `image/png`, where it was empty. The decoder (`internal/jbig2`) is written from the standard, ITU-T T.88, and reads all of it but colours and the template with 12 movable pixels, with no new dependency.
  - **A scan in layers whose letters are a JBIG2 mask** has its data with that mask, and its pixels where they are finer. It was the coarse picture without its mask, with `image.as_stored`. This is so where the picture itself is samples or JPEG: those in JPEG 2000 (96 of 105 in a sample of the layers of scans) are given as before, without the mask and with `image.as_stored`.
  - Data that is damaged in part gives what could be read of it, and the page says so with `input.stream_damaged`. Data with no page or no region that can be read, data with colours or that template alone, and JBIG2 in an inline image, which PDF does not allow, have no data and `image.unsupported_encoding`, as before. A page of another size than the picture, data that goes on after what it codes, and data that ends more than 1,024 bits before it are said too. One file is known whose data is whole and has this warning, `bitmap-trailing-7fff-stripped-harder-refine.pdf`: the standard lets an encoder leave out bytes at the end without a bound, and that file, made to test this, leaves out 12 KB, which looks like damage.
  - The pictures count against the room that all pictures have (8 times `MaxDecodedBytes`), so they cost no page, and the memory that decoding one takes is held to `MaxStreamBytes`. A deadline ends it. See `SECURITY.md`.
  - Over 1,089 development files and 175 scanned documents, with the data of the images, before this change and after it: 106 files have pictures they had not (108 in 66 files, 5,257 in 40), 344 JPEG pictures of one scanned book in layers have their mask, and nothing else differs but the media types and the warnings: the text is the same, and no page and no picture is lost. The 11,944 JBIG2 images and masks of these files were compared with what Poppler and PDFium make of them: all are the pixels of one of them at least but two, which are damaged on purpose. Of the scans none has a warning of damage, of the 110 pictures in the development files three.
  - Time: 13 milliseconds a picture with the PNG made of it, over the scans. JBIG2 is decoded in the order of the pages, one picture at a time, beside the pages being read; only the PNG is made by several workers: 40 scans with 5,257 such pictures take 70 seconds with 1 worker and 42 with 4, and 131 and 147 MB of memory at most.
  - New `TestJBIG2Images`, `TestJBIG2Bitmaps` (57 files that are one picture, coded in as many ways), `TestJBIG2Damaged`, `TestJBIG2GlobalsShared`, `TestJBIG2SameForAnyWorkers`, `TestJBIG2Masks`, `TestJBIG2Regions`, and the tests and the fuzz target of `internal/jbig2`. `TestImagesNotDelivered` no longer has JBIG2 among what is not delivered.
- **The data of an image is the picture as the page shows it** (`Options.Images` at `ImagesData`, `--images data`). It
  was the picture as the file stores it: a scan that the file holds upside down and turns over on the page came out
  upside down, a JPEG in CMYK came out as a dark negative in other programs, and a JPEG lost its mask, so that what
  the page leaves out was black or showed what lies under it. Now the matrices that place the image and the page's
  `/Rotate` turn and mirror it, to the nearest of the eight positions that right angles and mirrors give; a JPEG's
  `Decode` array, colour space, `ColorTransform` and mask are followed. A JPEG that needs none of this is still the
  file's own bytes; any other is decoded and written again, as PNG with a mask and else as JPEG of quality 92, with
  the colour profile of the first where its colours are unchanged. The same is done for the PNG and JPEG images of XPS
  pages that are turned or mirrored.
  - **A mask finer than its image gives its pixels**: a scan in layers holds its letters in the mask of a coarse
    image, and came out as the coarse image alone, 2 by 2 pixels at worst. The data, with its width and height
    (`ImagesMeta` too), has the pixels of the mask, each in the colour of the image's pixel it lies in.
  - `Image.Width` and `Image.Height` are those of the picture as it is shown, with `ImagesMeta` too, and the media
    type of a JPEG with a mask is `image/png`. The box is unchanged.
  - **The ID of an image says its position** where that is not the one it is stored in: `obj-12-r90`, `-r180`, `-r270`
    (turned clockwise), `-m` (mirrored), `-m90`, `-m180`, `-m270`. An image drawn in two positions is two pictures,
    with two IDs, and each has its data once. `obj-12` is as before. The same holds in XPS: an image's ID is no longer
    always the name of a part, but that name and `-r90` and so on for one that is turned or mirrored.
  - New warning `image.as_stored`, a code shared with the other libraries: the data of an image is not as the page
    shows it, and why: a JPEG that cannot be decoded, a JPEG 2000 image that the page turns, masks or gives other
    colours, a mask that cannot be read (also of samples, which was silent before), a matte.
  - **Asking for the data of images costs no page**: what is decoded for them is counted apart from what the pages
    take, up to 8 times `MaxDecodedBytes`, also where a caller sets that. A scanned book ended, with its text, where
    its pictures had used up the limit. Past the new one a JPEG is given as the file holds it, and other images have
    no data. Each counts for 1,024 bytes at least. The data handed on is at most `MaxDecodedBytes` for all images
    together; past it, in page order, they have none. The pages say both (`limit.exceeded`).
  - New bounds on the JPEG that is decoded: 100 scans and 1 GiB of memory for one. Past them, or past what there is
    for all pictures, the file's JPEG is given, with `limit.exceeded`, and with the ID and the size of the image as it
    is stored.
  - The orientation that a JPEG's EXIF data states is set to upright in the data handed on: a PDF viewer does not
    follow it, and other programs would turn the picture.
  - **The pictures of a document are made several at a time** (`Options.Workers`, shared with the pages being read),
    and the document is the same for any number of workers. A report with 38,000 CMYK pictures, which v0.14.0 did not
    decode, takes 20 seconds with its data and 1 worker, where v0.14.0 takes 13, and 11 with 2 (9.5), 6.9 with 4 (8.6)
    and 4.5 with 12 (7.9): with one or two it is slower, for no more cores are used than there are workers. **The peak
    memory with data is higher**, for the pictures being made: the greatest scanned books tried take 700 to 930 MB
    with 4 workers, where they took 230 to 280, and the report 2.0 GB, where it took 1.7. No picture takes more than 1
    GiB, and those that wait 256 MiB together.
  - **CMYK is made the colours of print** in every picture: samples, tables of colours, inks and JPEG. It was made RGB
    by taking the inks from white, which made greens, blues and cyan far too bright, in maps and charts whose colours
    are read against a legend. Now the colours are between those measured of the solid inks (Fogra's FOGRA47L, offset
    printing). Beside what a viewer shows (poppler) the difference is 1.4 where it was 6.0 (CIEDE2000, the median of
    16 files that were not looked at when the formula was chosen; of one picture at worst 8.0, was 15.1). White, black
    and the grays of black alone stay neutral.
  - **Every filter of a stream counts against the limits**, with what it makes of its data, for pictures, the content
    of pages, fonts and attached files: only what the last one put out counted, so that a file of 12 KB whose streams
    decode to nothing at the end kept a reader busy for seconds. SECURITY.md lists what a file commands at each step
    from an image on a page to its data, and what bounds it.
- **A scanned page that already holds its text says so** (README, Scanned pages that hold their text). The text under a scan comes from
  the text recognition of another program and can be wrong, so by default the output has both, the text and the picture, as before.
  - New warning `part.image_text` (info), a code shared with the other libraries: pictures cover at least half of the page, and at least half of its characters have no
    ink, or 85% of them have no ink or were covered by a picture painted after them. Of a picture cropped to a rectangle, what shows counts; one cropped to another shape hides nothing. It gives the share of the page and the number of characters, with every `Options.Images`.
  - New `text_under` in the `attrs` of an image: how many such characters are in its box. A scan with none, or very few, still needs OCR.
  - New setting `Extractor.SkipScanImages`, `--skip-scan-images N` of the command, off by default: with `ImagesData`, the pictures on pages with this
    warning and at least N such characters have no data and are not decoded. They are still listed, with `no_data` in `attrs`. What is in the
    picture alone, such as a figure or a signature, is then not in the output. The command says on standard error how many pictures it held back.
  - The same for XPS pages, for text with no ink.
  - New bound: 16,777,216 comparisons of images with text on one page; past it the smallest images do not say what is under them (`limit.exceeded`).

## v0.14.0 (2026-12-16)

- **A small file can no longer take a large object's memory once for each worker.** An object that does not fit what is kept of the objects of a file was parsed by every page that names it, by all the pages read side by side at the same time: a file of 5 KB, 200 pages that name one table of 524,288 values, took 810 MiB with 4 workers and more than 2 GB with 8, at the default limits, also under a deadline. An object of more than 65,536 values is now parsed while no other such object is, and the last one is kept for the pages that need it next. That file takes 114 MiB with 1 worker, 115 with 4, 156 with 8 and 403 with 24, and with 4 workers 0.06 seconds in place of 2. The text is unchanged.
  - A page that waits to parse such an object stops when its context ends, and changes nothing for the next caller of the same `File`. `File.Close` lets go of the one that is kept.
  - What remains is the cost of one such object: about 2 GB for one of 8.4 million values, a file of 35 KB. `Limits.MaxDecodedBytes`, divided by 64 bytes, is the most values that an object has. See SECURITY.md, which said that this cost time only.
  - The price: a report of 423 MB with 68 such objects takes 1 to 3% longer.
  - New `TestBigObjectsAreParsedOneAtATime`, `TestEndedReaderOfBigObjects` and seven more.
- **What is kept of the objects of a hostile file is weighed whole.** `Extractor.ObjectCacheBytes` did not weigh
  the bytes of strings and names, nor values nested more than 64 deep. A file of 3.3 KB, 100 objects that lead to
  one string of 1 MiB, held 102 MiB for as long as it was open, and holds 1.1 MiB. An object of an object stream
  does not keep the decoded stream, and the objects that only a scan finds are kept within the same bound. The
  prefix of a page label is held to 1,024 bytes, as other names are. This costs 0.3 to 0.4 percent of the
  instructions over real files, and 4 to 16 percent for most long generated files whose objects are in object
  streams (19 at the most). A file whose objects only just fitted without their strings is now parsed again in
  part: one of 60 KB took 88 percent more, 4 milliseconds.
- **A deadline ends every reading.** The context is asked for each object of a PDF file that is looked up, also
  while the outline, the destinations, the form fields, the page labels, the attached files and the structure
  are read, and before an object stream is decoded again. Nothing of a reading that was ended is kept: the next
  one of the same `File` is whole. `SECURITY.md` names the costs that only a deadline ends.
- **What stands where the header of an object should be is read for 4 KiB at most.** Each entry of the
  cross-reference data that led into one long number, string, comment or run of white space read it to its end. An
  object whose header ends further on is found by scanning. The warning of objects found so (`input.repaired`)
  no longer says that the cross-reference data is wrong about them, but that they could not be read where it says.
- **A nil key in `Options.Keys` is skipped.** It panicked when the document was encrypted for a certificate;
  the other keys are now tried, and with none the error is `ErrKeyRequired`.
- **An object that is there and empty is said to be empty.** For a page whose `/Contents` names
  `9 0 obj endobj`, the warning said that the file does not have the object.
- **go-fast-core v0.10.0** (was v0.8.1). It brings the default limit on text that grows with the file, `Document.WriteJSON`, and the options named in the line on standard error, each with an entry of its own.
  - **An XPS document that was cut short can be read where it was refused**: core finds the members of a cut zip whose sizes follow their data in eight bytes each, as .NET writes them. Of the 11 development XPS files, each cut at seven places, 40 of the 77 pieces are read, where 33 were: one file (`tika-test_text.xps`) was refused wherever it was cut, and now gives its page with the same text as the whole file, with `input.repaired`.
  - Over 2,640 development files, JSON with spans and Markdown, with 1 and with 8 workers, no document differs from the main branch.
- **go-fast-core v0.8.0** (was v0.7.1). What the library reads is unchanged but for one severity and one count; what `Markdown()` writes follows go-fast-core's changes (its CHANGELOG, v0.8.0).
  - **An attached file that no child extractor reads is said with a warning, not information**: `child.not_extracted` on a child for which no `Options.Child` was given has severity `warning` (go-fast-core: content left out is never information). `TestAttachments` expected `info` and expects `warning`.
  - **Markdown**: a footnote is a paragraph that begins with its escaped mark, `\[^1]: text`, where it was a footnote definition, `[^1]: text`, which renderers drop when nothing refers to it; a line that begins with `<` and could start an HTML block, or with a `[` that could start a link definition, has it escaped; each list item is an item of its own, under the nearest item before it at a lower level and at the column of that item's text, and a marker Markdown reads as none (`a)`, `(1)`, `2.3.1`) begins the text of a bullet item, `- 2.3.1 text`. `TestParagraphAcrossPagesPastFootnote` expects the new form of the footnote. JSON and text are not changed by these.
  - **XPS: the elements inside what the reader passes over are no longer counted as nested too deep.** A page nested past the XML scanner's 512 levels says how many elements were read without their end tags matched (`limit.exceeded`); the count included the elements inside the resources of a canvas past the bound, which the reader does not read (what `Skip` passes over is counted nowhere). `TestXPSDepth` expected 97 and 99,497 for 600 and 100,000 canvases and expects 95 and 99,495: the two resource dictionaries are not counted.
  - go-fast-core's other changes (`numbering` in French, `blocktext.Lines` with `KeepEnds`, `numfmt`, `clean.Label`, the other fixes of `xmlscan`, `ziprecover`, `opc.Package.HasContentType`, a hidden part's reason, `Document.Remarks`) are in code the library does not use, or change nothing it wrote for any file measured below: it writes no list label of its own making (a label is the text the file draws or tags), and uses none of `numbering`, `blocktext`, `numfmt` and `clean`.
  - Over the public corpus (1,089 tune and 561 held-out files) and the PDF and XPS files of the shared corpus (15 development, 3 held-out), none missing, the command at the main branch against this pin, by hash: JSON differs in 15 development files and 7 held-out, all PDF; in the development files only by the severity of `child.not_extracted` (29 warnings). Markdown differs in 83 development files (82 PDF, 1 XPS) and 40 held-out (all PDF); in the development files: footnotes written as paragraphs in 33 files (523 places), a `<` at the start of a line escaped in 13 (1,475), a `[` in 4 (13), a list item's marker kept as text in 59 (434), list items moved to the column of their parent's text or set apart by a blank line in 23 (88); nothing else. The same files differ with `-images none`. No exit status and no message on standard error changes.
- **XPS: with no image blocks (`ImagesNone`, `--images none`), what the file says an image shows is kept as a note where the image stands** (go-fast-core's README, "The model", `note` types, and `Options`: an image's alternative text is kept with `ImagesNone`). An image of an XPS page has its `AutomationProperties.HelpText`, or where there is none its `AutomationProperties.Name`, as the text of its block; with `ImagesNone` there was no block and the text was lost. It is now a `note` of type `attribute`, with the name of the attribute that says it in `attribute` (`AutomationProperties.HelpText` or `AutomationProperties.Name`), at the image's place (`Loc.BBox`), once for each image that says it; an image that says nothing gives no block, and a page with nothing but such notes is not said to hold images and no text (`part.image_only`). With image blocks nothing changes. A PDF's figures are kept so already (`Alt`); README and the package documentation now also say that an image of no figure, or of a figure with no alternative text, gives no block.
  - New `TestXPSImageTextWithoutImages` (fails before the change); `TestXPSImages` expected no block for its described image with `ImagesNone` and expects the note. New `TestFigureDescriptionWithoutImages` for PDF (the note at the image's place; no block for an image outside the structure tree or of a figure with no `/Alt`, an empty one or one of white space): a guard, it passes before the change. The fuzz targets `FuzzXPSPage` and `FuzzXPSDictionary` now also read each document with no image blocks and check that each page has as many such notes as it has image blocks with text.
  - Over the same 1,104 development and 564 held-out files, the pin against this change, by hash: with image blocks no file differs, in JSON or Markdown. With `-images none`, one development file differs in JSON and Markdown, an XPS document that gains the one note of its one described image (of 2 images), and no held-out file; no PDF file differs, and no exit status or message.
- **XPS: whether the package holds story fragments is asked once for the document, not for every page.** Each page asked the package whether any of its parts is story fragments by the table of content types (`opc.Package.HasContentType`), and the answer looks through the package: the time to read a document grew with the square of its pages. go-fast-core v0.8.0 made the answer exact, by every part the package holds, which made it dearer: a synthetic document of 16,000 pages (17 MB) took 3.6 s of processor time with go-fast-core v0.7.1, 7.8 s with v0.8.0 as it was asked, and takes 1.2 s now; one of 4,000 pages 0.46 s, 0.74 s and 0.31 s; one of 1,000 pages 0.08 s, 0.11 s and 0.08 s (one worker; what is written is the same). `BenchmarkExtractXPS` of 100 pages and one worker, in instructions for a run, least of 4: 142.4 million before the pin, 147.0 million with it (+3.2 percent), 139.6 million with this change (-2.0 percent); `BenchmarkExtract` (PDF) is within 0.1 percent of what it was at 10, 100 and 1,000 pages.
  - New `TestMarksOfNoFragmentsNotByPackageSize` (internal/xps): 2,000 pages asked take the same time in a package of 16 more parts and in one of 4,096; before the change, 0.9 ms and 156 ms.
- **go-fast-core v0.8.1** (was v0.8.0). Nothing the library writes changes. go-fast-core v0.8.1 changes its documentation, makes `xmlscan` cheaper where v0.8.0 had made it dearer, with every token and every count the same, and adds a package `langid` the library does not use (its CHANGELOG, v0.8.1). The library reads XML with `xmlscan` in every XML part of an XPS or OpenXPS document, and in the XMP metadata and the data of an XFA form of a PDF file.
  - Over the public corpus (1,089 tune and 561 held-out files) and the PDF and XPS files of the shared corpus (15 development, 3 held-out), none missing, the command at the main branch against this pin, in JSON and in Markdown: no file differs, by the hash and length of what is written, the exit status and the hash of the messages on standard error.
  - Instructions for a run, one worker, one run on each side: `BenchmarkExtractXPS` of 10 pages 14,258,413 before and 14,242,358 with the pin (-0.11 percent), of 100 pages 139,164,371 and 138,910,362 (-0.18 percent); `BenchmarkExtract` (PDF) of 10 pages 4,902,403 and 4,897,705 (-0.10 percent), of 100 pages 47,736,498 and 47,662,564 (-0.15 percent), of 1,000 pages 474,808,652 and 475,226,776 (+0.09 percent). The two benchmarks move by as much as each other, so no gain is claimed for XPS from one run.
  - No test changes.
- **The tables that a file declares on one page are bounded together, by the limit on text.** Each had a bound, and they were counted against `MaxTextBytes` only when all of a page were made: 64 tables of one cell over 500 rows and 500 columns, a file of 22 KB, took more than 300 MiB whatever the limit, and more tables more. They are now made until they alone pass the limit, where the page is cut as before: the document, its end and its warnings are the same at every limit. 400 such tables take 33 MiB under a limit of 16 MiB. `SECURITY.md` says what a page can take. New `TestTextLimitAtDeclaredTables`, `TestFillStopsAtTheLimitOnText` and `TestMemoryOfDeclaredTables`.
- **The default of `Limits.MaxDecodedBytes` grows with the size of the file: 1 GiB and 8 times its bytes.** It was 1 GiB for a file of any size, and the pictures of a large report used it up: with `ImagesData`, a report of 423 MB and 2,410 pages ended at page 896, with 37% of its text. Every page is now read with the same text as without pictures, and each of its 40,909 pictures with its data. (One page draws more than the 10,000 forms that a page may; 1,359 of them are not read, as before, and `limit.exceeded` says so.) A value that is set is used exactly as given, and -1 is no limit, as before. An attached document has the default of its own size, and no more than the document it is attached to has left. A hostile file may have more decoded too: 1.87 GB for one of 100 MB, see SECURITY.md.
  - New `TestDecodeLimitGrowsWithTheFile`.
- **A row of fax data has a bound on its runs of no pixels.** Such runs take a row no further, and each was kept: a file of 4 KB took 33 MiB of memory for a picture of 8 by 8 pixels. A row with more than two changes of colour for each of its pixels (and four more) is now damaged.
  - New `TestRunsOfNoPixels`.
- **A test of time no longer fails on a clock that counts in coarse steps.** `TestMarksOfNoFragmentsNotByPackageSize` (internal/xps) compared two times of about a millisecond with a margin of one millisecond; on Windows, where the clock may count in steps of up to about 16 ms, the small package measured 0s and the large one 1.056ms, and the test failed once in CI though the code was right. It now asks 50,000 pages instead of 2,000 and allows 40 ms: about 4 ms for either package here, and 26 ms against 4.2 s with the fix of the code taken out, so it still fails without it. No change to the library.
- **Security: an ASCIIHexDecode stream cut at a limit gives only the bytes it decoded.** In every release from v0.2.0 to v0.13.0, a crafted PDF could make text of a document read earlier in the same process appear in its own output, with the default limits; an ordinary file could lose an image or an attached file to an internal error. Upgrade if one process reads documents of more than one owner, or reads files it does not trust.
  - The cause: the filter's limit was applied to the length of the source (two digits a byte), and the result was then given the limit's length whatever had been decoded. Data with white space among its digits (a hex dump, or lines of digits) is longer than twice what it decodes to: fewer bytes than the limit were decoded, and the bytes after them were whatever the buffer held, or the length was more than the buffer had. The limit is now on the bytes decoded, the result is as long as what was decoded and no longer, and data that decodes to no more than the limit is read whole, however much white space it has.
  - What could be disclosed: content streams of pages and of forms are decoded into buffers that are kept for the next page and for the next document the process reads, by any `Extractor` and on any goroutine. A page whose content was such a stream had, after its own bytes, the content of a stream read before it, and what that content shows as text came out as text of the page: of another page of the same document, or of the document read before. A limit set by the caller (`Extractor.MaxStreamBytes`, `Options.Limits.MaxDecodedBytes`) made it easy to reach; a file of 1 MB reaches it with the default limits, by using up the page's 512 MiB of decoded bytes before the stream. The `limit.exceeded` warning of such a page also counted bytes that had not been read.
  - What could not: attached files, images, metadata, fonts and object streams are decoded into buffers of their own. There the fault was an internal error (`child.failed`, `part.failed`) or bytes of zero, and nothing of another stream. No file was written to, and nothing was read from outside the process's own decoded content.
  - Ordinary files: an indexed image whose colour table is an ASCIIHexDecode stream written as a hex dump (`RR GG BB` for each colour) lost its data to an internal error with `Options.Images` set to `ImagesData`, and is now read; a sampled function whose samples are hex with line breaks had its last samples read as 0, and now has them all. A stream whose digits are odd in number and decode to exactly one byte more than the limit was read one byte past it, and is now cut.
  - No real file is known to do this. Of the 1,104 development files of the corpus (1,089 PDF of the public corpus, and the 4 PDF and 11 XPS of the shared one), 25 name the filter and 23 have a stream of it that is decoded: none reaches a limit, and none has white space enough to matter. The command at the main branch against this change, over those and the 564 held-out files, none missing, in JSON, JSON with `-images data` and Markdown, by hash of the output, the exit status and the messages: no file differs.
  - Defence in depth: the content of a page or a form is now read through a slice that ends where the decoded bytes end, so that an index past them fails as one past the end of any slice does, and cannot reach what the buffer held before. It costs nothing that can be measured (`BenchmarkExtract`, 100 pages, 1 worker, instructions per run in three runs of each: 48,180,605 to 48,286,442 before, 48,233,286 to 48,327,500 after; allocations 2,009 to 2,010 and 2,008 to 2,011). The buffers are not cleared between documents: nothing else gives a slice of one a length that was not written (each place that sets a length after decoding or copying was read again: the other four filters and the predictors shorten only, go-fast-core's decompressor returns what it wrote).
  - New `TestASCIIHexLimit` and `TestASCIIHexStreamCutAtItsLimit` (the decoder, with white space after every 1, 2, 16 and 32 digits, limits below, at and above the decoded size, `>`, an odd number of digits, a limit of 0), `TestHexAttachmentWithSpaces`, `TestHexCutKeepsNothingOfThePageBefore`, `TestHexCutKeepsNothingOfAnotherDocument` (a new `Extractor`, both limits, 1 worker and the default), `TestHexCutKeepsNothingOfAnotherDocumentConcurrent`, `TestHexCutAtTheDefaultLimits`, `TestIndexedImageTableAsHexDump`, `TestSampledInHexWithWhiteSpace` and `TestContentIsReadWithNoRoomPastIt`: all fail without the change. The tests build their files; none is published. `FuzzFilters` now also decodes with lower limits into a buffer that holds other bytes, and compares ASCIIHexDecode with `encoding/hex`.
- **An image that the file itself declares not shown, or painted with no ink, has the reason text in the same state has** (`Block.Display`; README, "What the file declares"). Text in optional content that is off was `hidden` and text painted with an opacity of 0 `no_ink`, and an image block in the same state had no reason; with no image blocks (`ImagesNone`) the note that keeps what the file says the image shows had none either. An image now has its reasons by the switches that give text its own, read by the same code (the interpreter's count of content that is off, and the opacity of the graphics state):
  - PDF, `hidden`: an image drawn in optional content that is off (a marked sequence, a form, the forms a form draws), in the appearance of an annotation with the Hidden or NoView flag or in optional content that is off, and an image XObject whose own `/OC` is off. PDF, `no_ink`: an image painted with an opacity of 0 (`/ca`, the fill's, by the graphics state or the transparency group); `/CA` and the text render mode say nothing of an image. An inline image and an image mask are images here. An image of a tiling pattern's cell, which is one block for all the areas the pattern fills, has a reason only when it holds for every one of them or is said in the cell itself.
  - XPS, `no_ink`: an image whose path, a canvas around it, the path whose visual brush holds it or its own brush has an opacity of 0, as for text. XPS has no other switch that says an element is not shown.
  - With `ImagesNone` the note (`Alt`, `AutomationProperties.HelpText`, `AutomationProperties.Name`) has the reasons of the image block, as it is that block made a note.
  - Nothing is judged: not what covers or clips an image, its mask or soft mask, its samples, its size or where it is. Markdown and text are as they were unless the caller leaves out what has a reason (`RenderOptions.ExcludeDisplay`, `-exclude-display`), which now leaves out these images as it leaves out such text.
  - New `TestImageDisplay` (38 pages: 23 with a declared state, which all failed before, and 15 with no reason: 3 of a pattern's image that is shown in one of the areas it fills, 12 of which the file declares nothing), `TestImageDisplayOnDescription` (the `/Alt` note with `ImagesNone`; 2 of 3 failed before) and `TestXPSImageDisplay` (the image block and its note; 4 of 8 failed before).
  - Over the public corpus (1,089 tune and 561 held-out files) and the PDF and XPS files of the shared corpus (15 development, 3 held-out), none missing, the command at the main branch against this change, by hash: JSON differs in 1 development file and 1 held-out file, both PDF; Markdown in none, with `-images none` in none; no exit status or message changes. The development file (pdf.js's `issue269_2.pdf`, a drawing in layers) gains `hidden` on 352 of its 384 image blocks, on the page where 67 of its text blocks are `hidden`, and nothing else changes in it. Image blocks with a reason: 352 of 57,809 in the development files (none before), 2 of 53,239 in the held-out files, all `hidden`; none is `no_ink`. Of the notes of alternative text with `-images none` (40 development, 9 held-out) none has a reason. `BenchmarkExtract`, `BenchmarkExtractXPS` and `BenchmarkExtractFiles`, one worker, in instructions for a run, least of 4: within 0.25 percent of the main branch (from -0.09 to +0.23 percent); `BenchmarkExtractImages` -0.84 percent.
- **A page of images alone has `part.image_only` whether its images are described or not, with image blocks and without them.** What the file says an image shows (a figure's `/Alt` in a tagged PDF, `AutomationProperties.HelpText` or `AutomationProperties.Name` in an XPS document) is the image's, not text of the page (go-fast-core's README, `part.image_only`). With image blocks such a page had the warning; with none (`ImagesNone`, `--images none`), where the description stands as a note of type `attribute`, it had neither `part.image_only` nor `part.no_text`. It now has `part.image_only` with every `Options.Images`.
  - What makes a page one of images alone is otherwise as it was, and is now written in the README ("No OCR") and in doc.go: at least one image is drawn on it, nothing drawn on it gives a text block (text of spaces alone gives none; text with a display reason gives one), and no annotation or field of it gives a block; a page that failed, or a PDF page that a limit on decoded bytes left partly unread, has neither warning. For an XPS page the notes of its signature definitions stand for the blocks of annotations and fields.
  - Notes of type `attribute` other than an image's description (an annotation's `Contents`, a field's `TU`, what a signature says of itself) are at an annotation, and already had `hidden` where the annotation's flags say Hidden or NoView or it is in optional content that is off: no change, and `TestAttributeNoteDisplay` now says so (it passed before).
  - New `TestImageOnlyWithDescription` (6 pages in the three image modes, for 1 and 4 workers; 3 failed before) and `TestXPSImageOnlyWithDescription` (6 pages; 2 failed before); `TestFigureDescriptionOnce` and `TestXPSImageTextWithoutImages` expected no warning with `ImagesNone` and now expect it (both fail without the change), and the test contract every extraction is held to no longer counts an image's description as text of the page.
  - Over the public corpus (1,089 tune and 561 held-out files) and the PDF and XPS files of the shared corpus (15 development, 3 held-out), none missing, the command at the main branch against this change, by hash: JSON with `-images none` differs in 2 development files (pdfium's `marked_content_id.pdf` and `tagged_alt_text.pdf`: one page each, whose only block is the `Alt` note, gains `part.image_only`, and nothing else changes) and in no held-out file; JSON with image blocks, and Markdown with and without `-images none`, differ in no file; no exit status or message changes. Pages with `part.image_only`: 180 in the development files and 93 in the held-out files, with image blocks (as before) and now also with `-images none` (178 and 93 before), the same pages in every file.
- **A long scan in black and white is read whole with the data of its pictures.** With `ImagesData` each pixel of such a picture took a byte of `Limits.MaxDecodedBytes`, eight times what its samples hold, though no pixels are made of them: a page of 300 dpi took about 9 MB, and a fax scan of 135 pages, 7.5 MB as a file, ended at page 124, with the data of 108 of its pictures. A picture now takes its samples, each row rounded up to a byte, and the pixels that are made of them, if any: about 1 MB for such a page. The same goes for stencils, for gray of up to 4 bits, and for tables of colours of up to 8 bits a pixel. The text and the pictures themselves are unchanged.
  - The 64 MiB that one picture may take are counted the same way, so a large black-and-white plan that was left without its data has it: one picture more in one of 2,640 development files.
  - A table of colours or an ink of 16 bits is now checked against what is left of the limit at the four bytes a pixel it takes; it was checked at one.
  - The other side: the same limit allows a hostile file more of these pictures. The dearest tried, CCITT fax 8 pixels wide that changes colour at every pixel, takes 33 seconds of processor time for 1 GiB, where it took 7; memory stays below 50 MB for it. Pictures that do not get smaller as PNG are held as they are: 8 pixels wide, 1 bit, filled with noise, they hold 82 MB under a limit of 64 MiB. See SECURITY.md.
  - New `TestWhatAnImageTakes` and `TestLongScanWithinTheLimit`.
- **The pixels of a JPEG mask count towards the limit on decoded bytes before they are decoded.** Where the data was damaged nothing was counted, so a file of 5 KB with 20 pictures that share one such mask of 4000 by 4000 pixels took 156 MiB of memory under a limit of 32 MiB. A progressive JPEG counts as five bytes a pixel while it is decoded, for its decoder holds four beside the pixel, and as one after. So at the default limits a picture whose progressive JPEG mask has more than 13.4 million pixels, which was given, is now left without its data (`limit.exceeded`). A picture with a mask of its own size is given up to the same size as before: about 3,090 pixels a side in gray and 2,720 in colour.
  - New `TestDamagedJPEGMaskCounts`, `TestProgressiveJPEGMaskCounts` and `TestPicturesWithProgressiveMask`.
- **A picture whose JPEG soft mask has a width that is not a multiple of 8 is given with its mask.** The decoder fills the rows up to whole blocks of 8 pixels; such a mask was not read, and the picture was given opaque, without a warning, with what the mask leaves out showing. v0.13.0 does the same. Three of the 2,640 development files have such a picture. One that is too large to be read with its mask under the limit for one picture (from about 3,090 pixels a side in gray and 2,720 in colour, at the default limits) is now left without its data, and the document says so (`limit.exceeded`), as one with a mask of another width was; it was given without its mask.
  - New `TestJPEGMaskOfAnyWidth`.
- **A page cut at the limit on decoded bytes names the field that raises it.** Its `limit.exceeded` said "its limit on decoded bytes" and named none, so `gofastpdf` did not say that `-max-decoded-bytes` reads more of the file. `Limits.MaxDecodedBytes` is named now where it set the limit that was reached, and not where the page reached the 512 MiB that a page has at most, which no option raises.
  - New `TestLimitNamesItsField`; `TestDecodeCutKeepsTheTextBefore` also checks the remark.
- **`gofastpdf --max-decoded-bytes` and `--max-text-bytes`** set `Limits.MaxDecodedBytes` and `Limits.MaxTextBytes`, as in the other go-fast commands (`0`: the default, `-1`: no limit). The command had no way to raise either, so a document cut by one could be read whole only through the library.
  - New `TestLimitFlags`; it failed before the change.
- **A deadline ends a page while its links are compared with its words and its pictures, and cells with links take little memory.** With `Options.Spans`, every cell and every link that lies over it were kept, 16 bytes for each pair: a file of 1 KB with 2,880 of each took 288 MiB, and takes 5. The context was not looked at in these loops, nor, also without `Spans`, in the one over the pictures of a page: a file of 1.6 KB with 8,000 pictures and as many links was given up 7.1 seconds after its start with a limit of 1 second, and now after 1.0. v0.13.0 has the same loops. Which link a cell, a word or a picture gets is unchanged.
  - A page that is ended there is thrown away. Without a deadline the time is as it was, words times links: see SECURITY.md.
  - New `TestCellLinksAsFromAllPairs`, `TestLinksOfAPageCalledOff` and `TestPageCalledOffInItsLayout`.
- **A number or a letter at the start of a line is the marker of a list item only in a list.** Every line that starts with one was an item: a telephone number under an address ("(515) 281-8373" was an item with the marker "(515)", `- (515) 281-8373` in Markdown), and a line of prose that breaks before the number of a page ("Id. at", "72. Vasapolli also expressed"), before "v." ("See Foley", "v. City of Lowell") or inside an enumeration that runs on in the text. The sentence was then cut in two blocks. A marker that counts ("3.", "3)", "(3)", "(a)", "iv.") is now one when the page has the next or the one before it, in the same form, at the start of another line. By itself it is one only before a letter, and only where it is the first of a list after a line that ends a sentence, or where its line would start a paragraph without it; else the line runs on from the line above. Bullets, dashes, numbers of several levels ("4.2.1") and the items of a tagged PDF's structure tree are read as before.
  - Of the 1,400 items and numbered headings with such a marker in the 1,104 development files, 139 in 43 files were neither; 16 in 12 files are left. 14 items in 7 files are missed that were found: an item alone on its page, set like the text above it, or before something other than a letter ("55. \_\_\_\_ is one of"). Their text is kept, with the marker in it.
  - New `TestMarkerOnlyInAList`, whose first three cases failed before, and `TestMarkers`. In `TestListItems` the item "(3)", which nothing on its page counted on from, has a "(4)" after it.
- **A picture whose mask does not fit the limit on decoded bytes is left without its data**, with `limit.exceeded`. Counting a picture by its samples left room for pictures that were stopped before, and where no room was left for the mask the picture was given without it, showing what the file leaves out. No release had this.
  - New `TestMaskOverTheLimit`, for a soft mask, a mask of 1 bit and a colour left out.
- **U+0085 on a page is U+FFFD**, as the other characters from U+0080 to U+009F are, and is counted with them in `text.unmapped_glyphs`. It became a space, so that what the page draws there left no trace: in one of 2,640 development files, 35 boxes in front of the items of lists. Where a page has one of these characters, its number is that of a glyph and not of a character, in every development file that has one; the README says so under "Limitations". The strings outside the content of the pages are read as before.
- **A tagged file whose parent tree has very long leaves is read several times faster.** The parent tree says which structure elements the content of each page belongs to. Some producers write the array of each page in the tree's leaves themselves, with tens of thousands of values; such a leaf, parsed, is more than is kept of objects, and it was parsed again for each page in it and for each page after it, whose lookup passes it. Such a leaf is now kept without those arrays, and a page parses its own array alone. That is done for a leaf of 4,096 values or more, at least 16 times as many as its list has without the arrays in it, in which nothing is wrong and which holds no dictionaries or strings, while there is room for it in what is kept for good (four times `ObjectCacheBytes`). Any other leaf is read as before. For a leaf in an object stream, the arrays are kept as they are written as well, in half of that room at most, so that the stream is not decoded again for each page. What is read is the same.
  - A report of 2,409 pages (423 MB) whose tree has 90 such leaves, 22 million values in all, is read 6 to 7.5 times faster with one worker (6.7 s where it took 47), and in 2.8 s with 24 where it took 15.5; the most memory it takes with 24 goes from 5.0 to 2.8 GB. 200 other files take the same instructions (+0.08%).
  - New `TestNumberTreeAsReadWhole` (trees as they should be and damaged, against a lookup that reads every node whole), `TestLongLeafIsParsedOnce`, `TestPackedLeafAndItsStream` (how often the stream is decoded, against reading the leaf whole) and `TestParentTreeOfLongLeaves`.
- **A failed read reports its cause and `ErrMalformed`.** When the input cannot be read (a disk or a connection that fails), `errors.Is` finds both `gofastcore.ErrMalformed` and the reader's own error in the error `Extract` returns, as in the other go-fast libraries; it found the reader's only. When the context is done, the error is the context's.
  - New `TestReadError`; it failed before the change.
- **The line on standard error for a document that was cut says so in plain words, and names the option that raises the limit** (go-fast-core's `Document.Remarks`): `warnings: limit.exceeded; part of the file was cut or left out at a limit: raise -max-text-bytes to read more of it`. It was `warnings: limit.exceeded`. A limit no option sets is not followed by one.
  - `TestLimitFlags` asks for the option; it failed before the change.
- **Each glyph of a TrueType program is hashed once.** A glyph with no character of its own is known by the hash of its outline, and the hash of a glyph made of others hashed each part again, and their parts, to eight levels, keeping nothing: a program of ten glyphs in which each has eight parts read 21,913,098 glyphs to hash its ten (a file of 1,278 bytes took a second), and one of 1,009 glyphs that share their parts read 9,845,917. The hash of a glyph and the levels nested in it are now kept by glyph, so hashing every glyph of a program reads each glyph once at most. The hashes are what they were: a glyph nested past eight levels, among its own parts, or with a part that cannot be read still has none.
  - New `TestCompositeGlyphsAreHashedOnce`, by the count of glyphs read, and `TestGlyphHashesAreWhatTheyWere`, which keeps the old hashing and compares it over 400 random programs asked in three orders. No file of the public corpus changes.
- **A code in a CMap range that lies around others is found without a walk through them, and a long string of a composite font can be called off.** A range inside another was linked to the range around it, and a code was looked for through those links: a code of the outermost of 262,144 ranges that each lie inside the one before took 262,144 steps, for every code shown (0.37 ms a code, 30 s for 80,000 codes), and one string is one operator, which a deadline did not end. When a range begins inside an earlier one, the CMap now has a tree over its entries by which the range of a code is found in as many steps as the tree is high (31 nodes of it looked at for the outermost of 30,000 such ranges, where the walk went through 30,000 entries); a CMap with no range inside another, which nearly all are, has none and is looked up as before. The entry found is the one the walk found, for ranges that overlap, repeat or lie inside each other to any depth. `Options.Stop` (a context's deadline) is now looked at every 8,192 bytes of a string of a composite font, and every 4,096 codes where a string's codes are gone through one by one; the page is then abandoned as any page called off is. It was looked at every 1,024 operators only.
  - New `TestRangesInsideOthersAreFoundAsBefore` (the old lookup kept and compared over 600 random CMaps; `FuzzCMap` compares the two as well), `TestCodeInTheOutermostRangeIsFoundWithoutAWalk`, `TestShowingAStringOfManyCodesCanBeCalledOff`, `TestOneStringOfManyCodesIsCalledOff` and `TestAppendUntilIsAppend`. No file of the public corpus changes.
- **A ToUnicode stream that is not read whole is said, naming the font.** The error of decoding a font's ToUnicode stream was dropped: a stream that could not be decoded was passed over, one damaged or cut at the limit on one stream was read as far as it went as if it were whole, and one that decodes and holds no CMap (compressed data with no filter named, say) was passed over too, so text came out by the font's encoding, or part by the CMap and part without it, and the document said nothing. The text is what it was; the document now says so, naming the font by its object number: `limit.exceeded` (error) for a stream cut at the limit, with the limit and the bytes read, and `input.stream_damaged` (warning) for one that is damaged, cannot be decoded, or holds no CMap. A CMap that maps nothing is a CMap and says nothing.
  - Of the 1,104 files for development of the public and shared corpus, 4 gain the warning (2 damaged streams, 2 streams that hold no CMap) and nothing else changes in them; of the 564 held out, 1. No text changes, and no Markdown.
  - New `TestToUnicodeStreamNotReadWholeIsSaid`, 13 cases.
- **A Type 1 encoding written `dup 65/eacute put`, with no space before the name, is read.** The encoding built into a Type 1 program was read from tokens split at white space, so such an entry was not seen and the font's text came out by StandardEncoding ("AB" where the program says "éfi"). A name begins at its slash wherever it stands. No file of the public corpus changes: its one font that writes this form names a base encoding, and the program's encoding is not asked then.
  - New `TestType1EncodingWithNoSpaceBeforeTheName`.
- **XPS: a package is read when its relationships do not lead into it.** A package whose `_rels/.rels` names no fixed representation was no XPS document at all, and was read as a PDF file: a zip archive was told "startxref not found". Writers often store that part last, so that is what an archive cut near its end was told, with its documents and pages whole; and relationships that break off were an error whatever they named before the damage. The part that lists the documents is now found without them: the first part the table of content types declares a FixedDocumentSequence, else the first named `.fdseq`, else the FixedDocument parts of the archive are the documents. The document says which, and why, with `input.repaired`, and that the core properties, which only the relationships name, are not read; the format is then OpenXPS when the first list read declares that namespace. Relationships that break off after they name the part are read up to the damage (`input.stream_damaged`).
  - **A zip archive that holds no XPS document and is no PDF file is refused as that**, with `ErrUnsupported`, as go-fast-ooxml refuses a zip archive that is no Office document, or with `ErrMalformed` when the archive is cut short. It was `ErrMalformed` with the message of a PDF file ("startxref not found"). A PDF file stored in or before a zip archive is still read as a PDF file. `TestXPSFormats` expected `ErrMalformed` for a zip archive of another kind and expects `ErrUnsupported`.
  - Of 40 cuts of the 8 public XPS files (at 30, 50, 70, 90 and 97 percent), 16 were read and 23 are: the 7 more are every cut that leaves a FixedDocument and a page whole and was refused for its relationships. 5 cuts of one file are still refused though its document and page are whole: go-fast-core's recovery of a cut archive loses the members after a stored member with a zip64 data descriptor, which is fixed in go-fast-core and reaches this library with its next version. No whole file of the public corpus changes.
  - New `TestXPSPackageRelationshipsDoNotLeadIn` (9 packages) and `TestZipThatHoldsNoXPSDocument`.
- **XPS: the cells of a page's story fragments are placed in one pass, and reading the fragments can be called off.** The cells of the tables that the fragments declare were placed in their grids table by table, each table going through the cells of all of them: 10,000 empty tables beside one of 4,096 cells looked at 40,960,000 cells (160,000 tables and 65,536 cells, a file of 12,988 bytes: 3.95 s), and `Options.Stop` was not looked at while the fragments were read. The cells of a table stand together and the tables in their order, so each cell is now looked at once (4,096), and is placed where it was. `Options.Stop` is looked at every 1,024 tokens of the fragments.
  - New `TestCellsOfFragmentsArePlacedInOnePass` (the old placing kept and compared over 300 random sets of tables) and `TestStoryFragmentsAreCalledOff`. No file of the public corpus changes.
- **XPS: the document type declarations of a part are counted, not kept.** Each declaration with an internal subset passed over in a part was kept as a place, in a list on the page and then in a set on the document, with no bound: a declaration of 16 bytes cost 854 bytes of allocation in a page and 488 in a FixedDocument part (17.1 MB and 9.8 MB for 20,000), and a file of 8,516 bytes with 200,000 reached 75.7 MiB of heap. Only their count is used, in the document's `input.repaired`. A part now has one count, however many declarations it holds: 20,000 allocate 66,176 bytes against 64,240 for the same part without them. A part read more than once, by one page or by several that share it, still counts once.
  - New `TestXPSDoctypesAreCountedByPart`, by bytes allocated, `TestXPSDoctypesOfASharedPartCountOnce` and `TestDoctypesCountAPartOnce`. No file of the public corpus changes.
- **XPS: a package with an encrypted zip member is unsupported, not malformed.** An encrypted member that the document is not read without (the table of content types, the relationships of the package, the list of documents, a list of pages) gave `ErrMalformed`. The archive is whole, and it is zip encryption that is not read: the error is `ErrUnsupported`, as go-fast-ooxml gives for an Office package with such a member. A page that is an encrypted member is still a part with `part.failed`, whose message now says "unsupported input"; the other pages are read.
  - New `TestXPSEncryptedZipMember`. No file of the public corpus changes.
- **XPS: when a document was last printed, and its identifier, are in the metadata.** The core properties `cp:lastPrinted` and `dc:identifier` were dropped. They are in `Metadata.Extra["printed"]` and `Metadata.Extra["identifier"]`, the keys go-fast-ooxml keeps an Office document's under: the date as the file writes it, and one that is not a date that can be read as written too, with the `input.repaired` (info) the other dates of the core properties get. `cp:version` is not read, as in go-fast-ooxml.
  - New `TestXPSLastPrintedAndIdentifier`. No file of the public corpus changes.
- **The parts of a glyph are followed nine deep, not to the end of the chain.** A TrueType program can nest its glyphs as deep as it has glyphs. The parts of a glyph were followed all the way down, a call for each, and the nesting was compared with the eight levels a glyph may have only afterwards: a chain of 65,535 glyphs took a stack of 33.8 MiB. The nesting is passed down and no part is asked for past it. A glyph cut so from one glyph can have a hash from another, or by itself: what is found on the way down is kept as that, and the glyph is hashed again when it is asked for nearer the top, so a glyph is read 9 times at most, and once when all its parts are followed. The hashes are what they were.
  - New `TestCompositeChainIsNotFollowedToItsEnd` (a chain of 65,534, by the count of glyphs read and the deepest nesting asked for) and `TestChainHashesFromEveryRoot` (chains of 0 to 12 asked from every glyph, in three orders, against the old hashing); `TestGlyphHashesAreWhatTheyWere` and `TestCompositeGlyphsAreHashedOnce` hold as they were. No file of the public corpus changes.
- **The sections of codes with no glyph are keywords of a CMap.** A ToUnicode stream that decodes and has no keyword of a CMap is said to hold none; the keywords looked for left out `beginnotdefrange`, `beginnotdefchar` and `endcmap`, so a stream of nothing else was told so. The keywords that end a section are still not counted.
  - New `TestCMapKeywordsOfNotdefSections`. No file of the public corpus changes.
- **An encoding CMap stream that is not decoded whole is said, naming the font.** The CMap stream that is the encoding of a composite font says how long its codes are and which glyph each is. The error of decoding it was dropped: a stream of which nothing could be decoded left the font read with codes of two bytes, and one decoded in part, or cut at the limit for one stream, was read as far as it went, with nothing said. The codes are read as they were, and the document says which font and why, as for a ToUnicode stream: `input.stream_damaged` (warning), or `limit.exceeded` at the limit.
  - New `TestEncodingCMapStreamNotReadWholeIsSaid`, 6 cases. No file of the public corpus changes.
- **XPS: the core properties are read when the relationships do not name them.** A package read by the part that lists its documents, found by its content type or its name because its relationships do not lead in, had its core properties passed over, and the document said that they "are not read" whether the package had any or not. They are found as that part is, by their content type or else by their name (`.psmdcp`), and read; the document says how they were found, and nothing of core properties when the package has none. When several parts have the type or the name, none is read, and that is said with how many.
  - New `TestXPSCorePropertiesWithoutRelationships` (5 packages); `TestXPSPackageRelationshipsDoNotLeadIn` now requires that nothing is said of core properties in a package without them.
- **XPS: a package of another kind, or one in which no page is found, is no XPS document.** Reading a package by the names of its parts stood in for relationships that are missing or cut; it also ran when the relationships are whole and name the main part of a document of another kind (an Office document, a Visio drawing, a 3MF model), so that a part named `.fdseq` in such a package made it an XPS document. It is refused as a zip archive that holds no XPS document (`ErrUnsupported`). A whole archive in which nothing but the name or the type of a part says XPS, and no page is found by it (a lone part named `.fdoc` that is no fixed document), is refused the same way; it was `ErrMalformed`, as a malformed XPS document. An archive cut short, or one whose relationships break off, is told what it lacks, as before. The message says what is the case: an archive with no relationships part was told that "its relationships name no fixed representation".
  - New `TestZipThatIsNoXPSDocumentSaysWhy` (7 archives). No file of the public corpus changes.
- **XPS: the resources a page names outside its package are counted, not kept.** Each element that names one was kept as a place of its own, in a list and a set on the page and then in a set on the document, with no bound: 20,000 of them in one page cost 1,069 bytes each (21.4 MB). They are counted by part, as the document type declarations are, and the count the document gives is what it was.
  - New `TestXPSExternalsAreCountedByPart`, by bytes allocated. No file of the public corpus changes.
- Over the public corpus and the PDF and XPS files of the shared corpus (1,104 files for development, 564 held out, none missing), the command at the main branch against this one, in JSON, in JSON with `-images data` and in Markdown, by the hash and length of what is written, the exit status and the hash of the messages: 4 files for development and 1 held out differ, in JSON only, all by the ToUnicode warning above. Instructions for a run, one worker, three runs a side, the median of each: `BenchmarkExtract` of 100 pages 47,651,984 before and 47,646,082 after (-0.01 percent), `BenchmarkExtractXPS` of 100 pages 138,943,551 and 138,742,750 (-0.14 percent).
- **Third round of the review.**
  - **XPS: a list part with the root element of XPS makes the package an XPS document.** The second round told every whole archive in which no page was found, and whose relationships do not lead in, that it holds no XPS document. A package whose list of documents is a FixedDocumentSequence and whose list of pages breaks off in the middle of an element was told so too; it had been `ErrMalformed` with the place in the part, and is again. The no-document error is given only when no part that lists documents or pages had the root element of one, in the namespace of XPS or OpenXPS, and none of them failed to be read to its end. Two cases of `TestZipThatIsNoXPSDocumentSaysWhy` had lists with the root elements of XPS and no page and expected the no-document error: they are now cases of a malformed XPS document ("the document has no pages"), with three cases of lists that break off, and two cases of parts named as XPS whose root is of another kind take their place.
  - **XPS: a package whose relationships lead to a part of another kind is not read as XPS.** The list of the types by which a package of another kind names its main part was compared to the letter: the type of an Office document in capitals, with a space or a slash after it, or with a target outside the package, and the types of a NuGet or a VSIX package, let a package with parts named as XPS be read as an XPS document. Relationships that are whole, name no fixed representation, and lead to a part that the package holds by a relationship that is none of XPS, of OpenXPS or of the package relationships of the Open Packaging Conventions, now say what the package is: `ErrUnsupported`, "…and lead to a part that it holds by a relationship that is none of an XPS document; what it has that is named or typed as a list of documents or as a fixed document is not read in the place of that". A relationship to a part that is not there, or outside the package, says nothing of what the package holds, and such a package is read as before; one of the listed types says what the package is wherever its target is. New `TestXPSPartsInAPackageThatLeadsElsewhere` (12 sets of relationships).
  - **Tests.** `TestXPSExternalsAreCountedByPart` compared the bytes that the whole process allocated; what is kept is now looked at directly (`TestXPSExternalsKeepACountByPart`: 20,000 places before the count, none after). The helper that makes TrueType programs for the font tests writes its tables in the order of their tags, and the case of `TestChainHashesFromEveryRoot` that was left out for the order of a map is back.
- **Fourth round of the review.**
  - **The budgets are measured with the collector off, and two allocations of every document are gone.** `TestBudgets` counted allocations and bytes with the collector on, and what it did between runs moved both: under `GOGC=5` main gave one allocation more and 117,780 bytes a page for `layout-cols2-firefox`, over its budget of 111,500. Both are now counted with the collector off during the measured runs, as on the other branch of the review; 50 runs each at the default, at `GOGC=5` and with the collector off give the same counts for every fixture. This branch had made that fixture 268 allocations (main 266): the error of a zip archive with no XPS document was asked for with `errors.As`, which put a variable on the heap at every opening, and the name of a font's ToUnicode CMap was put together for every font, also when nothing was said of it. Both are gone, the fixture is at 266 again, and no budget is raised.
  - **XPS: only the main part of a document of another kind says that a package is not XPS.** The third round refused a package whose whole relationships name no fixed representation as soon as one relationship of a type that is not XPS or OPC led to a part it holds: real XPS content was refused (`ErrUnsupported`) for the type of the fixed representation in other letters or with https, for a relationship of a type that nothing knows to the list of documents, a page or a font, for the core or extended properties written with the namespace of Office documents, and for a relationship to `[Content_Types].xml` or `_rels/.rels`. A damaged list of pages in such a package was `ErrUnsupported` and not `ErrMalformed` with its place. The relationships now say that a package is of another kind only when they are whole, name no fixed representation, lead to no part of an XPS document (by its content type or its root element), and name the main part of a document of another kind: by the type of a relationship (an Office document, transitional or strict, a Visio drawing, a 3MF model, a NuGet manifest), or by the content type of the part they lead to (`.main+xml`, `.main`, a 3MF model). The table of content types and the relationship parts are not parts. Types are compared in small letters, without white space or a slash after them and with http for https, and a fixed representation named so is read, with `input.repaired`. A VSIX manifest no longer refuses a package. `TestXPSPartsInAPackageThatLeadsElsewhere` has 28 sets of relationships (12 before) and a damaged list of pages; 21 of the sets and the damaged list failed before.
  - **XPS: a list of documents that leads to none has the fixed documents of the archive.** A package whose list of documents is read to its end and leads to no fixed document that it holds (an empty part, a FixedDocumentSequence with no reference, one that names only parts that are not there, or one of another kind) was not read by the FixedDocument parts it stores, as a package without the list is: a sound `.fdoc` with its page was "no XPS document" or "the document has no pages". They are now its documents, read in the order the archive stores them, with `input.repaired`. A list that breaks off before its first document is still the error, with its place. New `TestXPSSequenceThatLeadsNowhere` (7 packages, all failed before).
  - **XPS: one fault, one class of error.** A part of another kind where a list is expected was `ErrMalformed` for a list of documents and `ErrUnsupported` for a list of pages. It is now the same for both: where nothing but a name or a content type says XPS and no page is found, the archive holds no XPS document (`ErrUnsupported`); where the relationships lead to the list, the document is malformed and the error names the part and what it is not. The damage of the one fixed document of a package that has no list of documents (a wrong checksum, say) is now the error, with its part and its cause, where it was said only that the document lists no page. New `TestXPSPartOfAnotherKindWhereAListIsExpected` (5 packages, 2 failed before).
  - **Tests that measure hold the collector off.** `TestXPSDoctypesAreCountedByPart` compared the bytes that the whole process allocated; what is kept is now looked at directly (`TestXPSDoctypesKeepACountByPart`: one count for the part, 20,000 declarations in it), as for the external resources in the third round. In the files this branch changes, `TestAppendDoesNotAllocate` counts allocations, `TestXPSDepthHostile` the bytes allocated (with a memory limit standing in for the collector), and the C6 case of the CMap tests and `TestMarksOfNoFragmentsNotByPackageSize` time their work, each with the collector off while it measures. The library does not depend on the collector, nor sets it.
  - Over the same 1,104 files for development and 564 held out (none missing), in the three forms: the same output, exit status and messages as before this round for every file; against main, the same 4 and 1 differ, in JSON only, by the ToUnicode warning. Instructions for a run, one worker, nine runs a side, the median of each: `BenchmarkExtract` of 100 pages 48,053,117 on main and 48,019,906 here (-0.07 percent), of 1,000 pages 484,250,280 and 485,057,650 (+0.17 percent), `BenchmarkExtractXPS` of 100 pages 139,391,398 and 139,522,171 (+0.09 percent); the nine runs of each side overlap in every case.
- **A file that encrypts only its attached files is read, and `/EFF` is read.** The encryption dictionary's `/EFF` names the crypt filter of the embedded file streams that name none of their own (ISO 32000-1, 7.6.1, Table 20; `/StmF` when it is absent), and it was not read. Three things followed. A file with `/StmF /Identity /StrF /Identity /EFF /StdCF`, which is how a program writes "encrypt only the file attachments", was refused with `ErrPasswordRequired` though everything in it but the attached files is in the clear. Opened with its password, or with an empty user password, it handed each attached file to the child extractor still encrypted, with no warning, under an `input.decrypted` that said "no cipher". And a file that encrypts its streams and leaves its attached files in the clear (`/EFF /Identity`) had them decrypted, which failed (`child.failed`, "AES data of 29 bytes is not a whole number of blocks").
  - Now `/EFF` chooses the cipher of the streams of attached files that have no `/Crypt` filter of their own. A stream is that of an attached file when a file specification names it in its `/EF`, which is how it is reached, and not by its `/Type`: `/Type /EmbeddedFile` is optional (ISO 32000-1, Table 45), and it is the stream's own word, which could be put on a content stream to have it read without decryption, or left off an attached file to have its ciphertext handed on. A stream that says `/Type /EmbeddedFile` and is reached in another way is read as any stream of the file. A file whose `/StmF` and `/StrF` are both `Identity`, and that no password (or a wrong one) opens, is read; each attached file is listed by its name with `child.encrypted` (error), whether or not a child extractor is supplied, and nothing of it is handed on. `Metadata.Encrypted` is set for it, as for every file with an encryption dictionary: the field states what the file is. It has no `input.decrypted`, since nothing of it was decrypted. A file whose streams or strings are encrypted is refused as before.
  - The document of such a file says it too, for a consumer that looks at no attached file: `input.unread_content` (warning), "the file is encrypted and was not opened: password required; its strings are not encrypted, nor are its streams other than its attached files, but for a stream that names a crypt filter of its own: what is not encrypted was read, and such a stream was not; its attached files are encrypted and were not opened (1 attached files)". `File.Warnings` has it without the count, which is known when the attached files have been gone through.
  - `input.decrypted` names the cipher of the attached files where it is not that of the other streams: "AES-128 for its attached files only; its other streams and its strings are not encrypted", "...; its attached files are not encrypted", "..., and RC4 with a 128-bit key for its attached files".
  - The public-key handler reads `/EFF` too. A file encrypted for a certificate with `/StmF /Identity /StrF /Identity /EFF /DefEmbeddedFile` was refused as "names no crypt filter"; it is now opened with the key, and without one it is read with its attached files `child.encrypted`. Attached files for other recipients than the rest of the file are not decrypted with the file's key: they are `child.failed`, and the rest is read.
  - An `/EFF` that names a crypt filter this reader cannot use costs the attached files (`child.failed`), not the document.
  - New `TestAttachedIsHowTheStreamIsReached`, `TestAttachedFileIsWhatEFNames`, `TestEmbeddedFileCryptFilter`, `TestAttachedFilesOnlyAndNoPassword`, `TestPublicKeyAttachedFilesOnly` (the file layer) and `TestAttachedFilesOnlyEncrypted` (the document: what is handed to the child extractor, the warnings, the metadata); they fail without the change.
- **A stream with no usable `/Length` says that its end was found by its `endstream` keyword.** `input.repaired` (info) was raised when a stream's `/Length` was a number inside the file that was wrong, and not when it was missing, negative, not a number or past the end of the file: such a stream was read through the same repair and nothing said so. The warning now covers both, and reads "some streams have a wrong or missing /Length; their end was found by their endstream keyword". No text changes.
  - New `TestStreamWithoutUsableLength`; it fails without the change.
- **Security: the `endstream` keywords of a file are found in one pass, however many streams need them.** A stream whose `endstream` is not where its `/Length` says was ended by searching for the keyword from the stream to the end of the file, once for every such stream: a small file of many streams with a wrong or missing `/Length` cost streams times size (measured in bytes searched: 2.7 MB for a file of 17 KB with 250 streams, 43 MB for 67 KB with 1,000, 696 MB for 268 KB with 4,000), and a deadline did not end it. The keywords are now found once, when the first stream needs them, and looked up by halving after that: one pass over the file whatever the number of streams (the index takes four bytes for each keyword), and none for a file whose lengths are right.
  - A stream that has a `/Length` inside the file, no `endstream` where it ends and none anywhere after (a file cut off) was read as long as its `/Length` says with nothing said. It is still read so, with `input.repaired` (info): "some streams are not followed by an endstream keyword, where their /Length says they end or anywhere after; they were read as long as their /Length says".
  - `Options.Stop`, by which a cancelled context ends the reading of a page, was looked at between the operators of a content stream and not between the content streams of a page or before a form: it is looked at before each stream is decoded.
  - New `TestEndstreamIsFoundInOnePass`, `TestEndstreamIndex`, `TestStreamWithoutEndstream` and `TestStopBetweenContentStreams`; they fail without the change.
- **Security: an object stream whose indexes are wrong is sorted once, and says so.** The cross-reference data gives each object of an object stream its index there. Where the stream has another object at that index, or none, the object was found by walking the stream's header from its start, for every such object: objects squared for a stream in which all are wrong (entries of the header looked at: 500,500 for 1,000 objects in a file of 30 KB, 8,002,000 for 4,000, 128,008,000 for 16,000 in 531 KB). The header is now sorted by number the first time an index is wrong, and each object found by halving: at most 11,000, 52,000 and 240,000 entries for the same files; of two entries with one number the first is taken, as before. A stream whose indexes are right is not sorted.
  - Such an object was read with nothing said. It now raises `input.repaired` (info): "the cross-reference data gives some objects an index in their object stream that another object has there, or none; they were found by their number in the stream's header".
  - New `TestObjectStreamWithWrongIndexes` and `TestObjectStreamFindTakesTheFirst`; they fail without the change.
- **Bytes read past inside an object are said.** Inside an array or a dictionary the parser reads past bytes that are no part of a value, so that one of them does not cost the object: a font named `/AASGAA+Arial,Unicode MS`, whose name ends at the space, is read with `MS` passed over. The parser counted those places and nothing read the count for the objects of a file (a content stream says it, `pdf.content_bytes_skipped`). The document now has `input.repaired` (info) with the count: "some objects have bytes inside an array or a dictionary that are no part of a value there; those were read past and the objects were read (2 objects, 3 places)". An object counts once however often it is read, so the count does not depend on the order of reading or on the workers. No text changes.
  - New `TestBytesSkippedInsideObjects`; it fails without the change.
- **Security: LZWDecode keeps to its limit after a clear code.** The byte that follows a clear code was appended without a look at the limit on decoded bytes: data that is a clear code before every byte was decoded whole, whatever the limit (5,000 bytes with a limit of 100, in the test). It gave no more than four bytes for every nine of the stream, so nothing was amplified, but the limit of one stream (`Extractor.MaxStreamBytes`) and what a page had left of `Limits.MaxDecodedBytes` did not hold for it. The limit is now checked there as after every other code, and such a stream is cut with `limit.exceeded` as any other is.
  - New `TestLZWLimitAfterClearCode`; it fails without the change. `FuzzFilters` no longer leaves LZW out of its check that a filter gives exactly the first bytes up to the limit, and has such data among its seeds.
- **Security: a file read by scanning costs its size, not its size squared, and a deadline ends the scan.** A file whose cross-reference data is unusable is scanned for its objects, and the scan parses what it needs to look at: the dictionary after every `trailer` keyword, and every object that says it is a catalog, a cross-reference stream, an encryption dictionary or an object stream. Each was parsed as far as the parser went, and a string that is opened and never closed goes to the end of the file: a file of many such trailers or objects cost their number times its size. Measured in bytes parsed: 3.6 GB for a file of 240 KB that is 30,000 times `trailer(` or `trailer<` after one page (14,974 times its size), and 3.7 to 4.5 GB for files of 369 to 449 KB that are 20,000 times `N 0 obj (/Catalog`, `(/XRef`, `(/ObjStm` or `(/Standard` (over 10,000 times); such a file of 380 KB took 3.2 s to open here. The context of `Extract` was not asked meanwhile, so a deadline did not end it.
  - Now an object that the scan found ends, at the latest, where the next object header that the scan found begins, and a trailer dictionary before the next `trailer` keyword too; nothing past that is parsed as part of it, unless the object closes further on (below). The same files are parsed 0.13 and 3.0 times their size, and twice the size takes twice the time. In a file read by scanning every object is read with that bound, when the scan looks at it and when a page uses it, so an object is the same whoever reads it. (A file read by its cross-reference data has the same bound since the third round, below.)
  - A string can hold what reads as the header of an object: `/Title (as written in 9 0 obj of the old file)`. Such an object is not closed at that "header", and is read on to where it closes, when it ends there as an object does: with `endobj`, with `stream`, at the next header or at the end of the file. Its title is whole and the keys after it are read, as in a file read by its cross-reference data. An object that is damaged does not end so (a string never closed runs to the end of the file, or to a parenthesis of something else), and is read as far as the next header. What reads as a header inside a string stays the header of an object, as it was before the scan was bounded: an object that takes in others because it is damaged and closes by chance must not make them disappear.
  - What is parsed past the next header is bounded for the file: twice its size, and 4,096 objects. The bound is used in file order, whatever the order the objects are asked for in, so what is read is the same for any number of workers; the objects before the one asked for are looked at first, each as far as the next header, the first time such an object is met. A file with no such object pays nothing.
  - An object that is cut says it. One that closes nowhere as an object ends: `input.repaired` (info), "some objects have a string, an array or a dictionary that is not closed where the next object begins; they were read as far as there (N objects)". One past the bound, for which where it closes was not looked for: `limit.exceeded` (error, since the fourth round), "objects found by scanning that are not closed where the next object begins are read past it within a bound (twice the size of the file, 4,096 objects); those past the bound were read as far as the next object, and what they have after it is left out (N objects)". An object that is closed, with or without its `endobj`, is not counted, and neither is the last object of a file, which ends with the file as before.
  - `Extract` and `ExtractFile` give the scan their context: it is asked once for every 64 objects of each pass, and its error ends the reading. `Open`, `OpenBytes` and `OpenReaderAt` take no context and are as before.
  - New `TestScanCostIsLinear` (nine shapes of such files at three sizes each, and a file with no catalog: bytes parsed, not time), `TestScannedObjectEndsAtTheNext`, `TestScannedObjectCutShortIsSaid`, `TestObjectByTableIsNotBounded`, `TestScanIsStopped`, `TestExtractStopsTheScan`, `TestScannedObjectWithAHeaderInAString`, `TestScannedObjectClosedByChance`, `TestScannedObjectsPastTheBound`, `TestScannedFileWithAHeaderInItsTitle` and `TestScannedFileWithMoreUnclosedObjectsThanAreReadFurther`; they fail without the change.
- **What is counted by its object is counted once, however the pages are divided among workers.** The counts behind a message such as "N objects" are kept for each page and joined. An object that two pages had both counted was counted twice when their counts were joined, and once when one worker's count had both: the numbers in the message could differ with the number of workers. This was so of objects cut at the limit on their elements, and would have been so of the two counts above; found by `FuzzOpen` on this branch, whose input is kept as a seed. Each is counted once. New `TestCutsAddAllCountsAnIDOnce`; it fails without the change.
- **Security: a stream whose `/Length` is near the greatest integer no longer ends the process.** The length was added to where the stream begins to see whether it lies in the file, and the sum of a length such as 9223372036854775807 is a negative number, which passed; the reader then looked for `endstream` at that position, outside the file's bytes. In a content stream the page was lost (`part.failed`, "internal error"); in an object stream of a file read by scanning, which is decoded while the file is opened, the panic was under no recover and ended the process, for a file of 250 bytes. It was so before this branch too. The length is compared without the addition: it is past the end of the file, and the stream is ended by its `endstream` keyword, with `input.repaired`.
  - The opening of a file is now under a recover, as its pages, images, catalog and attached files are: a panic there is `ErrMalformed` with "internal error" in the error, and not the end of the process. The tests and the fuzz targets of the root package fail on such an error; `FuzzOpen` and `FuzzRebuild` of `internal/file` open with no recover around them. `SECURITY.md` says so.
  - New `TestStreamLengthNearTheGreatestInteger`, `TestObjectStreamLengthNearTheGreatestInteger`, `TestHugeStreamLength`, and the opening in `TestRecovers`; such files are seeds of `FuzzOpen` (both) and `FuzzExtract`.
- **Security: a cross-reference stream whose `/Length` or filter is a reference no longer ends the process.** A cross-reference stream is decoded while the cross-reference data is read, and its `/Length`, its `/Filter` and its `/DecodeParms` may be references. When a table read before it had named the object (a table whose trailer has `/XRefStm`, or a second section reached by `/Prev`), the reader looked for it among the objects kept, a list that is made once all the data is read: an index out of range, a panic that reached the caller. This is on `main` too. The object is now read as the data read so far finds it.
  - New `TestReferenceWhileTheXRefDataIsRead`; it fails without the change. The file is a seed of `FuzzOpen`.
- **Sums and conversions of integers that a file gives are made so that they cannot wrap.** Every addition, product and conversion of an integer given by a file was looked at in `internal/file`, `internal/syntax`, `internal/xps`, `internal/ccitt` and the reading of images. Besides the `/Length` above:
  - The filters told "more than the limit" by the limit plus one. With `Extractor.MaxStreamBytes` at the greatest integer and no limit on decoded bytes (`MaxDecodedBytes` -1) the sum is a negative number, and every ASCIIHex, ASCII85, RunLength or LZW stream read with that limit was a slice out of range: a page lost (`part.failed`, "internal error"). A file alone could not do it. They compare without adding. The bytes of an XPS image are read the same way.
  - An offset in the header of an object stream that is more than 32 bits hold was cut to them: 4294967296 was 0, and the object was read where the first object of the stream is, with nothing said. It is now past the stream, and says so (`pdf.object_unreadable`).
  - A generation number that is more than 16 bits hold was cut to them in a cross-reference table, a cross-reference stream and the header of a stream object (65536 was 0); in a reference and in a scanned header it was the greatest they hold. It is that everywhere. The generation is part of the key of an object under RC4 and AES-128.
  - A number of an XPS page written as up to 15 plain digits was not bounded as the others are (1e9).
  - On systems of 32 bits only: the offset of a TIFF file's first directory, the offset of a font in a collection, the offset and length of a table of a font program (a PDF file's `/FontFile2` too), and the row of a mask for a row of an image 2048 rows or more down when both are a million rows high, were sums or products that wrapped to a negative number, and a slice out of range (a panic, recovered for the page or the image). The place of the fax decoder, counted in bits, wrapped for 256 MiB of data. All are compared without adding, or made in 64 bits.
  - New `TestFiltersWithTheGreatestLimit`, `TestObjectStreamOffsetPast32Bits`, `TestGenerationPast16Bits`, `TestImageDataWithTheGreatestLimit`, `TestPlainDigitsAreBounded`; they fail without the change. `TestTableOffsetsNearTheGreatestInt` and `TestTIFFDirectoryNearTheGreatestInt` fail without it under `GOARCH=386`; `TestMaskRowOfATallImage` and `TestBitPositionPast32Bits` are for the new functions.
- **Security: what is kept of a scan of the file is bounded by its size.** Two lists made from a file were charged to no limit, and grew by doubling as they were made. Where the `endstream` keywords are, kept for a file with a stream whose `/Length` is wrong or missing, took four bytes for each keyword: 0.44 of the size of a file of nothing but keywords. It now keeps, for each 256 bytes of the file, where the first keyword at or after them begins: 1/64 of the size of the file whatever it holds, made at that size at once; a stream's end is found there, or by a search of less than 265 bytes. Where the objects begin, kept for a file that was scanned, took eight bytes for each header: as much as a file of nothing but the shortest headers. It now takes four (eight in a file of 4 GiB or more), for the first 65,536 headers or one for each 32 bytes of the file, whichever is more: 1/8 of its size at most. Past them, where the next object begins is found by searching the file from the object, which costs its length each time it is read. The list of the headers that a scan finds is made at its length, after they are counted, with one more search of the file for the keyword.
  - New `TestEndstreamIndexIsBounded` and `TestScanWithMoreHeadersThanKept`; `TestEndstreamIndex` is run with blocks of every size.
- **A deadline ends the scan for an object that the cross-reference data gets wrong.** A file whose cross-reference data is usable but wrong about an object, or does not name it, is scanned once for its objects, and the object streams found are looked at. That scan asked nothing of the context, and the error of the look at the object streams was dropped. While the file is opened, the context of `Extract` and `ExtractFile` is now asked as it is for a file read by scanning as a whole, and its error is the error of the opening. After that the scan is set off by the page that first needs such an object: a page that is given up gives up the scan, nothing of which is kept, and the next page that needs it makes it.
  - An object reached through usable cross-reference data that is never closed was parsed to the end of the file (8,000 in a file of 534 KB: 1.3 s on one core); it is bounded since the third round, below.
  - New `TestScanForAnObjectIsStoppedWhileOpening` and `TestScanForAnObjectIsStoppedByItsReader`; they fail without the change.
- **What these change in real files.** Over the 1,104 development files, read before and after as JSON, as JSON with image data and as Markdown: 48 differ, and the text of none changes. One file that was refused for its password is read (it encrypts its attached file only), with the warning on its document that it was not opened and its attached file not read; one says that its attached files are not encrypted. 28 gain the `input.repaired` for a missing or unusable `/Length`, 2 gain its sentence in an `input.repaired` they had, and 9 that had the sentence have its new wording. 1 says that its object stream indexes are wrong. 5 say that bytes inside their objects were read past. 2, both read by scanning and of 184 and 238 bytes, say that an object is not closed where the next begins; one of them had 17 pages before, its list of pages running on into the objects after it, and has 3, none with text before or after; neither object closes anywhere after as an object ends, so both stay read as far as the next. Reading an object on to where it closes, the bounds on what a scan keeps and the sums that cannot wrap change the output of none of them. No Markdown output differs but that of the file that is now read.
- **Third round of the review.** What an independent reading of the second round reproduced, each with a test that fails without the change.
  - **What a reading that was given up read is not kept.** A page that is given up ends the scan it set off for an object that the cross-reference data gets wrong. The scan then answered that the file does not have the object, and for an object that the table names, at a wrong offset, that answer was kept as a null object for every reader of the file: after one reading ended early (`for range f.Parts(ctx) { break }`), 20 of 20 handles gave wrong pages from `Page(n).Part()`, a page with no blocks and `part.no_text`. A search that was given up is now an error of its own, and nothing read through a reader that was given up is kept, said or counted: not the object, not the scan, not where the headers of the file begin. Everything read once for many pages (object streams, fonts, destinations, the structure tree, optional content) is read through a reader that has no function to give it up, so none of it can hold what a page that was given up left. New `TestObjectOfAScanGivenUpIsNotKept`, `TestPagesAfterAReadingEndedEarly`, `TestDocumentAgainAfterADeadline`, `TestHeadsOfAFileByTableGivenUp`.
  - **Whether a header begins at a place is read there.** Whether an object that closes past the next header ends there as an object does was asked as a search of the file for the next header; past the headers kept, objects nested in one another before a long run with no header cost that run each: one object read searched 120 times the size of a file of 1.6 MB, and 1,083 times that of one of 11.6 MB. It is read at the place. The search for the next header past those kept, and the look at the objects in file order, ask the context. New `TestNestedObjectsBeforeARunWithNoHeader`, `TestLookingForWhereObjectsCloseIsGivenUp`, `TestHeaderAtIsWhatTheScanFinds`.
  - **One bound on what a scan parses and searches, and it is enforced.** SECURITY.md said that a scan parses at most five times the size of the file; two objects that each say they are a catalog, a cross-reference stream, an object stream and an encryption dictionary, around 20,000 others, were parsed 12.75 times over, and what the scan searched or looked at was counted nowhere. Bytes parsed, searched and looked at are now one count. Opening a file by scanning is bounded at 16 times its size and one object more; a file made to take more has the scan ended there, is read by what was found, and has `limit.exceeded` (error, since the fourth round): "the scan of the file for its objects read more than 16 times its size, and was ended there: the file is read by what was found, and objects of it may not have been found". The scan for an object that usable cross-reference data gets wrong takes at most 11 times, and reading every object once after that at most 8; SECURITY.md has the three, with the most a file was made to take (16.3, 6.0, 2.4). New `TestScanWorkIsBounded`, `TestScanEndedAtItsBound`, `TestScanForAnObjectIsBounded`.
  - **An object that a usable table leads to ends where the next begins** (the fourth round changed where that is, below). One that opens a string, an array or a dictionary and never closes it was parsed to the end of the file, and a file of many cost their number times its size. Such an object is now read as far as the next object, or to where it closes as an object does, within the same bounds as in a file read by scanning, and says so with the same `input.repaired`. The file is scanned for where its objects begin once, by the first object that is not closed within 1 MiB or that holds what reads as the header of an object; a file whose objects are closed, with no such text in them, is not scanned, and each of its objects is searched once for the keyword `obj`. What an object is does not depend on which objects were read before it. `TestObjectByTableIsNotBounded` asserted that such a file is never scanned and is now `TestObjectByTableWithNoScan`: the string that holds "5 0 obj" is read whole as before, and the file is scanned for it. New `TestUnclosedObjectsByTableCostTheSizeOfTheFile`, `TestObjectsByTableEndAtTheNext` (one file read in 40 orders), `TestObjectsByTableAfterAComment`.
  - Not bounded, and said in SECURITY.md: the objects inside an object stream have no headers, and one that is never closed is parsed to the end of the decoded stream; a stream of many costs their number times its decoded size.
  - **A file that was not opened says what its encryption dictionary says.** The warning of a file that encrypts only its attached files said that its pages and its streams "are not encrypted and were read"; a content stream that names a crypt filter of its own is encrypted, and was not read. The warning states the default with that exception. New `TestLockedFileWithAStreamEncryptedByItself`.
  - **Security: the metadata left in the clear is the stream the catalog names.** `/EncryptMetadata false` was applied to any stream that says `/Type /Metadata`, before how it was reached was looked at: an attached file that says so was handed on as its ciphertext, with the password and without it, with no `child.encrypted`. The stream is the one read through the `/Metadata` of the catalog (ISO 32000-1, 7.6.1: the document-level metadata stream); a `/Metadata` of a page or of another object is not spoken of by the entry, and is not read. New `TestAttachedFileThatSaysItIsMetadata`; the test of the metadata left in the clear reads it by that route.
  - **Security: a cross-reference stream is one by the data read from it.** `/Type /XRef` on any stream switched its decryption off, and on any object that of its strings: an attached file so marked was handed on as ciphertext with the right password, and a content stream so marked, written in the clear, was read in a file that encrypts its streams. Which object is a cross-reference stream is decided by the cross-reference data having been read from it (`startxref`, `/Prev`, `/XRefStm`). New `TestXRefStreamIsOneByItsRoute`; `TestAttachedFileIsWhatEFNames` has the cases.
  - **A panic of the caller's private key is the caller's.** A `crypto.Decrypter` given in `Options.Keys` is called while a file is opened, under the recover that makes "malformed input" of a panic there. A panic of the key now reaches the caller with the value the key raised. New `TestPanicOfACallersKeyIsTheCallers`, `TestPanicOfACallersKeyIsMarked`.
  - **What is read before the encryption is set up is not kept past it.** A reference in the dictionary of a cross-reference stream can set off the scan for an object while the cross-reference data is read; the object streams are still encrypted then, and the scan was kept with none of their objects: an object in an object stream that the cross-reference data does not name was null. The scan, the objects and the object streams read before the encryption is set up are let go once it is. New `TestScanBeforeTheEncryptionIsSetUp`.
  - **An ASCII85 group that says more than 32 bits is a fault of the data.** It was taken modulo 2^32 with nothing said. The stream is decoded as far as the group and is said to be damaged, as for a byte that is no part of ASCII85. New `TestASCII85GroupPast32Bits`, `TestASCII85EveryShortGroup`, and cases of `TestFilterDamage`.
- **Fourth round of the review.** What an independent reading of the third round reproduced, each with a test that fails without the change.
  - **An object that a usable table leads to is bounded by the places of the table, and by nothing the other objects do.** The bound on what is read past the next header was one budget for the file, spent in file order by every object, read or not: a closed object that holds what reads as a header in a string was cut there once three objects never closed and 2,000 small ones had spent it, and lost `/Author` and `/Key`; past 4,096 such objects, each of the others was cut at the first such text (104 of 4,200 lost their last key). What an object is now depends on it and on the table alone. It ends where it closes as an object does, or at the latest at the next place the table gives: for an object whose header stands where the table says, the next place where the header of the object the table names stands; for one that is not, the next place at all. The places are sorted once, when the first object is not closed within 1 MiB, holds what reads as a header, or has no header where the table says (16 bytes for each object of the table), and each object is parsed at most to the next of them: reading every object of a file parses at most its size again, the white space and comments before the headers aside. The file is no longer scanned for headers on that route. A file read by scanning keeps the bound of the third round. `TestHeadsOfAFileByTableGivenUp` is `TestHeadsOfAFileByTableNotScanned`. New `TestSoundObjectIsNotCutByOthers`, `TestManyObjectsWithHeaderTextAreWhole`, `TestObjectsByTableCostTheSizeOfTheFile`.
  - **The bounds on the work of a scan are `limit.exceeded`.** The scan of a file ended at 16 times its size, and the objects found by scanning that were read only as far as the next object because the file has more such objects than are read further, said so with `input.repaired` (warning). Both are bounds of the work and no fault of the file: `limit.exceeded` (error), with the count of objects for the second. An object not closed where the next begins stays `input.repaired` (info).
  - **An object that many pages share is parsed a bounded number of times.** An object kept in the cache of parsed objects (`Extractor.ObjectCacheBytes`) that is let go is parsed again by the next page that uses it: resources of 70,000 values shared by 100, 200 and 400 pages, with a cache of 64 KiB, took 0.43, 0.91 and 2.11 s. An object parsed the fourth time is kept for the life of the file beside the cache: 20.8, 19.4 and 18.1 ms. What is kept so is bounded (below). New `TestSharedObjectIsParsedABoundedNumberOfTimes`.
  - **A deadline ends the opening while its page tree is read.** `Extract` let go of its context before the page tree was read, at the end of the opening: a page tree object at a wrong offset set off a scan of the file, and of the object streams it decodes, that nothing ended. A scan asked the context once for 64 objects, and not before each object stream it decodes. With a deadline of 1 ms, files of 20 and 40 object streams of 8 MiB returned after 57 and 111 ms; now after 3.7 and 3.0 ms. New `TestOpeningStopsWhileThePageTreeIsRead`.
  - **RSA-OAEP parameters that name no hash are malformed input.** A hash given as an empty AlgorithmIdentifier was read as hash 0 and handed to the caller's key: a key that is no `*rsa.PrivateKey`, as a token or a service, may work out the hash itself, and hash 0 panicked there, a panic of the file's making that reached the caller as one of its key. It is `ErrMalformed`, and no key is asked with such parameters; when no envelope opens, a malformed one is the error of the opening. New `TestOAEPWithNoHashIsMalformed`.
  - **A page whose content stream is no stream says so.** A content stream that the table puts at a wrong offset is looked for by a scan, and the last header of its number that the scan finds is read: text in a string of a later object can be that header. The page lost its text and said nothing above info. A page that names a content stream whose object is not a stream now has `pdf.content_stream_unreadable` (warning), naming the object (the fifth round changed what is said of a null one, below). The case is flagged, not repaired. New `TestPageWhoseContentIsNoStreamSaysSo`.
  - **A panic of the caller's key in an attached file is the caller's.** Core hands the caller's keys to the extractor of an attached file. A key that panicked there was made `child.failed`, "internal error". It reaches the caller with the value the key raised, as for the document itself; any other panic in an attached file stays `child.failed`. New `TestPanicOfACallersKeyInAnAttachedFile`.
  - **What is kept for good is bounded** (decided). An object is pinned only while what is pinned stays within four times `ObjectCacheBytes` (16 MiB by default); past that it is kept as any other, and parsed again each time it is needed after it is let go, as before. The values of the parsed objects then take five times `ObjectCacheBytes` and one object at most (the bytes of strings are not weighed). Measured with the default budget: 400 pages that each name 70 objects of 4,000 values take 47 ms; past the bound, 100 such objects take 2.0 s and one object of 300,000 values 7.0 s. New `TestObjectsKeptForGoodAreBounded` (40 objects of 256 KB parsed with a budget of 128 KiB: 512 KiB kept, two objects); it fails without the bound (10 MB kept).
  - **An object cut at a place of the cross-reference data is named** (decided). Such a file states two things that do not agree: an object, and another one where the first is not closed. The objects cut so have a warning of their own, `input.repaired` (info), which names the first of them by number with where it begins and where it was cut: "some objects have a string, an array or a dictionary that is not closed where the cross-reference data puts another object; they were read as far as there (2 objects; the first, object 11 at byte 468, was read as far as byte 509)". The first is the lowest number, so the message does not depend on the order of reading. Objects found by scanning keep their message.
  - **The scan that was ended says what it did not look at** (decided). The `limit.exceeded` of a scan ended at 16 times the size of the file counts the objects found that the look for object streams had not reached: "(20007 of the 20007 objects found were not looked at for an object stream)".
  - **Nothing measured depends on when the collector runs.** `TestBudgets` counted allocations and bytes with the collector on: a collection between runs empties the pools, and `layout-cols2-firefox` took 266 to 269 allocations as it happened, against a budget of 268, and at `GOGC=5` went over its bytes. The budgets are measured with the collector held off, and an allocation of every page is gone (the function that gives up a page is no longer a closure); no budget changed. The measures of the test files this branch touches are taken the same way.
- **Fifth round of the review.** What an independent reading of the fourth round reproduced, each with a test that fails without the change.
  - **What is kept of the objects read is let go as a whole.** An object numbered far beyond the number of objects of the file (5000000 in a file of ten) is kept beside the table. Once it had been parsed four times while the file was opened, it stayed as it was read then: an earlier definition of it in a file read by scanning, or its string still encrypted, with nothing said, where entries of the encryption dictionary refer to it. All that is kept of objects, and the count of what is kept for good, is now one structure, made afresh wherever it was let go in part. New `TestFarObjectIsTheOneOfTheFinalIndex`, `TestFarObjectReadBeforeTheEncryption`.
  - **A nil key stays nil for the extractor of an attached file.** `Options.Keys` reaches it wrapped (fourth round), and a nil among the keys was wrapped too: an extractor that passes over nil keys asked it, and the panic reached the caller. New `TestNilKeyStaysNilForAnAttachedFile`. The other keys reach a child extractor as a `crypto.Decrypter` that asks the caller's key, and not as a value of its own type: a type assertion to `*rsa.PrivateKey`, or to `crypto.Signer`, does not find it there. The package documentation says so.
  - **A recipient that cannot be tried does not stop the others.** One recipient of an envelope whose RSA-OAEP parameters name no hash (since the fourth round), or a hash that is not supported, such as SHA-224 (before it too), ended the trying of the envelope, and a key that opens the next recipient did not open the file. The others are tried, and what is wrong with that one is the error only when none opens. New `TestRecipientThatCannotBeTriedDoesNotStopTheOthers`.
  - **The places of a cut object are those of the input.** The `input.repaired` that names the first object cut at a place of the cross-reference data gave its places from the `%PDF-` header: with 100 bytes before it, 186 for 286. New `TestPlacesOfACutObjectAreOfTheInput`.
  - **A content stream that the file has as null is no content.** It was said to be unreadable (`pdf.content_stream_unreadable`, warning), and a reference to a null object is what the format allows for "nothing" (ISO 32000-1, 7.3.10). Nothing is said of it. An object that the file does not have, or that cannot be read, is still that warning, which says which of the two kinds it is ("the file does not have the object, or it cannot be read", or "the object is not a stream (dictionary)"), and when several of a page's content streams are so, how many: "(the first of 3 such, of the 5 that the page names)". New `TestContentStreamThatIsNullOrMissing`.
  - **SECURITY.md states what is not bounded.** The bytes of the strings of parsed objects, and values nested more than 64 deep, are weighed nowhere: a file of 2.6 KB holds 101 MiB. Many entries that lead into one run of white space or one comment read it each: 8,000 in a file of 1.69 MB take 2.8 seconds. Objects that pages share and that weigh more than is kept cost about 60 ns for each value for each page, with a file of 5 KB for 7.0 seconds. All three are older than these changes, and are not changed by them.
- **A deadline ends four more searches over one page, whose time grows by the square.** The search for tables by how the text lines up compares the columns of a page with each other: 8 rows of 60,000 columns, a file of 31 KB, took 39 seconds, and a limit of 1 second ended them after 43. With level rules between the rows it grows with the cube of the columns, and for tables drawn with upright rules with the square of the rows: 100,000 rows in 3 columns, 21 KB, ended after 51. The choice of the block that a named destination is at compares each name with each block, and that of the link of a picture each annotation of its `Link` element with each link. All now look at the context, and these files are given up within 0.2 seconds of a limit of 1 second. A page that is ended there is thrown away. What is read of every other file is unchanged, and costs 0.05% more instructions.
  - Tables drawn with upright rules, when they end for a limit of 100 ms and of 1 second, the same with 1 and with 8 workers:

    | Text of the page | File | Before, 100 ms | Now, 100 ms | Now, 1 s |
    |---|---|---|---|---|
    | 32,000 rows in 3 columns | 7 KB | 5.0 to 5.1 s | 0.13 s | 1.03 s |
    | 8,000 rows in 20 columns | 12 KB | 2.0 to 2.1 s | 0.15 to 0.16 s | 1.05 to 1.06 s |
    | 1,600 rows in 100 columns | 12 KB | 0.53 s | 0.18 to 0.19 s | read whole in 0.53 s |
  - New `TestCalledOffAmongNamesByAnOwnContext`, for a context of the caller's own type that ends before those made from it.
  - New `TestTableSearchOfAPageCalledOff`, `TestAcrossCellsOfAPageCalledOff` and `TestCalledOffAmongNamesAndLinks`.
- **The rows of a table and the links of its cells count against `Limits.MaxTextBytes`**, as in the other libraries of the series: 48 bytes for each row (go-fast-core's `RowCost`) and 24 for each cell that is a link (`DetailCost`). Only the cells and the text counted, so a small file whose pages all show one table of the structure tree kept up to four times the rows that the limit is to hold, and took up to 402 MiB of memory under a limit of 16 MiB with 24 workers, where the series allows 288. A document that stays below the limit is read as before.
  - New `TestTableRowsCost` and `TestTableDetailsCost`; they failed before the change.
- **The memory of the search for tables no longer grows with the product of two things that a page chooses.** It made the cells of a grid, rows times columns, before it knew that there is text for them, wrote what was left of a line anew at each column that the line was cut at, and more of the kind. Each of the files below took more than 300 MiB.
  - A page of 8 rows of 2,000 columns of prose, 1.6 KB, takes 35 MiB now; a ruled table of 2,000 columns and 2,000 rows, with text in three columns, 11 KB, 10.
  - A grid of 100 rows and 100 columns with rules, its first two columns one cell each, with 1,300 lines, 9 KB, takes 5: each cell was cut at each line, the empty ones too.
  - 320 grids around the same 900 lines, 16 KB, take 8: the text was written for each grid and kept. 250 pairs of level rules of as many widths around 250 rows, 6 KB, take 21: the rows were copied for each and all the copies held. 500 level rules over a row of 20,000 words, 6 KB, take 32: an upright rule was made for each gap between words and each level rule.
  - A grid found on the page has at most 262,144 cells, as one that the file declares. A larger one is not given as a table: its text is laid out as the rest of the page is, and the page says so (`limit.exceeded`). The largest of the 2,640 development files has 1,711.
  - That warning now reads "a grid of more than 262144 cells (rows times columns) is not given as a table; its text is laid out as the rest of the page is", for declared tables too and without a count: the text can hold a smaller table that is found.
  - `SECURITY.md` says what a page takes for each piece of its text.
  - New `TestGridOfTooManyCells`, `TestGridOfTooManyCellsOnAPageLaidOutTwice`, `TestCellsTiedTogetherWithoutText`, `TestMemoryOfTheSearchForTables`, `TestGridPastTheBoundOnCells`, `TestLineCutAcrossIsWrittenOnce` and `TestRowsAreNotSplitWhereCellsMeet`.
- **The default of `Limits.MaxTextBytes` grows with the size of the file: 256 MiB and 8 times its bytes** (go-fast-core's `Limits.TextLimit`). It was 256 MiB for a file of any size, which cuts large files that are simply full of text. A value that is set is used exactly as given, and -1 is no limit, as before. An embedded document has the default of its own size, and no more than the document it is embedded in has left. What a hostile file may take grows with its size too: a document may take 16 times the limit in memory (go-fast-core's README, "How much text a file may become"), so a service that reads files from strangers sets `MaxTextBytes` itself.
  - The bounds on the outline and on the text of one page before it is laid out follow the same limit.
  - New `TestTextLimitGrowsWithTheFile` and `TestTextLimitOfAPageGrowsWithTheFile`.
- **`--timeout`: the longest one file may take, 30 s by default.** A file that takes longer, with the files embedded in it, fails with one line that names it and the limit; nothing of it is written, the next file is read, and the exit status is 1. The time counts from when the reading of the file starts, not while it waits for its turn. A file could hold up a batch for as long as it liked. `--timeout 0` is no limit, as before. The default comes from measurement: on a Raspberry Pi 4 with 2 GB the slowest legitimate file that fitted in its memory took 23.8 s beside other work; a PDF report of 423 MB, read there with `GOMEMLIMIT=1000MiB`, took 36.7 s and needs a longer `--timeout` on such a board. Every go-fast command has the flag, with the same sentence in its help.
  - New `TestTimeout` and `TestStartFile`; they failed before the change.
  - New `TestSharedFlagHelp` holds the sentences of `--timeout`, `--quiet` and `--version` to those of the other commands.
  - The library sets no limit of time of its own, as before: the README says how a program sets one, and that a service reading untrusted files must.
- **The command writes the JSON of a document as it goes, not made whole first** (go-fast-core's `Document.WriteJSON`). The JSON was made in a buffer beside the document. The output goes through a buffer, as in the other commands, and is written out at the end of each document. The bytes are the same.
  - New `TestJSONWrittenInPieces`; it failed before the change.
- **Each control character of a page is counted once in the warning that says how many there are** (`text.unmapped_glyphs`). Lines weighed as a table and found to be none counted the control characters of their cells, and the paragraphs they are in counted them again: two columns of prose with one control character said 2. The texts that weighing a table looks at counted theirs too, so a table between level rules with one control character in a cell said 3. A table's cells now count theirs only when the table is made, and the texts it is weighed by count none.
  - New `TestControlsCountedOnce` (two columns of prose and a table between level rules fail on the main branch; a table, a table drawn with rules and a paragraph are guards).
- **Documentation: README Limitations says what happens to paragraphs set double on a page of lines set single**. The space allowed between two lines of one paragraph is that most common on the page, so on a page where lines set single outnumber those set double or one and a half times, each line of the paragraphs set wider is a paragraph by itself. No behaviour changes: a rule that holds on any page mixing the two is not known yet, and a known limitation is easier to build around than an unreliable one.
- **What programs keep for themselves in the metadata packet is kept, and the document information's `Trapped` is read**.
  - 21 properties of the packet were not read, by their names in any namespace: `DocumentID`, `InstanceID`, `OriginalDocumentID`, `VersionID`, `RenditionClass`, `History`, `DerivedFrom`, `ManagedFrom`, `Manifest`, `Ingredients`, `Pantry`, `Thumbnails`, `DocumentAncestors`, `ICCProfile`, `format`, `PDFVersion`, `part`, `conformance`, `amd`, `corr`, `Trapped`; with them went words (`photoshop:History`, the name of a colour profile) and any property of another schema of the same name. They are now kept as any other. The one value left out is the picture of a thumbnail (`xmpGImg:image`, base64); its size and format are kept. The values written in attributes of a property and of the structures in it (`<xmpMM:DerivedFrom stRef:instanceID="..." stRef:documentID="..."/>`, `<rdf:li stEvt:action="saved" .../>`) were lost, whatever the property; they are now values of the property, in the order of the packet. A field of a structure (the value of an attribute, or the text of an element that is not of the syntax of RDF) is kept each time it is written: two saves of a history by one program are `saved; Adobe InDesign 7.0; ...; saved; Adobe InDesign 7.0; ...`, and a thumbnail 256 wide and 256 high is `256; 256; JPEG`. The same text twice among the items of a list (an `rdf:Alt` that says one thing in two languages) is given once, as before. An address given in `rdf:resource` (`<cc:license rdf:resource="https://creativecommons.org/licenses/by/4.0/"/>`, `xmpRights:WebStatement`) was lost with the other attributes; it is now the value of its element, as its text would be.
  - The document information's `Trapped` (whether the document was trapped for printing: the names `True`, `False`, `Unknown`) was not read. It is now `Metadata.Extra["trapped"]`, as written; a value that is not one of those names (a string, a boolean, another name) is kept and said with `input.repaired` (info), and one with no text (an empty string) is not kept and is said. The packet's `pdf:Trapped` is not given again where the document information states the same.
  - `TestPacketPropertiesKept`, `TestInfoTrapped`; `TestStoredContent` now has the three values it left out (`pdf:Trapped`, `xmpMM:DocumentID`, `xmpMM:History`). They fail before the change.
  - Over the tune set of the public corpus (1,089 files), against the main branch: 312 files differ in their JSON, none in their Markdown, no exit status. 297 gain 955 stored values and lose none: `DocumentID` (292 files), `format` (287), `InstanceID` (257), `RenditionClass` (24), `VersionID` (15), `DerivedFrom` (15), `History` (12), `Thumbnails` (11), `OriginalDocumentID` (10), `part` (10), `conformance` (8), `Manifest` (6), `PDFVersion` (5), `pdf:Trapped` (2, whose document information has none). 22 properties that were read before, in 17 files, now give the fields they repeat (`pdfaExtension:schemas` in 10 files, `xmpTPg:SwatchGroups` 6, `xmpTPg:Fonts` 3, `xmpTPg:MaxPageSize` 2, `pdfd:declarations` 1): the three equal numbers of a swatch were one. No file of the tune set has an `rdf:resource` that was lost. 41 gain `Metadata.Extra["trapped"]` (`False` in 40, `false` in 1); 2 of them say it is not a name (a string, a boolean), and 11 say their `Trapped` is an empty string. Of the 561 held-out files, 144 differ in their JSON, none in their Markdown, no exit status.
- **Documentation: what is said of running headers and of tables of contents is exact**. The comment on running headers and footers said a block repeats on at least two of the pages around it; it is two of those read, up to four on each side, or the one other page of a document of two pages. README said tables of contents are not taken for tables; only those set with dot leaders are not, and one without leaders is taken for a table of its titles and page numbers. Nothing else changes.
- **Text set in the vertical writing mode, Chinese or Japanese, reads its blocks side by side from right to left, and a few columns set one and a half font sizes apart are one paragraph**. The columns of one paragraph were read from right to left, but where white space split the page into parts side by side, the parts were read from left to right unless most of their text was Hebrew or Arabic: two paragraphs of vertical text, side by side, came out the left one first. The direction of the parts is now decided by the writing mode too: parts whose text is mostly in lines of the vertical writing mode (a font with a vertical encoding, as `Identity-V`) are read from right to left. And a page with too few columns to show how far apart its lines are held its columns against the leading of horizontal text, 1.2 font sizes, so that three short columns 1.5 font sizes apart were three paragraphs; for vertical text that default is now 1.75, as Chinese and Japanese set vertically leave half an em to an em between columns. On the 1,089 files of the tuning set this changes 3 test files of pdf.js and PDFium and nothing else: in `vertical.pdf` the two columns are one paragraph, in the order pdftotext gives; in `vertical_text.pdf` the vertical word comes after the horizontal line to its right, as in pdftotext; in `pattern_text_rotated_fallback_glyphs.pdf` the second pair of samples is joined as the first pair already was. README ("Paragraphs and reading order") says so.
  - New case in `TestReadingOrder` ("vertical writing": two paragraphs of four columns side by side, and three short columns); both fail on the main branch.
- **Two columns of prose that the page draws row by row, a line of the one and then the line on its baseline in the other, are read as two columns**. Pieces drawn one after the other on one baseline were one line whatever the gap between them: with a gutter under two font sizes the two lines were joined by a space into one garbled sentence, with a wider one into a row of two cells set apart by a tab, read across. Such a region was already looked at as a table and turned down as columns of prose; it is now cut at its gutter, as tables set side by side are, when each of its columns is prose (most of its cells have three words or more, and its text runs on from row to row a third of the time or more), the gutter is wider in every row than any space between the words of a cell, and it runs down more than three rows. A line cut in two no longer keeps the mark of a tab it had before. A page with a table above such columns no longer fails with an internal error: lines cut after the last table of a group were not counted (`findTables`). On the 1,089 files of the tuning set this changes 5 files and no table: in 4 the columns of a page, or a caption beside the text, are read apart (`000168`, `000381`, `000853`, and clipped text in `issue13447`); in `000956`, whose pages each hold two pages side by side, the footers are cut at the gutter: the right one is now a footer where it was a heading and a paragraph, and the left one, "2 Labeling Natural History Specimens", is now taken for a heading on two pages. Not changed: where the gutter is narrower than the font size, the page's interpreter makes one string of the two lines, and they are still read as one. README ("Paragraphs and reading order", Limitations) says so.
  - New cases in `TestReadingOrder` ("two columns drawn row by row", with gutters of 56 and 15 points, and under a table); all fail on the main branch.
- **A small line at the foot of a page that starts with a number is a footnote only where the page sets that number raised**. A small paragraph under the text of a page that started with up to three digits before a capital was taken for a note: the address at the foot of a letter, "100 Main Street, Springfield", became a footnote marked "100" with the text "Main Street, Springfield", and Markdown wrote `[^100]:`. The number must now also stand somewhere on the page raised above the baseline of its line, as the mark of a note is set, where the text refers to the note or at the head of the note itself (so notes referred to from another page are still found). Notes marked with * † ‡ § are found as before. On the 1,089 files of the tuning set this changes 7 files and 12 of 535 footnotes, all lines that are no notes, now paragraphs: two addresses, a running footer ("11 Agricultural Research/July 2008"), lines of notes cut at "47 U.S.C." and "29 U.S.C.", two entries of a botanical key, a column heading of a tax form, numbered 3, three times. No note is lost. README ("Footnotes") says so.
  - New cases in `TestFootnotes` ("not referred to", "the number in the text, not raised", "another number raised"), which fail on the main branch, and "its mark raised at its head". The cases that find a numbered note now draw the text that refers to it.
- **A short paragraph right after a list, set flush with the list's markers, is no longer joined to the last item**. Whether a line was ended on purpose is judged by the room left at its end for the first word of the next line, up to the right edge of the column. That edge was taken from the line's paragraph and the two lines under it; the first line of a list item has no paragraph over it, and an item is no wider than its text, so after a short last item a short line set flush with the markers showed no room and ran on in it: "• a short guide to assembly." took in "Contact us if one is missing.", and a French line of narration after lines of dialogue went into the last of them. For the first line of an item the edge is now also taken from the lines over it in the column that start where the next line starts: the lines of the list and what is over it. On the 1,089 files of the tuning set this changes 3 files: in one a bullet under a numbered item is now a paragraph of its own; in two a line now stands apart from an item whose marker is a telephone area code, "(843) 740-1200", or whose first line has the rest of its text drawn elsewhere. In 3 more only the box of a list item changes: it no longer takes in a line under the item that has no text.
  - New cases in `TestParagraphs` ("a short line after the last item of a list", "a short line after lines of dialogue"; both fail on the main branch) and a guard ("a quotation set in from both sides").
- **XPS: an archive cut before the part that lists its documents, or a package without it, is read: its FixedDocument parts are the documents, in the order the archive stores them.** Writers often store the FixedDocumentSequence last, so a cut archive had lost it, and the whole package was refused with `ErrMalformed`, without a word of text, though whole FixedDocuments and pages came before the cut. Now the parts that the table of content types declares FixedDocuments (by name or by extension), and the parts named `.fdoc`, are read in archive order as the documents a sequence names are, and the document says so in its `input.stream_damaged`: "the part that lists the documents of the sequence is missing; the 2 fixed documents found in the archive are read in the order it stores them" ("the 1 fixed document found in the archive is read" for one). A sound archive without the part is read and said in the same way, as a document the sequence names and the package lacks is. Past 65,536 documents the rest are counted (`limit.exceeded`: "the archive holds N fixed documents more than the 65536 that are read; their pages are not read"). A package with no such part, or whose such parts list no page, is still refused with `ErrMalformed`, and the error says why. doc.go and README say this; doc.go also says that a package without a table of content types is read without it, and that a cut archive's table is read up to the cut.
  - New `TestXPSDocumentListMissing` (a cut archive with the table and without it, a sound archive without the part, past the bound, and the two refusals); it failed on the branch's base.
  - A synthetic XPS document of 453 pages (7.8 MB) cut at 30, 60 and 90 percent of its size was refused; now 187, 362 and all 453 pages are read. The pages the fixed document lists that were past the cut are failed parts ("the document names a page that the package does not have"), and images past the cut are said by their pages, as for any package that lacks them. Cut at 99 percent, past the part that lists the documents, it reads as before.
- **XPS: a package without a table of content types ([Content_Types].xml) says so.** It was read with no warning; it is read as before, by the relationships and references that lead to its parts and by their names, and now has `input.repaired` (information), as go-fast-ooxml says of such a package.
  - New `TestXPSNoContentTypes` (fails on the main branch); a package with the table says nothing of it.
- **A page where tables set side by side cut lines across no longer fails with an internal error.** Lines cut at the gutters of tables side by side (`cutAcross`) were added after the record of which lines tables had taken was sized, so when none of the parts then made a table the record was shorter than the lines, and the page failed with "index out of range" in `takeLines`. The record now covers every line before the lines of tables are taken. Found by `FuzzPage`; both inputs are kept as seeds (`testdata/fuzz/FuzzPage/00f2ffc0b142bf8a` and `f2303593710e3743`), which fail on the main branch.
- **Metadata and the structure of the document are read as the file states them: every stored value is kept once, a date that cannot be read is kept as written, a figure is described once, and a tree the reading repairs says so**.
  - Stored part. Entries of the document information of the file's own making and values of the metadata packet (XMP) that said nothing in words (a number, a date, an identifier, a yes or a no) were left out, and so was a value whose words another value held (`within`): a version number, a page count, a date of the packet, `xmp:MetadataDate`. Each is now kept, once: a value of the packet is left out only where the metadata holds it in the field its property fills (dc:title and the title, dc:creator and the authors, dc:subject and pdf:Keywords and the keywords, dc:description, dc:language, xmp:CreatorTool, pdf:Producer, a date that is the same time in the same zone), where an entry of the document information of the same name gives the same value, or where it is the same value twice in one property. The 21 properties that programs keep for themselves and the document information's `Trapped` were left as they were here; the entry above reads them. `substrings.go` and `FuzzSubstrings`, which served the `within` rule only, are removed. `TestGiven` (in place of `TestMechanical`), `TestMetadataValuesKept`; `TestStoredContent` now has the three values it left out.
  - Dates. A date was read by a parser that took what it could: `2017124` was 1 December 2017, `D:191040521141859` a date in the year 1910, a zone of `+00'112'` 11 minutes; a date it could not read at all was dropped. A date is now read only where it is one (D:YYYYMMDDHHmmSSOHH'mm', of which everything after the year may be missing, and nothing more); one that is not is kept as written in `Metadata.Extra` under the name of its entry in lower case (`creationdate`, `moddate` of the document information; `createdate`, `modifydate` of the packet; `created`, `modified` of an XPS document's core properties), and the document says so with `input.repaired` (info). A note's date (`/M`) that is not a date is given as written in its `date`, with `input.repaired`. `TestUnreadableDatesKept`, `TestXPSUnreadableDates`, `TestNoteDateAsWritten`.
  - XFA data. Rich text (XHTML) was joined with a space between its pieces, and the text an element has beside the elements in it was lost. Rich text now has its white space made one space and a line for each paragraph and line break, and nothing added; text beside elements is a value of its own, where it stands. `TestXFAValuesAsWritten`.
  - Figures. A figure's description (`/Alt`) was the text of every image drawn under it, so a figure of two images gave it twice; with no image blocks (`ImagesNone`) it was lost. It is now the text of the first image drawn under the figure, once; with `ImagesNone` it is kept where that image stands, as a `note` of type `attribute` (`Alt`), as an annotation's `/Contents` is, and a page with nothing else has no `part.image_only`. `TestFigureDescriptionOnce`.
  - Trees repaired. Of page labels out of the order of the pages, only the entries before the first out of order were read, and the pages after it lost their labels without a word; each entry is now read for the page it names, and the document says so (`input.repaired`, info); an entry for a page that an entry before it names is not used, as before, and that is now said with a count (`input.repaired`, warning). A page tree that leads back to itself, lists a page again or has a `/Count` that is not the number of its pages, and an outline that leads back to an entry, were read without a word; each now says so with `input.repaired` and a count. `TestDocumentTreesRepairedSaid`; the test of the bound on pages in `internal/file` now expects the repair said as well as the cut.
  - Visibility expressions. A membership dictionary of optional content with a visibility expression (`/VE`) was judged by its groups and policy (`/OCGs`, `/P`), which ISO 32000-1 8.11.2.2 says the expression overrides. The expression now decides (And, Or, Not, to a depth of 32 and 4,096 steps); one that cannot be read leaves the decision to the groups and the policy, and the page says so with `input.repaired`. README (the reason `hidden`) says so. `TestDisplay` (five cases), `TestVisibilityExpressionUnread`.
  - The tests of the text of the fixtures read their pages only (`pagesOnly`): the LibreOffice fixtures now have a stored part, the dates of their packets.
  - Over the tune set of the public corpus (1,089 files), JSON and Markdown against the main branch: 303 files differ in their JSON and 3 in their Markdown; exit statuses are the same. 282 files gain stored values (626 of the packet, 32 of the document information); 26 keep an unreadable date of the document information as written (26 `CreationDate`, 12 `ModDate`) and 1 the two dates of its packet; 6 files say their page tree was repaired and 1 its page labels; 1 gives 5 dates of notes as written, which were read as other times; the 3 whose Markdown changed (and JSON) give each figure's description once where they gave it two to eight times. Of the 561 held-out files, 141 differ in their JSON, none in their Markdown, and no exit status changed. Instructions per reading (`BenchmarkExtract` 100 and 1,000 pages and `BenchmarkExtractFiles`, one worker, four runs): within the run-to-run spread of the main branch.

- **XPS: a list of documents or of pages that breaks off no longer loses the whole package: the documents and pages it names before the damage are read, and the sound documents after a damaged one.** A FixedDocumentSequence or a FixedDocument whose markup broke off, and a FixedDocument part that could not be opened, refused the whole package with `ErrMalformed`. Now what each list names before the damage is read, a document whose list cannot be read at all has no pages and the others are read, and the document says which lists break off (`input.stream_damaged`: "the part that lists the documents of the sequence cannot be read to its end; the documents it names after the damage are not read", "the list of pages of 1 fixed document cannot be read to its end; ..."). A package whose lists name no page before their damage is still refused. (An archive cut before the part that lists its documents is read too: see the entry above.) doc.go and README now say this exactly.
  - New `TestXPSDamagedLists`; `TestXPSDamaged`'s broken list of pages now expects the page before the damage. Both failed on main.
- **XPS: reading the structure of a document of many pages takes time in proportion to its size.** The page a signature definition's SpotLocation names was looked for over all pages, and the document an outline entry or a link names over all documents, once per location or address: 300,000 locations over 300,000 pages took 24.8 s, 600,000 links over 65,536 documents 17.6 s. The pages and documents are now looked up by their parts in maps built once: 132 ms and 245 ms. The structure is read once per open file and shared by every call (a `sync.Once`), so it is not cut by the context of the call that happens to read it; with the work linear, it no longer needs to be.
  - New `TestXPSStructureCost` (each case bounded at 10 s; failed on main).
- **XPS: the note of a signature definition has the box of the point where its SpotLocation says the signature goes (StartX, StartY).**
  - New `TestXPSSignatureSpot` (failed on main).
- **XPS: text whose fill names a resource not defined where it is used is no longer `no_ink`, and the page says the name is undefined; a resource dictionary of another part that the package lacks is said.** Such a fill was read as no fill, so its text had the reason `no_ink`. It is now a fill whose brush is not known: the text has no reason, and every reference to a resource that names none defined (fill, transformation, geometry, brush) is counted in `input.repaired` ("1 reference to a resource ({StaticResource name}) names none that is defined where it is used: ..."). A remote dictionary that the package does not have gives `input.stream_damaged` ("1 resource dictionary that the page draws on is not in the package; the resources it would define are not read"); one that cannot be opened is said to be damaged.
  - New `TestXPSUnresolvedResource` (failed on main).
- **XPS: text of font size 0, of no stated size or of a malformed one, and text drawn through a transformation past 1e9, is read and no longer dropped.** A Glyphs element with `FontRenderingEmSize` 0 (which the format allows), missing, negative or not a number ("12,5") was passed over, and so was one whose transformation had a number past 1e9 or not a number. Now text of size 0 is read at its origin, as a PDF's is (`size0.pdf`); a missing or malformed size is read as 0 and counted in `input.repaired`; text through a far transformation is read, its boxes bounded at 1e9 points by the layout as a PDF's are, with `limit.exceeded` and a count. `extract.Fixed.Show` places text of size 0 with no advance.
  - New `TestXPSFontSize` and `TestXPSFarTransform` (both failed on main).
- **XPS: of alternate content, the first Choice that requires only XPS or OpenXPS is read, else the Fallback.** Every Choice was passed over for the Fallback, so content that a writer put only in a Choice that this reader understands was lost. The prefixes of `Requires` are looked up in the declarations of the Choice, of the AlternateContent and of the Canvas elements and the FixedPage around them (ECMA-376 Part 3); a Choice that requires an unknown namespace, or nothing, is passed over, and alternate content with nothing understood and no Fallback is still not read.
  - New `TestXPSAlternateChoice` (failed on main).
- **XPS: an image that the package lacks, or one outside it, is an image block with its place and what the file says it shows.** Such a path gave no block, and its HelpText was lost. Now it is an image block with an empty image (no ID, no bytes), the box of the path and its HelpText or Name; a part the package lacks is said by the page (`input.stream_damaged`), an image outside the package by the document (`input.external_reference`, as before).
  - New `TestXPSImagesNotInPackage` (failed on main).
- **XPS: an outline title or a core property cut at 64 KiB says so, and an outline level out of range is said.** Titles and core-property values longer than 65,536 bytes were cut silently; now with `limit.exceeded` and a count. An OutlineLevel above 64, a fraction, or one that is not a number was read as 64, the whole number below or 1 without a word; now with `input.repaired` and a count.
  - New `TestXPSOutlineBounds` and `TestXPSLongProperty` (both failed on main). `TestXPSSharedFontsWorkers` now spreads its 100 KiB of properties over three properties, each under 64 KiB, so that it still tests what it did.
- **XPS: the opacity of a Path counts for the text of its visual brush, and a `ContextColor` of alpha 0 is transparent.** Text in the visual brush of a path of opacity 0 was not `no_ink`, and neither was text filled with `ContextColor profile 0,...`; both are now, as a fill of `#00rrggbb` is.
  - New `TestXPSPathOpacityVisual` and `TestXPSContextColor` (both failed on main).
- **XPS: a page that states no valid width or height is read as US Letter for what it lacks, and says so.** A page without a width or a height above 0 was read as 816 by 1056 units, both replaced even when one was stated, without a word. Now only the missing one is replaced, and the page says which (`input.repaired`: "the page states no height that is a number above 0 (Height): it is read as 1056 units high (792 points)").
  - New `TestXPSPageSize` (failed on main).
- **XPS: the `input.repaired` and `input.stream_damaged` of a page, and the `input.stream_damaged` of the document, are each one warning, their messages joined (go-fast-core's rule: a shared code once per part or document).** The document said each kind of damage (pieces of parts, the outline, relationships, core properties, signature definitions, documents missing) in a warning of its own; the page's new messages above join the warning of their code that the page has.

- **Fonts: a CMap range whose two codes differ in length is read, and every entry of a font's CMaps that breaks the rules is said with `input.repaired`** A ToUnicode `bfrange` such as `<0041> <5A> <0041>`, or a `cidrange` of an encoding CMap, whose first and last codes are written with different numbers of bytes was dropped without a word, and its codes came out as U+FFFD with only `text.unmapped_glyphs`. It is now read by the values of its codes, as codes of the longer length, as pdftotext reads it ("BAD aa" where three U+FFFD and "aa" were read). What else breaks the rules of CMaps is counted too: a text that is not well-formed UTF-16 (an odd number of bytes, half a surrogate pair), read as before, and an entry that cannot be read at all (a code that is no string of 1 to 4 bytes, a range that ends before it starts, a text that is neither a string nor a known glyph name, a CID that is no number, more texts than a range has codes, an entry cut short by a keyword, a codespace range whose ends differ in length), left out as before. Each CMap that has any says so in one document warning, `input.repaired` at severity warning, naming the font by its object number and giving each count ("the ToUnicode CMap of the font of object 4 breaks the rules of CMaps: 1 range whose two codes differ in length, read by the values of its codes"). The package documentation (Warnings) says so.
- **Fonts: Adobe's CMaps whose codes are UTF-8 are read as UTF-8, and an encoding this library does not know is said with `input.repaired`** A composite font whose encoding is `UniJIS-UTF8-H`, `UniGB-UTF8-H`, `UniCNS-UTF8-H`, `UniKS-UTF8-H` (or their `-V` forms, or any other CMap with UTF8 in its name) had its codes read as two bytes each, giving U+FFFD; they are now read as UTF-8 ("日本A", as pdftotext reads it), and for those eight their CIDs, and with them their widths, are those that the CMaps of the same name with UTF16 (built in) give the characters: Adobe's UTF-8 and UTF-16 CMaps of the four collections map every character to the same CID (checked against Adobe's cmap-resources, 87,990 mappings). A font whose encoding names a CMap this library does not have, an embedded CMap without codespace ranges that uses no CMap this library has, or no encoding, still has its codes read as two bytes each, or by the codespace ranges of its ToUnicode CMap, and now says so with `input.repaired` at severity warning ("the font of object 2 names /Foo-H as its encoding, a CMap this library does not have; its codes were read as two bytes each"). The comments that said the tables of the legacy CMaps are not carried are corrected: cjk.bin has 64 of them.
- **Fonts: the width of a CID is found in `/W` however many entries come between it and its range** The lookup looked back only four ranges from the last one starting at or before the CID, so a CID inside a wide range that five narrower ones followed got `/DW`: a false space in "AB CD" and a wrong box. The ranges are now made disjoint once, when the font is read, and a width is one binary search. Of two ranges that hold a CID, the one that starts at the greater CID gives its width, whatever their order in `/W`, and of two that start at the same CID the later: what the lookup gave before wherever it found a range. A nest of ranges costs at most twice its entries.
  - New tests: `TestCMapRangeOfTwoLengths`, `TestUTF8EncodingCMap` and `TestCIDWidthsPastFourRanges` (the three repros of the review, end to end; all three fail on the main branch), and in internal/font `TestCMapRangeCodeLengths`, `TestCMapDamageCounted`, `TestPredefinedCMapsWellFormed` (the 72 built-in CMaps count no damage), `TestCMapWarnings`, `TestUTF8CMaps`, `TestUnknownCMapWarned`, `TestCIDWidthsAnyOrder` (against a direct reading of the rule over 300 random `/W` arrays) and `TestCIDWidthsNested`. `TestCMapDamage` expects the mismatched range read and counted. `FuzzCMap` and `FuzzFont` have seeds of these, and `FuzzFont` checks that the ranges of widths are sorted and disjoint.
  - Over the public corpus's tune set (1,089 files) and held-out set (561, by hash), JSON and Markdown against the main branch, 0 files missing: Markdown the same for every file; the JSON of 8 tune files and 4 held-out files differs, each only by the new CMap warnings (the same once they are removed). Of the tune files, 6 have identity ToUnicode CMaps whose ranges `<D800> <D8FF> <D800>` to `<DF00> <DFFF> <DF00>` give each code half a surrogate pair ("8 texts that are not well-formed UTF-16"), 1 (issue18099_reduced) a range whose text is the single byte `<00>`, and 1 (issue11922_reduced) the range `<0000> <FFFFFFFF> <>`, now read, whose codes have no text either way. No file of the corpus names an encoding this library does not know, and no width changed. Instructions over every eighth file of the tune set (137), the least of five readings, one worker, two runs: 1.3317 and 1.3349 billion against 1.3309 and 1.3355 billion on the main branch, within the machine's noise; the text of 200,000 two-byte codes of a composite font takes 7 to 8% fewer (80.1 against 87.2 million with 3 ranges of widths, 99.8 against 107.3 million with 400).
- **Fonts: two more things the CMaps of a font hold are said, not passed over.** A range of several codes whose text is empty (`<0050> <0052> <>`), whose text cannot be counted up from code to code, is counted in the CMap's `input.repaired` warning ("1 range whose text is empty, read as giving each of its codes no text"); each of its codes is read with no text, as before. A CMap keeps 256 codespace ranges, and those past them were left out with no warning; they are now counted, and the page gives `limit.exceeded` with their number ("codespace ranges of CMaps past 256 were not read ... (44 ranges)"). New tests: `TestCMapBoundsAndEmptyRanges` (end to end; fails on the main branch), `TestCodespaceRangesPastTheCap`, and a case of `TestCMapDamageCounted`. Over the tune set and the held-out set, JSON and Markdown, against this branch before the change: only issue11922_reduced, whose range `<0000> <FFFFFFFF> <>` is now counted in its CMap's warning, differs.
- **Chains of actions and lists of form fields that name the same object many times are read in time and memory that follow the file**.
  - An action whose list of next actions (`/Next`) names one object twice, as `6 0 R` naming `[6 0 R 6 0 R]`, was looked at once for each path through the chain: twice as often at each of the 32 levels a chain may have, so a file of 690 bytes did not end, and a list of next actions that is an object of its own did the same through the actions written in it. Each action object, and each such list, is now looked at once for a page, for its annotations and for the document; what it does is the same each time, and the warnings and stored scripts of real files are the same as before. The bounds on a chain, 32 levels and the first 32 of one list, now say what they leave out, with `limit.exceeded` and a count; they cut it without a word. `TestActionChainsAreWalkedOnce`, `TestActionChainCutIsReported`.
  - A form field put all of its kids on the walk before any was checked against those already met, so fields that all named one list of kids put the whole list on the walk again for each: 50,000 fields naming one list took more than 2 GiB. A field is now put on the walk once, the first time a list names it, and a list of kids that is an object of its own is read once, also to tell whether a field has kids; 100,000 fields naming one list of 100,000 had it parsed again for each once the cache of parsed objects let it go. Both walks of the form, for its actions and for the values no page shows, are held. A field that two lists of kids name is now named from the list that first puts it on the walk; it was named from the one that put it there last before it was read. `TestSharedFieldKidsAreWalkedOnce`.

- **A page whose content stream the limit on decoded bytes cuts keeps the text before the cut**. The stream took all that was left of the page's limit before it was read, and every font was then refused, those that decode nothing included (the standard 14, and fonts whose program is read only where their text needs it), so the page had no text at all; the warnings said that "the rest" was not read and the page was given `part.no_text`. A font that decodes nothing now takes no room and is used; one that decodes anything is still not loaded once the page has used its limit, and its warning says so with its size and the limit. The warning of a cut content stream gives the bytes read and which limit cut it (what was left of the page's limit, or the limit on one stream), and a page that a limit cut is no longer said to have no text or only images. Pages within their limits read as before: the tune set and held-out files are the same, JSON and Markdown. `TestDecodeCutKeepsTheTextBefore`.
- **XPS: a resource dictionary of another part that a page draws on, nested deeper than 512 elements, is no longer said to be damaged, and its text is read** Such a dictionary was scanned with a bound of 512 elements on nesting and no way past it: one nested deeper stopped there, with `input.stream_damaged` "the markup of a resource dictionary that the page draws on is damaged; the resources after the damage are not read", and the text of the visuals of its brushes from there on, with the resources after them, was lost. It is now scanned as the page is, with `DeepNames`: the elements past the bound are given as elements, their end tags counted and not matched, counted in the scanner's `limit.exceeded`, and the dictionary is read to its end; the canvases of its brushes' visuals nested past 255 are read without recursion, as those of the page are, in the page's `limit.exceeded` of them. A dictionary nested a million elements deep is read with under 1 MB allocated. README (XPS, "Nesting") says so.
  - New `TestXPSDepthRemoteDictionary` (a brush's visual nested 300, 600 and 100,000 canvases deep in a dictionary of its own: its text and the resource after it read, the warnings counted, nothing said damaged) and a fourth shape in `TestXPSDepthHostile` (a dictionary of its own a million elements deep). Both fail on the main branch. New fuzz target `FuzzXPSDictionary` (a dictionary of its own that two pages draw on, read with one worker and with four), with seeds nested past the bounds; it is in `.github/fuzz-targets.txt`.
  - Over the public corpus's tune set and the shared corpus's XPS files (1,100 dev files, 564 held-out: 1,089 and 561 PDF files, 11 and 3 XPS), JSON and Markdown against the main branch, 0 files missing: every file byte for byte the same, exit statuses and messages too (the held-out files by hash). Instructions, the least of five readings of each file, one worker, the collector off, two runs: over the 11 dev XPS files 6.1628 to 6.1629 billion against 6.1632 billion on the main branch, and over every eighth file of the tune set (137) 1.3302 to 1.3305 billion against 1.3304 to 1.3305 billion, within the machine's noise.

- **XPS: the text of Canvas elements nested deeper than the reader's bound is read, and a page nested deeper than 512 elements is no longer said to be damaged; pins go-fast-core v0.7.1, which adds `xmlscan.Options.DeepNames`** A Canvas nested more than 255 deep (or the visual of a brush that deep) was passed over with what it held, its text lost, with `limit.exceeded` "the page nests Canvas elements more than 255 deep; what is nested deeper is not read". It is now read, with all it holds, without recursion: the text of each Glyphs element in it is read as any is, placed as the Canvas around the bound places what it holds; the transforms, clips, opacity, names and links of the canvases and brushes in it are not applied, its paths draw nothing, its resources are not read, and of its alternate content the fallbacks are read. Alternate content nested more than 256 deep, read by recursion and bounded by nothing but the scanner, is read so too. The page says how many elements were read so, in a `limit.exceeded` of its own. A page was scanned with a bound of 512 elements on nesting and no way past it: a page nested deeper stopped there, with `input.stream_damaged` "the markup of the page is damaged at byte N; what follows it is not read", and everything after it on the page was lost. Pages are now scanned with `DeepNames`, which gives elements past the bound as elements, their end tags counted and not matched, counted in the scanner's `limit.exceeded`; the page is read to its end. Neither the stack nor the memory a reading takes grows with the depth: a page nested a million elements deep (canvases, visuals of brushes, alternate content) is read with under 1 MB allocated. README (XPS, "Nesting") and SECURITY.md say so.
  - The scanner's two new counts of what its bound cuts (`Stats.DeepNamed`, `Stats.DeepBindings`) are carried with the others in the warnings of the XML read in a PDF (`xmlScanCuts`), with go-fast-core's messages, as `TestXMLScanCutsAll` asks; that reading does not set `DeepNames`, so they stay 0 there.
  - `TestXPSDepth` now holds the new behaviour (it held that the text was lost): 300, 600 and 100,000 nested canvases, their text read and the warnings counted, nothing said damaged; alternate content 300 deep, its fallback read. New `TestXPSDepthHostile` (a million elements deep in three shapes, a ceiling of 16 MB allocated); `FuzzXPSPage` has two seeds nested past the bounds. Both tests fail on the main branch.
  - Over the public corpus's tune set and the shared corpus's XPS files (1,100 dev files, 564 held-out: 1,089 and 561 PDF files, 11 and 3 XPS), JSON and Markdown against the main branch, 0 files missing: every file byte for byte the same, exit statuses too (the held-out files by hash).
- **Pins go-fast-core v0.7.0 (from v0.6.6): reading allocates a little less, and the output is unchanged.** v0.7.0 makes `Location.Chars` and `CharsLength` `uint32`, not `int64`, so that a `Block` is 248 bytes again, not 256: an object of more than 512 bytes that holds pointers carries an 8-byte header inside its size class, so from 256 bytes every array of a `[]Block` grown by append from 3 blocks up took the next size class (go-fast-core: 10 to 20 percent more bytes for such arrays). This library does not name the two fields; the JSON and schema 0.4 are unchanged. Measured with one worker, the collector held off, each file's least of 15 readings (5 rounds of 3; a round of 3 alone varied by up to a few percent from one run to the next), in MB of 10^6 bytes: over the tune set of the public corpus (1,089 files), the 33 files of `testdata/corpus.json` on disk (of 39) and the shared corpus's 15 development PDF and XPS files, 1,230.11 MB allocated where it was 1,232.05 (0.2% less; 339 files less, 15 more), and 7 allocations more. Over the same files and the held-out files (561 of the public corpus, 3 of the shared corpus), JSON with default options, against the main branch: byte for byte the same, exit statuses and messages too, the held-out files compared by hash.
- **Pins go-fast-core v0.6.6 (from v0.6.5): reading allocates a little less, and the output is unchanged.** v0.6.6 declares the fields of `Block`, `Span` and `Part` in the order that leaves the least padding: a `Block` takes 256 bytes where it took 264, a `Span` 56 where it took 64, and a `Part` 112 where it took 120; go-fast-core measured 0.03 percent fewer bytes allocated over every fourth file of the tune set (273). core's `AppendJSON` and `JSONWriter`, which the command writes with, write the keys in the order of the schema as before; `encoding/json` on a document now gives the same keys and values in another order. v0.6.6 also adds the stored kind `master`, which this library does not give. Over the public corpus (1,089 tune files, 561 held out), the 33 files of `testdata/corpus.json` on disk (of 39) and the shared corpus's PDF and XPS files (15 development, 3 held out), JSON with default options, against the main branch: byte for byte the same, exit statuses and messages too, the held-out files compared by hash.
- Pins go-fast-core v0.6.5, which the entry below uses. Its `inflate.Decompressor` no longer puts a buffer too small for the member it read back in its pool, where every larger stream taken from the pool then allocated a buffer of its own; the output is unchanged (the corpus check below).
- **Every place on a page has the page's label: `Loc.PageLabel` (JSON `page_label`, go-fast-core v0.6.5), the page a reader cites, so that one field gives the printed page in every format.** Where the file states page labels (`/PageLabels`), each block of a page, each row of a table (`Table.RowLocs`) and a file attached to the page (its `Source.Origin.Loc`) carry the page's label (`xii`, `A-7`): the label that was already the part's `Name`, which stays as it was. It is given also where the label is the page's number (a range in digits from 1), which `Name` leaves out: the file states it, and a page with a label is told from one without. A page the file labels with nothing (a range with no style and no prefix), and every page of a file with no page labels, gives none. A label longer than 256 bytes (`maxPageLabelBytes`, as go-fast-html bounds an e-book's), which would be written again with every block, is the part's `Name` only, and the page says so with `limit.exceeded` (severity error): "the page's label is longer than 256 bytes and is not given as the page label of the blocks on the page (N bytes)"; a cut label would name another page. The label is counted against the limit on text with its block, as an anchor is. XPS states no page labels (a `PageContent` gives its page's part, size and link targets; a page is numbered by its place in the document), so its pages have none. `TestPageLabelOnEveryPlace` (Roman numerals, digits that are the page's numbers, digits with a prefix; every block, a table's rows and an attached file, with 1 and 4 workers; the JSON and the places of `-loc-markers`; none without page labels) and `TestPageLabelTooLong` (255 and 256 bytes of prefix) fail on the main branch.
  - Over the tune set of the public corpus (1,089 files) and the shared corpus's 15 dev PDF and XPS files, against the main branch: 76 files gain `page_label`, and nothing else changes in their JSON, with spans or without, nor in their Markdown; the other 1,028 are byte for byte the same, as is every exit status and message. The JSON (default options) of the 1,104 files grows from 57,919,542 to 58,986,840 bytes (+1,067,298, +1.84%): 29,020 blocks and 3,778 rows of tables gain a label, 28,433 of those blocks one that is their page's number (65 of the 76 files label every page by its number). Of the 564 held-out files, 31 differ by `page_label` alone and 533 are the same.
  - Cost, measured by the instructions counted in user space for reading the 1,104 dev files above once with one worker, with the garbage collector off (`GOGC=off`, `GOMAXPROCS=1`), the least of 5 runs: 22,824.3 million before and 22,830.3 million after (+0.03%); writing their JSON, 605.7 million and 611.3 million (+0.93%, for the bytes added).
- **Reading a page allocates less: what reading the pages in page order (v0.13.0) added to each page is taken out.** The output is unchanged. The nightly job had found the benchmarks with one worker up to 14.7% slower in processor time than `bench/BASE`, most of it in the garbage collector: v0.13.0 measured its cost with the collector off.
  - PDF: a page is read through a view of the file without a copy of the page: `Page.Dict` and `Page.Resources` (internal) take the file to read through. The view is one allocation of 208 bytes, where the view and the copy were 384.
  - The state that a goroutine keeps from page to page holds the reader of XPS pages, which is 2.5 KB, behind a pointer made for the first XPS page: it was allocated with every document, a PDF too. XPS: a page no longer allocates that state of its own besides the one it is given, and what reading a page gives (`xps.PageInfo`, the results of the interpreter and of the layout) is made afresh for each page in that state, where it was allocated for each page.
  - A page is read into one `pageOut` for the document (and one for each worker), where the page and the loop over the pages allocated one each. `TestBudgets` gives 265 allocations for the one page of `layout-cols2-firefox` (266 before).
  - XPS: the fonts that `Document.Settle` gives a page are a slice in the order of their parts, where they were a map.
  - Tests: the seeds of `FuzzXMLScanMarkup` (370 KB) are made when asked for. Held in a variable of the package, they stayed on the heap of every benchmark of the package: with the collector's least heap of 4 MB, it ran a fifth more often there: 1,251 collections for 20,000 readings of `multilingual` at `099466d`, the tree of the last nightly job that passed, 1,530 before this change, 1,308 with this alone and 1,266 with all of it. This was most of what the benchmarks of one page had lost.
  - Measured against `099466d` with one worker and `GOMAXPROCS=4`, the collector on, the least of 5 rounds in turns: bytes per reading -0.1% (`multilingual`) to -16.0% (XPS, 100 pages), where they were +2.8% to +12.6% before this change; allocations -4.9% to +1.4% (+0.7% to +5.1%); instructions +0.2% to +1.2% (+0.7% to +1.8%); processor time -0.8% to +3.4% (+2.3% to +9.8%). What is left is the bookkeeping that makes the output the same for any number of workers: a view and its log for each page and for each thing read once for the file, an object kept with the object stream it is in and what was found wrong with it (16 bytes more each), and, for XPS, the fonts of each page checked in page order.
  - Over the tune set of the public corpus (1,089 files), the shared corpus's 15 dev PDF and XPS files and the 81 PDF and XPS files of `testdata`, the output (JSON, JSON with spans, Markdown) is the same as before, with 1 worker and with 8, and the same with 1 as with 8; so are the hashes of the output of the held-out files (564).
- **PDF and XPS: tables found side by side by how their text lines up no longer share lines, and no longer lose text or hold it twice, where a line does not run through them from left to right.** Such tables are read as one region first, and a line with text in two of them is cut where its text passes to the next, so that each table has its own lines. The cut was looked for only where the segment before along the row (a segment is the text between two wide spaces) was of the same line and in another table. That holds for a line drawn from left to right by itself, and not in two cases. Where a row is two lines on one baseline that are not joined into one (set in sizes more than 15% apart, or one drawn over the other) and their segments alternate along it, a name, a time, a name, a time, neither line was cut: each table took the whole lines, so the boxes of the tables covered the others and `Page.Lines` gave the same lines to more than one table, and where the part of the region past the first table was not then read as a table, the text of the lines there was in no block. Where a line's pieces go back along it (a segment starts where its last piece starts, if the page draws that piece behind the one before), a line was cut at the wrong piece: text that a table's cells held was in the line of a paragraph too. Each line's segments are now taken in the order of its pieces, and the line is cut wherever its text passes to another table, so that each part is in one table only. `FuzzPage` found both, the first in the nightly runs of 2026-12-09 and 2026-12-10 (three inputs now in `testdata/fuzz/FuzzPage`); they were there since tables were found by how their text lines up (#36). `TestTablesSideBySideInTwoPasses` reads three tables side by side whose names are set in 10 points and drawn first, and whose times are set in 12 points and drawn after; it fails before the change, as do the three inputs. Over the tune set of the public corpus (1,089 files), the shared corpus's 15 dev PDF and XPS files and the 33 files of `testdata/corpus.json` on this machine, the output (JSON, JSON with spans, Markdown, one worker) is unchanged, as are the hashes of the output of the held-out files (564).
- Tests: the files of the public corpus are in one tree per set in the cache, `dev/<source>/` for the tune set and `heldout/<source>/` for the held-out set, in place of `<source>/`, so that listing the tune set's files never shows a held-out file's name. The manifest and the baseline are unchanged: a file's name is its path below its set's tree. `testdata/fetch.sh` puts each file in the tree of the set its hash gives (the manifest's rule), and moves a source fetched before into the two trees without fetching it again. The files of the soak test stay in `soak-*`. The tests and `bench/compare` read the files from their trees. `TestAgainstPyMuPDF` reads the cache named by `GOFASTPDF_CACHE` as the other tests do, and counts its held-out files under 95% without naming them.

## v0.13.0 (2026-12-10)

- Pins go-fast-core v0.6.4 (v0.6.3, v0.6.2 and v0.6.1 before it), which the entries below use.
- **PDF: where `Limits.MaxDecodedBytes` and `Limits.MaxTextBytes` cut a document, the output no longer depends on the number of workers or on when each page is read.** It did in two ways.
  - An object stream was counted against the limit on decoded bytes when it was first decoded, by whichever worker came to it first, and decoded no further than what was left at that moment; past it, objects were not read. So near the limit which objects a page got (its fonts, say), what the document said of them and where it was cut followed the order in which the workers read. An object stream is now decoded whole, as far as the limit for one stream, the same way whoever decodes it, and counted whole and once, with the first page in page order that uses it; a page whose object streams do not fit what is left ends the document before it, as its content does, where it was kept with the objects not read (`pdf.object_unreadable`). What is read for no page (the outline, the metadata) counts an object stream when it first uses one, and one that does not fit what is left then is not read, where it was read in part. The first page of a document that is not attached to another is read, as before, as far as what is left goes, counting only the object streams not counted before. What pages share and is read once for the file (a font, the structure tree and its order, the named destinations, the optional content, the scan of a file whose cross-reference data is wrong) is read through a view of the file that notes what it decoded, warned of and cut, and that is done to the document with the first page in page order that uses it. A named destination is looked up along the path of the name tree every time, and in the whole tree only where that does not find it: once a name had sent the reading through the whole tree, the names after it were looked up only in what that reading kept, which differs in a tree whose ranges are wrong or that names a destination twice, and so depended on which page asked first.
  - The pages after the one where a limit ends the document, which other workers were already reading, added to the document what they reported: their warnings (counted in `N more warnings with this code are not listed`), the files they attach, the places they hold that are meant to run or point outside the file. What a page reports is now added only when the page is handed on in page order, so that such pages add nothing. With the limit on text, `TestTextLimitIsSharedWithAttachedFiles` ("the pages take all of it") lists the two files that the catalog and the first page attach, where it listed the file the second page attaches too, though nothing of that page is in the document.
  - `TestPDFSharedObjectStreamsWorkers` reads 24 pages whose fonts are in object streams of 64 KiB, one shared by every page and one by each two pages, with an object that its stream does not hold, 50 times each with 1, 2, 4 and 8 workers, under -race, with four limits: all of it within it, a limit on decoded bytes that ends the document after some pages, one that ends it at the first, and a limit on text that cuts the second page; it requires the output of one worker every time. Before the change, the output with the limit on text differs from that of one worker in some readings with 2, 4 or 8 workers, and the limits on decoded bytes keep all 24 pages and 6, the pages past the first ones reading their fonts as not decoded.
  - Over the tune set of the public corpus (1,089 files), the shared corpus's 15 dev PDF and XPS files and the 39 files of `testdata/corpus.json`, the output at the default limits is unchanged, as are the hashes of the output of the held-out files (564). Read 20 times each with 1 and 4 workers at limits on decoded bytes of 4 KiB to 4 MiB (4, 16, 32, 64, 128, 256 and 512 KiB, 1 and 4 MiB) and on text of 16 KiB to 4 MiB, every file now gives one output at every limit, the same with 1 and 4 workers; before, 13 dev files and 5 held-out ones gave more than one with 4 workers at one limit or more. Against one worker before the change, the output changes at limits on decoded bytes of 4 KiB to 512 KiB, in 79, 29, 18, 11, 3, 1 and 1 dev files (37, 8, 6, 1, 1, 1 and 0 held-out), and at 1 MiB and above in none; of the 79 at 4 KiB, 15 end at an earlier page, 6 keep their pages with less text, 5 have more text (an object stream that does not fit is no longer decoded in part, which leaves the first page the room it took), and 53 have the same pages and text, 48 of them with other warnings (where the limit is said, the objects not read, and the `limit.exceeded` of an object stream cut at the limit for one stream, which is the limit itself there). The text limits change 1 held-out file at 16 KiB and no other.
  - A view is one allocation for each page read and for each thing read once for the file: `TestBudgets` gives 266 allocations for the one page of `layout-cols2-firefox` (264 before), and its budget is 268.
  - Cost, measured by the instructions counted in user space for reading the 1,143 dev files above once with one worker, with the garbage collector off (`GOGC=off`), the least of 5 runs: 23,093.5 million before and 23,157.5 million after with `GOMAXPROCS=1` (+0.28%), 23,113.9 and 23,178.1 million with `GOMAXPROCS=4` (+0.28%). The benchmarks with one worker, the least of 5, `GOGC=off`: +0.33% to +0.46% for the synthetic documents of 10 to 1,000 pages, +0.09% to +0.63% for the two manuals, +0.13% and +1.22% for the fixtures `multilingual` and `english` (three pages; +0.47% and +0.59% with `GOMAXPROCS=4`), and none for XPS. The time on the clock for reading those files five times over with 4 workers, 11 runs each: a median of 4.239 s after and 4.207 s before (+0.8%), on a shared machine.
- **XPS: which fonts the bounds on a document's fonts leave out no longer depends on the number of workers or on when each page is read, and a page with such fonts says so with `limit.exceeded`.** A document keeps at most 4,096 font parts and 256 MiB of fonts. The pages read side by side took them first come, first served, so past a bound the fonts left out, and the pages whose text was placed by the advances they state (`xps.font_unreadable`, a warning, and nothing more), changed from one reading to the next. They are now decided in the order of the pages, as `Limits.MaxDecodedBytes` is: the fonts of the first page, in the order it first names them, then those of the next page that no page before it named, and so on. As the document is put together in page order, each page's fonts are checked against that order, and a page given others is read again with them. A page read by itself (`Page`) is given its fonts as the first page of a document is. Each page with fonts left out now has `limit.exceeded`, an error, with their count (`fonts of a page past the bounds on the fonts of a document (4096 font parts, 4096 faces, 256 MiB of programs and faces kept), or with a table past the first 32 MiB of a longer program, were not read; ...`), besides `xps.font_unreadable`.
  - The names of fonts that cannot be read (a part the package lacks) were kept for the document, 4,096 of them, by whichever page named one first; past them one font stood for the rest. Two pieces of text at the same point in two such fonts are one piece or two by whether their fonts are one, so this too changed with the workers. They are now kept for each page, 64 names, and past them one font stands for the rest of that page's. A font part the package does not have no longer takes one of the 4,096. A page names at most 4,096 fonts; the text set in fonts past them is placed by the advances the page states, with `limit.exceeded` (`fonts a page names past 4096 were not looked up; ...`).
  - Fixed with it, the memory of fonts. The faces of a font (each font of a collection, a TTC, is one) were not counted against the 256 MiB, and each kept whole copies of its `hmtx`, `vmtx` and `cmap` tables, which can be up to the 32 MiB of a program each and can overlap: a crafted collection of 1 MiB with 64 faces held 193 MiB, and 4,096 faces could hold far more than the machine has. A face now keeps only what it reads: the advances as far as the font says it has glyphs, the two subtables of the cmap it looks characters up in as far as their own counts reach, and the character of each glyph. What it keeps, with the face itself, is counted with the programs against the 256 MiB, and a face past it is left out as a font past a bound is. A subtable of format 12 that says it has more than 1,114,112 groups (one for each character, more than one can have) is read to that many, and the page says so with `input.repaired`. A program was read whole into memory and cut at 32 MiB after; it is now read to 32 MiB and one byte at most, and no further than one byte past `Limits.MaxDecodedBytes`. A face of a program longer than 32 MiB is used where every table it reads lies in the first 32 MiB, and otherwise is left out with `limit.exceeded`, where its tables were used as cut. SECURITY.md gives the memory of fonts at most: 256 MiB that the document keeps; for a reading whose fonts pass a bound, at most 256 MiB more that the order of the pages gives and the document does not keep, until the reading ends; and, for each worker, less than 59.7 MiB (a program of 32 MiB and one byte, a face of 27,551,881 bytes, the 65 fonts of names that cannot be read, and less than 1 MiB while a face lists its characters).
  - No XPS file of the corpora comes near a bound: of the shared corpus's 11 dev XPS files, 1,600 damaged copies of them and the 3 held-out ones, the most is 20 font parts and faces, 1.66 MB of programs, and 1 name of a font that cannot be read on a page. Over the tune set of the public corpus (1,089 files), the shared corpus's 15 dev PDF and XPS files and the 39 files of `testdata/corpus.json`, the output (JSON, JSON with spans, Markdown) is unchanged, as are the hashes of the output of the held-out files (564). Read 20 times each with 1 and 4 workers at limits on decoded bytes of 4 KiB to 4 MiB and on text of 16 KiB to 4 MiB, the 11 dev and 3 held-out XPS files give one output each at every limit, the same as before; with the bounds on fonts lowered to 3 font parts, 3 faces and 256 KiB, one output each too.
  - `TestXPSFontCaps` reaches each bound (font parts, faces, bytes, fonts of a page, names of fonts that cannot be read) with bounds lowered for the test, and reads each document 50 times with 1, 2, 4 and 8 workers under -race, requiring the output of one worker every time and `limit.exceeded` and `xps.font_unreadable` on every page with a font left out; it fails before the change at each bound but that on fonts of a page, which is new. `TestXPSFontCapsPage` holds that `Page` gives a page as a reading of the document does for the first, and the same before and after one. `TestFacesCounted` reads a collection of 64 faces whose tables overlap in 1 MiB and holds that the memory it keeps is what it counts, within the bound (it held 202,851,856 bytes before); `TestLongProgram` and `TestXPSCmapGroups` the program longer than 32 MiB and the subtable of too many groups.
  - Cost, measured as above (the 11 dev XPS files, one worker, `GOGC=off`, the least of 5 runs): 6,178.8 million instructions before and 6,177.3 million after with `GOMAXPROCS=1` (-0.02%), 6,177.5 and 6,179.8 million with `GOMAXPROCS=4` (+0.04%).
- **What go-fast-core v0.6.4 changes here: a document type declaration in the table of content types or a relationships part of an XPS document no longer stops the package, and one whose identifier holds a `<` is read to its end.**
  - XPS: go-fast-core's package reads the table of content types and the relationships parts itself, and stopped at a declaration with an internal subset (`ErrDTD`): in the table it refused the document (`ErrMalformed`), in the relationships of the package too, and in the relationships of a fixed document it lost the outline and the signature definitions they name, with nothing said (the error was dropped, below). Such a part is now read on after the declaration, which is passed over as in the other parts: nothing it declares is read or acted on. The package counts them (`Package.Doctypes`), part by part (`Package.SetDoctypesFunc`), and the document's one `input.repaired`, a warning, adds them to those passed over in the parts this library reads, each part once: a part that both read (one a made-up package names as a page too) counts with the most either counted. The words are go-fast-core's `xmlscan.InternalSubsetMessage`, the same as before (this library's own copy of them, `doctypesMessage`, and of `xmlscan.InternalSubset` are gone; the metadata packet and XFA forms use core's too).
  - A declaration with a quoted literal that holds a `<`, which XML allows (`<!DOCTYPE x SYSTEM "a<b>" [...]>`), was ended at the `<` by the scanner with `Markup`, which reads the parts of an XPS document (since the change below), the metadata packet and the packets of an XFA form, and the rest of it read as markup: a page was read to it, with `input.stream_damaged`, and a packet lost what followed it. It is now read to its closing quote and passed over (D9).
  - Without `Markup` the scanner now passes over a declaration out of place itself and counts one with an internal subset in `Stats.InternalSubsets`. Every part and packet this library reads itself is read with `Markup`, where such a declaration is a token it counts, and the scanner counts none there: nothing is added from that count, and nothing is counted twice.
- **XPS: no error in reading a part is dropped.** An error in reading the relationships of a fixed document was dropped: what they named (the outline, the signature definitions) was not read, and nothing was said. They are now read to the error, what they name before it is kept, and the document says how many fixed documents' relationships break off (`input.stream_damaged`, a warning: `the relationships of 1 fixed document cannot be read to their end; an outline or signature definitions named after the damage are not read`) or are cut by `Limits.MaxDecodedBytes` (`limit.exceeded`, an error, in core's words: `...; the relationships of 1 fixed document are read as far as the limit goes; an outline or signature definitions named after that are not read`). Every other place the package's error was looked at was gone over, and the same done:
  - The relationships of a page, which name its story fragments: damage before they name them was dropped. The page now says `the relationships of the page cannot be read to their end; story fragments named after the damage are not read` (`input.stream_damaged`, a warning).
  - The core properties: damage, or the limit, cut them with nothing said. The document now says `the part that holds the core properties of the document is damaged; the properties after the damage are not read` (`input.stream_damaged`), or, cut by the limit, `limit.exceeded`: `...; the core properties of the document are read as far as the limit goes; the properties after that are not read`.
  - The outline and the signature definitions cut by the limit were said to be damaged (`input.stream_damaged`, a warning). They are now `limit.exceeded`, an error: `...; the outline of the document is read as far as the limit goes; the entries after that are not read`, `...; the signature definitions of the document are read as far as the limit goes; what stands after that is not read`. The story fragments of a page cut by the limit were said to be damaged beside the page's own `limit.exceeded`, which now says it alone.
  - Not changed: a font part that cannot be read is said by `xps.font_unreadable`, and an image's data by the page's `image.unsupported_encoding`. The size of an image: below (D13).
  - Over the 11 dev XPS files of the shared corpus read with a limit on decoded bytes of 4 KiB, 2 change: `tika-testPPT.xps` gains the `limit.exceeded` of its core properties, and the page of `tika-testXPS_various.xps` that the limit ends the document at no longer says its story fragments are damaged beside its two `limit.exceeded`. At 16 KiB to 4 MiB, and at the default limits over the tune set of the public corpus (1,089 files), the shared corpus's 15 dev PDF and XPS files and the held-out files (564, by the hashes of their output), nothing changes.
  - `TestXPSFixedDocumentRels` (relationships damaged before and after the outline's, and cut by the limit with 1 and 4 workers), `TestXPSPageRelsDamaged`, `TestXPSCorePropertiesDamaged`, `TestXPSDocumentPartsCutByLimit` (the outline, the core properties and the signature definitions), `TestXPSPackageDoctype` (a declaration in the table of content types, the package's relationships, a fixed document's relationships and a page, counted together once; the table alone) and `TestDoctypeLiteralWithLessThan` (a page and the metadata packet) fail before the change; the last two, and `TestXPSPackageDoctype`'s part read by both, are fixed by the pin.
- **XPS: an image whose size is not read is given none, and the page says why (D13).** The size of an image is read from its beginning (at most 1 MiB of it, and 64 MiB of all the images of a document together). Where the part broke off there, where its bytes did not state a size as the format writes it, where `Limits.MaxDecodedBytes` (what the opening of the package left for the parts that belong to no page) or one of those two bounds left it unread, the size was 0 with nothing said. It is still not given (the JSON has no `width` and `height`, as the model has an unknown size), and the page that shows the image now says why, each image once on each page: `input.stream_damaged`, a warning, `the beginning of 1 image on the page, where its size is written, cannot be read; it is given no size`; or `limit.exceeded`, an error: `the limit on decoded bytes (Limits.MaxDecodedBytes) was reached; the size of 1 image on the page is not read`, `images whose size is not in their first 1048576 bytes, all that is read of one to find it, are given no size (1 images)`, `the sizes of images are not read once 67108864 bytes of the images of the document have been read to find them; these are given no size (1 images)`. A JPEG XR image, whose size is not read, and one of a format not known by its first bytes say nothing, as before. The images are looked at as the pages are put together, one page at a time in their order, so which are cut is the same for any number of workers.
  - The size of a JPEG image is read from its first frame header (SOF0 to SOF15) by this library, where Go's `image/jpeg` read it, which also needs a scan to follow and refuses the kinds of JPEG it does not decode (lossless, arithmetic coding): such an image, whose frame header states its size, would have been said to be damaged. Over the corpora below, every image has the size it had.
  - `TestXPSImageSize` (a damaged member, shown twice on a page and on another page; a PNG whose header's width no longer matches its checksum and a JPEG that ends in its frame header; cut by the limit, and what follows on the next page; a JPEG whose frame header is past the first 1 MiB; past the bound on all images, lowered by the test to one byte, over six pages), each read 5 times with 1 and 4 workers; all but the last fail before the change, which has no way to lower the bound. Over the tune set of the public corpus (1,089 files), the shared corpus's 15 dev PDF and XPS files and the held-out files (564, by the hashes of their output), nothing changes; read 20 times each with 1 and 4 workers at limits on decoded bytes of 4 KiB to 4 MiB, the 11 dev XPS files and the 3 held-out ones give one output each at every limit, the same for 1 and 4 workers.
- **XPS: what is read of a font that pages share, and where `Limits.MaxDecodedBytes` cuts a document, no longer depend on the number of workers or on when each page is read.** A font program is read once, by whichever page comes to it first, and counted with the first page that uses it in the order of the pages. It was read through go-fast-core's package, whose count of decompressed bytes is one for all workers and had given back what the pages read, but not what was read for no page (the outline, the core properties): two fonts read at once could take more than that count had left, and one was then cut short or not by when it was read, so that the pages set in it had `xps.font_unreadable` and their text placed by the page's advances, or not, and the document was cut at another page. `ms-XPS_1_0.xps` of the shared corpus, read with a limit of 512 KiB and 4 workers, gave 3 different outputs in 40 readings. Once the package is open, its count now bounds nothing: a page counts what it reads, as before; a font is read the same way by whichever page reads it, up to one byte past the limit; and what belongs to no page and is read after the opening (the outline, the core properties, the signature definitions, and what is read of an image to find its size) is counted against what the opening left, as the package counted it. The signature definitions are read with the outline, before the pages: the first page read them, so they took from that count before or after the images of the pages before it, by when it was read. The data of an image (`ImagesData`) was counted twice, against the limit in the order of the pages and in the package's count; it is counted once, in page order.
  - Fixed with it: a font program that the limit cuts is not used. It was read as far as the limit and its tables used as they were, cut short, which gives wrong widths (`Corporat i on` for `Corporation`); the text set in it is now placed by the advances the page states, as for a font that cannot be read, and the page says so with `xps.font_unreadable`, beside the `limit.exceeded` of the page that the font ends the document at.
  - `TestXPSSharedFontsWorkers` reads twelve pages that share four fonts, each page beginning with another, 50 times each with 1, 2, 4 and 8 workers, under -race, with three limits (the fonts within it, the document ended some pages after the first, the fonts past it), and requires the output of one worker every time; it fails before the change at every limit. Over the tune set of the public corpus (1,089 files), the shared corpus's 15 dev PDF and XPS files and the 39 files of `testdata/corpus.json`, the output at the default limits is unchanged, as are the hashes of the output of the held-out files (564). Read 20 times each with 1 and 4 workers at limits on decoded bytes of 4 KiB to 4 MiB and on text of 16 KiB to 4 MiB, the 11 dev XPS files and the 3 held-out ones now give one output each at every limit (`ms-XPS_1_0.xps` gave 2 at 512 KiB in that run); at limits of 4 to 256 KiB 6 of them change, and `ms-XPS_1_0.xps` at 512 KiB, each by the fonts the limit cuts: their pages gain `xps.font_unreadable`, and `limit.exceeded` (on the page and the document) where the package's count had cut a font short, so that it was counted short and the document not cut. The text of `wpf-Test_Document.xps` (4 to 64 KiB) and of `ms-XPS_1_0.xps` (512 KiB, one worker) changes from that of a font cut short (`Corporat i on`) to that placed by the page's advances (`Corporation`); no other text changes. The hashes of the held-out XPS files change likewise at 16 to 256 KiB (3, 3, 2, 1 and 1 of them at 16, 32, 64, 128 and 256 KiB).
  - Cost, measured by the instructions counted in user space for reading the 11 dev XPS files of the shared corpus once with one worker, with the garbage collector off (`GOGC=off`), the least of 5 runs: at the default limits 6,177.8 million before and 6,176.0 million after with `GOMAXPROCS=1` (-0.03%), 6,176.5 and 6,175.3 million with `GOMAXPROCS=4`; with a limit of 512 KiB, 160.16 and 160.28 million (+0.08%), 159.97 and 160.27 million (+0.18%).
- **What go-fast-core v0.6.3 changes here: a construct longer than its scanner's limit on one token no longer stops it.** A tag, a processing instruction, a document type declaration or a character reference longer than `MaxTokenBytes` (16 MiB) is cut there and counted (`xmlscan.Stats`: `TagsCut`, `PIsCut`, `DoctypesCut`, `RefsCut`), and the scan reads on after it; up to v0.6.2 the scan ended there (`ErrTokenTooLarge`).
  - XPS: a page with such a tag (an attribute of 20 MiB, say) was read to it, with `input.stream_damaged`, an error: `the markup of the page is damaged at byte N; what follows it is not read`; where it was the page's root element, not at all (`part.failed`). The text after it is now read, and the page has `limit.exceeded`, an error, in core's words: `bounds of the XML scanner reached: 1 tag longer than the token limit cut`. One in a part that belongs to no page is said on the document; where that part lists the documents or the pages, the document was refused (`ErrMalformed`), and it is now read. What the scanner's bounds cut of a part is gathered with core's `Stats.AddCuts`, every count `Stats.Cuts` adds up: the counts were copied one by one, and a document type declaration longer than 16 MiB, which go-fast-core v0.6.2 already cut and counted (`DoctypesCut`), was not said.
  - The metadata packet (XMP) and the packets of an XFA form: the four counts are carried to `limit.exceeded` with the other bounds of the scanner, which were named one by one, five of them. A packet is read whole only below 5,592,405 bytes, a third of the stored part's 16 MiB, so nothing in it reaches the limit on one token; the `input.stream_damaged` of a scan that stops no longer has the words for a token too long (`a piece of markup is larger than the 16777216 bytes of one token`), which no longer stops it.
  - `TestXPSLongTag` (a page with an attribute of 20 MiB, made in the test) and `TestXMLScanLongTag` (a packet read with a limit of 64 bytes on one token: the tag cut and counted, the text after it read; it replaces `TestXMLScanStopped`, which had the scanner stop there) fail before the change. `TestXMLScanCutsAll` holds that every count `Stats.Cuts` adds up reaches the warning of a packet, and fails when a later go-fast-core adds one that does not.
- **XPS: a document type declaration in a part is passed over, and the part is read on after it**, as in the metadata packet and an XFA form (below). go-fast-core's scanner, reading the parts without `Markup`, stopped at a declaration with an internal subset, one inside the root element or a second one (`xmlscan.ErrDTD`): a page was read to it, with `input.stream_damaged` (`the markup of the page is damaged at byte N; what follows it is not read`), or, where it stood before the page's root element, not at all (`part.failed`); a document whose sequence or fixed document held one was refused (`ErrMalformed`); the outline, the signature definitions and the story fragments of a page after one were lost, with `input.stream_damaged`, and the core properties after one with nothing said. The parts are now read with `Markup`, and the declaration is passed over as a comment or a processing instruction is: nothing it declares is read or acted on, no entity is expanded but the five of XML, nothing is fetched. A reference to an entity it declares is kept as written (`&e;`) and counted as one to an entity not declared, and one out of place is counted as such, in core's words, in the `input.repaired` of its page, or of the document for a part that belongs to no page. The document's one `input.repaired`, a warning, says how many were passed over, each once however many pages read its part, in the words of the metadata's: `1 document type declaration with an internal subset passed over: nothing it declares is read, so a reference to an entity it declares is kept as written and counted as one to an entity not declared`. One inside an element that the reader passes over unread is passed over with it, and not counted, as nothing in such an element is. A declaration that declares nothing was passed over before and still is, with nothing said. The table of content types and the relationships parts, which go-fast-core's package reads itself, were read as before, stopping at a declaration that declares anything, until go-fast-core v0.6.4 (above).
  - A part with no document type declaration is read as before. The scanner now hands comments and processing instructions over, where it passed over them itself, and the reader passes over them. It reads their text to make them tokens, and counts the bytes of it that are not UTF-8 (read as U+FFFD), which it did not count: the reader leaves those out of its count, as nothing of them is read. `TestMarkupSame` holds that the tokens, their offsets and spans, their text, what passing over an element and taking its text give, the error and every count are the same with `Markup` as without it, over seeds and the fuzz corpora of `FuzzXPSPage`, `FuzzXPSStructure` and `FuzzMarkup`; `TestMarkupSameCorpus` holds it of the 484 XML parts of the shared corpus's 11 dev XPS files (with `GOFAST_CORPUS`), none with a declaration; and `FuzzMarkup` of what the fuzzer makes (FUZZRUN, no difference). Over the tune set of the public corpus (1,089 files) and the shared corpus's 15 dev PDF and XPS files, the output (JSON, JSON with spans, Markdown) of every file is unchanged, as are the hashes of the output of the held-out files (564); so is that of the XPS files read with `Limits.MaxDecodedBytes` of 16 KiB to 4 MiB and 1 and 4 workers (11 dev, 3 held-out).
  - Fixed with it: each element of a page that names a resource outside the package is a place of its own in `input.external_reference`, known by the offset just past its start tag (`xmlscan.Scanner.Offset`). It was known by `Scanner.Span`, which gives where a start tag is only with `Spans`, and the parts of a page are read without it (`Spans` costs the reading of every piece of text): every such element of one part had the offset 0, and two in one part counted as one (`TestXPSExternalPlaces`). And of an element the reader passes over unread (one of another namespace, say), the bytes that are not UTF-8 in the names of the elements in it were counted as read as U+FFFD (`text.unmapped_glyphs`: `1 byte sequence is not valid UTF-8 and is read as U+FFFD`), though nothing of it is read and the scanner counts nothing else in it; they are not counted now (`TestXPSSkippedNotCounted`). Neither changes the output of a file of the corpora.
  - `TestXPSDoctype` (a declaration before the root element of a page, with an entity it declares used after it; one inside the root element; in the document sequence and the fixed document; in the core properties; in a resource dictionary two pages share, counted once; in the outline and the story fragments; none, a comment, and one that declares nothing) fails before the change, as do `TestXPSExternalPlaces` and `TestXPSSkippedNotCounted`.
  - Cost, measured by the instructions counted in user space (`instructions:u`) for reading the 11 dev XPS files of the shared corpus once, on one thread (`GOMAXPROCS=1`, pinned to one processor), with the garbage collector off (`GOGC=off`, so that the count does not move with when the collector runs), the least of 5 runs: 6,357.9 million on go-fast-core v0.6.3 without this change. As first written, with the parts of a page read with `Spans` and a call for each token to pass over the markup, 6,446.7 million (+1.40%); now 6,375.6 million (+0.28%). The parts of a page are read without `Spans`, which sent the scanner off its fast path for every piece of text (-0.67%); a start tag, an end tag or text is returned before anything else is looked at (-0.09%); and the loops of the reader of a page call the scanner themselves, where a call to a function too large to inline came between (-0.36%). With the collector on, over ten passes, the least of 5 runs gives +1.71% as first written and +0.50% now, with 0.5 to 1% between runs.
- **What go-fast-core v0.6.2 changes here.** Its XML scanner reads the parts of an XPS document, the metadata packet and the packets of an XFA form.
  - XPS: a part that a limit cuts, through go-fast-core's budget reader (`opc.ErrBudget`) or this library's count of a document's decompressed bytes, is read to the cut however the reader divides its bytes: the bytes still in the scanner's window when the error came were dropped unread. Where `Limits.MaxDecodedBytes` cuts a page, its `input.stream_damaged` now says the byte where the cut is ("damaged at byte 6402", where it said 6400). And what the cut leaves short (a character reference, `&amp`, a comment cut at its `-`, a `<` kept as text) is no longer counted as breaking a rule of XML: a part cut there could gain a false `input.repaired` ("1 place breaks the rules of XML"), which depended on where the cut fell, so on the number of workers.
  - An end tag whose name breaks a rule of names or of qualified names is counted, as its start tag is: such an element written with both tags counts 2 in `input.repaired`, where it counted 1 (XPS, the metadata packet, XFA).
  - The metadata packet and an XFA form's packets are read from memory, where the scanner now bounds its window to `MaxTokenBytes` (16 MiB) as it does from a reader; the packets read here are at most 5,592,405 bytes (below), so each is in view whole as before.
  - Over the tune set of the public corpus (1,089 files) and the shared corpus's 15 dev PDF and XPS files, the pin alone changes no output (JSON, JSON with spans, Markdown), nor the hashes of the output of the held-out files (564). Read with `Limits.MaxDecodedBytes` of 16 KiB to 4 MiB and 1 and 4 workers, 3 of the 11 dev XPS files change at one limit each, only in the byte their page's `input.stream_damaged` names (2 bytes later); the 3 held-out XPS files do not change.
- **What a packet of XML leaves unread is said** (the rule that input cut short or not well formed is always reported, never passed over):
  - A metadata packet (XMP) too large to be read was dropped with no warning: what it would have given `Metadata` (the lists of authors and keywords, what the document information leaves out) and the stored part was lost unsaid, and the stored part ended there, leaving out the form's fields and data and the text after the end of the file. A packet is read where it decodes to no more than 5,592,405 bytes, a third of the 16 MiB of the stored part (a reader takes a stream where there is room for three times its bytes), and no more than the limit for one stream. A larger one is now `limit.exceeded`, an error, on the document: `the XMP metadata packet decodes to more than 5592405 bytes, a third of the 16777216 bytes the stored part holds; the XMP metadata is left out (1 packet)`, or `..., the limit for one stream; ...` where that is lower. The stored part goes on after it.
  - The template of an XFA form too large to be read by the same rule was not looked at, and its scripts were not counted in `input.unread_content`, with nothing said. It is now `limit.exceeded`: `the XFA form's template decodes to more than 5592405 bytes, ...; it is not read, and its scripts are not counted (1 template)`.
  - A stored part cut by its bound before anything was read into it (the data of an XFA form too large for it, with nothing before) was not there, and its `limit.exceeded` with it. It is now there, with no blocks and the warning, which is worded so that it holds of a stream of less than 16 MiB that did not fit three times over: `the text that the file stores and shows on no page does not fit the 16777216 bytes the stored part holds, where a string or a stream takes room for three times its bytes until it is read; the rest is not read`. It said `the file stores more than 16777216 bytes of text that it shows on no page`, not so of such a stream.
  - Where go-fast-core's scanner stopped before the end of the metadata packet or a packet of an XFA form, what followed was left out with nothing said: the scanner's error was not looked at. Read with `Recover`, it stopped, for one, at a document type declaration with an internal subset, or one out of place, which it reads only with `Markup`. It is now `input.stream_damaged`, a warning, on the document: `the XMP metadata could not be read to its end: at byte 437 of its decoded text, <why>; what was read before it is used` (`the XFA form` for its packets; an XDP document read for its template and for its data says it once). Such a declaration no longer stops it: it is passed over (below).
  - Where the stream of the metadata packet or of a packet of an XFA form could not be decoded to its end (a damaged Flate stream, say), what was decoded was read with nothing said. It is now `input.stream_damaged`, a warning: `the XMP metadata could not be decoded to its end: its stream is damaged; what was decoded is read` (`the XFA form`, said once for the form).
  - Over the corpora above, 1 file of the tune set gains `input.stream_damaged` for the damaged stream of its XFA form (pdfium's `bug_1327884.pdf`), and 1 of the 564 held-out files changes; no other output changes. `TestXMLPacketTooLarge` (packets at the bound, one byte past it, of 6 and 17 MiB, past a lower limit for one stream; a template; the data of a form), `TestXMLPacketDamaged` (the scanner stopped in the metadata, in an XFA form's data and in an XDP document; streams cut short); both fail before the change. SECURITY.md gives the bound of the packets.
- **A document type declaration in the metadata packet or a packet of an XFA form is passed over, and the packet is read on after it.** go-fast-core's scanner, reading with `Recover` but not `Markup`, stopped at a declaration with an internal subset, one inside the root element or a second one (`xmlscan.ErrDTD`): what followed was not read (the authors and keywords of the metadata, the values of the form, the scripts of its template), and `input.stream_damaged` said so (above). The packets are now read with `Markup`, and the declaration is passed over as a comment or a processing instruction is: nothing it declares is read or acted on, no entity is expanded but the five of XML, nothing is fetched. A reference to an entity it declares is kept as written (`&e;`) and counted as the scanner counts a reference to an entity not declared. The document's one `input.repaired`, a warning, says so once for the packets of each kind, before what they break of the rules of XML: `the XMP metadata: 1 document type declaration with an internal subset passed over: nothing it declares is read, so a reference to an entity it declares is kept as written and counted as one to an entity not declared; 1 place breaks the rules of XML, read as written: 1 reference to an entity that is not declared` (`the XFA form` for its packets; a packet read twice, as an XDP document is, counts once; a declaration out of place is also counted as such, in core's words). A declaration that declares nothing was passed over before and still is, with nothing said.
  - A packet with no document type declaration is read as before. The scanner now hands comments and processing instructions over, where it passed over them itself; the reader passes over them, and joins the text on both sides as it was joined. `TestXMLScanMarkupSame` holds that every such packet of the seeds and the fuzz corpora gives the same tokens, text, cuts and warnings with `Markup` as without it, and `FuzzXMLScanMarkup` holds it of what the fuzzer makes (10 minutes, 8.9 million inputs, no difference). Over the tune set of the public corpus (1,089 files) and the shared corpus's 15 dev PDF and XPS files, each metadata and XFA packet read both ways gives the same (331 packets, none with a declaration), as do the held-out set's (564 files, 157 packets), and the output (JSON, JSON with spans, Markdown) of every file is unchanged, as are the hashes of the output of the held-out files.
  - `TestXMLPacketDoctype` (the metadata with a declaration before the root element and an entity it declares used after it, set against the same packet without the declaration; one inside the root element; two; one that declares nothing; the data of an XFA form; an XDP document with declarations in its template and before it, its scripts after them counted); it fails before the change. `TestXMLPacketDamaged` no longer has the scanner stop at a declaration; `TestXMLScanStopped` holds the warning of a stop, with a token limit lower than the one the packets are read with.
- **PDF: what the XMP metadata and an XFA form break of the rules of XML is reported** (with go-fast-core v0.6.1's `xmlscan.Stats.Malformed`). The metadata packet and the packets of an XFA form (its data, and its template where its scripts are counted) are read by go-fast-core's scanner with `Recover`, through what is not well formed, and nothing said so. What was read is unchanged; the document's one `input.repaired` (now at severity `warning` when it says this) names what was read and says, in core's words, the places read leniently and those that break a rule of XML read as written: `the XMP metadata: 2 places break the rules of XML, read as written: 1 "]]>" in text, 1 attribute given twice in one tag`, `the XFA form: 1 place where the markup is not well formed read leniently (for example, an end tag that does not match the element open)`. A packet read twice (the template and the data of one XDP document) counts once. Over the tune set (1,089 files) the output is unchanged but for this, which 6 files gain (2 XMP, 4 XFA); over the held-out set, 2 of 561 (1 XMP, 1 XFA). `TestXMLPacketsMalformed`.
- **XPS: XML that breaks a rule of XML is reported** (with go-fast-core v0.6.1's `xmlscan.Stats.Malformed`). Where the XML of a part breaks a rule of XML 1.0 that the scanner reads past (an attribute value holding `<`, a `&` that starts no reference, a comment holding `--`, text after the root element, and the others core's README lists), what is written is read as before, and it is now said with `input.repaired` at severity `warning`, in core's words (`2 places break the rules of XML, read as written: 1 attribute value holding "<", 1 comment holding "--"`), as the scanner's cuts are: on the page, for the parts read for that page, and on the document, for the parts that belong to no page, in its one `input.repaired`, after the message of a damaged archive. Counted on the document too: what the table of content types and the relationships parts, which go-fast-core's package reads itself, break (its `Package.Malformed`). Before, nothing said so. `TestXPSMalformedXML`.
- **Links in the cells of tables.** With `Spans`, a cell of a table whose text a link covers says where it links, in `Table.Cells` (go-fast-core's `CellDetail.Href`, at the cell's top left): in tables found by their rules, their shading or by alignment, the tables of a tagged PDF and those of an XPS document's story fragments. A link annotation over a cell was lost before: the table's words are no paragraph's, so they had no span. A word of a cell is a link's text by the rule that makes a word of a paragraph one; a link over several cells goes to the cell it covers most (by the area of its boxes over the words of each), and a cell that several links go to takes the one that covers most of it; of equals, the first. The addresses count against `Limits.MaxTextBytes`, as those of spans do. Without links, or without `Spans`, the output is the same.
- **What a Launch action would start is read as text.** The file it opens (`F`, a string or the names of a file specification) and its parameters for Windows (`Win`: `F`, `D`, `O`, `P`) and other systems (`Mac`, `Unix`) are a code block stored `macro`, without a language, as a script of the action is (on its page, or in the stored part for the catalog's and the form's actions): a line each, as `Launch Win P: /c calc`. `input.active_content` now says of launches "(read as text into the stored part)". A launch that names what it starts by other than text is counted apart, and in `input.unread_content` ("launch action whose target is not text"); what of it is text is given.
- **The script of a Rendition action is read** (`JS`, ISO 32000-1 table 214), as that of a JavaScript action: a `macro` code block, counted in `input.active_content`. It was neither read nor counted.
- **A script whose stream cannot be decoded whole is counted as not read**: in `input.active_content` apart from the scripts read ("script whose stream could not be decoded whole") and in `input.unread_content`, a warning. What was decoded of it is given, as before.
- **The scripts of an XFA form's template are counted** in `input.unread_content` ("XFA form script"), each script element with code in it, whether the form is static or dynamic. The template is not read, so neither were they, and nothing said so for a static form.
- **The pages read after the limit on text has ended the document hold no text.** A page that `Limits.MaxTextBytes` cuts ends the document there; the pages after it collect none. With one worker that was not so: each page after the cut was read whole and laid out, up to the limit each, for the window that finds headers and footers, and thrown away (a page's start cleared what said so). Read side by side, the pages after the cut stop as soon as it is made, not when it is handed on, give up what they collected, and a page that waits for the pool of text stops waiting. A page laid out makes its pieces at once instead of growing them. The output is the same; `TestTextLimitOfPagesReadSideBySide` holds less at its limit of 16 MiB, whose bound is 288 MiB (under `-race`, 20 runs with 3 CPUs: median 219 → 213 MiB, highest 284 → 247 MiB; with `GOGC=200`, median 298 → 257 MiB, highest 410 → 291 MiB, failing 17 runs in 20 before and 1 after; 10 runs with 1 CPU, which reads with one worker: median 425 → 194 MiB, failing every run before and none after).
- **The address of an image that is a link counts against `Limits.MaxTextBytes`** (`Image.Href`), as those of spans and of cells do; it did not.
- **A tagged table given as a paragraph keeps its cells' links** as spans over their text. No file makes one: the grids of the structure tree and of XPS story fragments are bounded before a page is laid out. The tables that are no tables on their page (rows without cells, a grid over the bound, cells out of place) are laid out as the page sets them and keep their links as spans, as a test now holds.
- **Every bound on links, names, patterns and associated files counts what it leaves out**, as `limit.exceeded`, an error, with a count. Before, these cut with no warning:
  - XPS: an address longer than 4,096 bytes, of a Glyphs or Path element or of a Canvas that the elements in it take (`links whose address is longer than 4096 bytes were not kept`, as for a PDF link); the links past 16,384 and the addressable names past 16,384 on a page; of a page's story fragments, the named elements past 131,072 or with a name longer than 512 bytes, and the table cells past 65,536. The links count where they are used, with `Spans` or for an image; the names with `Spans`.
  - PDF: the tiling patterns of a page past 256, whose cells are not read for their images, each once; the files associated (`/AF`) with the XObjects of a page past 4,096 and those of a page's structure elements past 4,096, which were dropped with no count. Where the files of a page, its XObjects and its structure elements together passed 4,096, and where one `/AF` array passed what was left, one file was counted however many were left out; now each is.
- README: the status line names v0.13.0 on go-fast-core v0.6.4; the limitations of images say that a sampled function asking for cubic interpolation (`/Order 3`) is interpolated linearly. SECURITY.md lists the bounds above.
- CI: a push to main runs on Linux only; pull requests keep the full matrix.
- Tests: the manifest of the public corpus and its baseline are one file per set, so that reading the tune set's entries never shows a held-out file's name: `testdata/corpus-public.json` is now `corpus-public-tune.json` (1,089 files) and `corpus-public-held.json` (561), and `testdata/baseline-public.json` is now `baseline-public-tune.json` and `baseline-public-held.json`, each entry unchanged. `TestPublicCorpus` reads both and, with `GOFASTPDF_UPDATE=1`, writes both; `bench/compare` and `internal/file`'s corpus test, which use the tune set only, read `corpus-public-tune.json`. Each reads the same files as before. A test no longer names a held-out file: `TestPublicCorpus` names a tune file that gets worse, as before, and counts the held-out ones by what got worse ("2 held-out files worse than the baseline (not named): 1 F1, 1 status ok to error"), failing all the same; `TestSoak` counts a held-out file that fails by outcome, and names one of the tune set or one read by the soak test alone (in no set), as before.

## v0.12.0 (2026-12-08)

- **The module moved to `github.com/go-fast-docs/go-fast-pdf`**, with the repository, which is now in the go-fast-docs organisation. Import it by its new path. Earlier versions stay available under the old path, `github.com/AOShei/go-fast-pdf`, from the Go module proxy.
- Pins go-fast-core v0.5.0, the same move for core: its types now come from `github.com/go-fast-docs/go-fast-core`, which is why the minor version goes up. The documents the library returns are unchanged.

## v0.11.4 (2026-12-07)

Two cleanups; the output is the same for every document of the shared corpus (10,313 dev and 3,414 held-out, against v0.11.3: JSON, JSON with spans and Markdown).

- **Counts nothing reads are no longer made.** A page counted the `/ActualText` replacements that differ from their glyphs and the strings in fonts whose one code stands for a long text, for a measurement long finished; nothing read them. The counting is gone, and with it the copy of the glyphs a replacement stands for (up to 64 KiB a replacement, now decoded for the font program they use and not kept) and a pass over every entry of a composite font's ToUnicode map. The layout's own counts no longer go into each page's result either.
- **The window that finds headers and footers reuses its room.** Pages wait in an array of the window's own; once taking pages off the front had moved the slices to its end, every page after made a new array instead of moving the pages that wait back to its start. `TestFurnitureWindowKeepsItsRoom` holds it (it failed at page 11 before).

## v0.11.3 (2026-12-07)

The limits on decoded bytes and on text now bound what a reading holds, whatever a small file stands for.
`TestAmplification` reads ten such files under a limit of 4 MiB and of 16 MiB and holds the heap of each
run to 16 times the limit and 32 MiB (go-fast-core's `limittest`); eight of the ten passed it before. The
peaks below are its heap at 4 / 16 MiB, before and after. Output of the files within their limits is
unchanged: byte for byte the same JSON over the tune set and the soak corpora (2,625 files) and the test
fixtures (81).

- **A document whose first page passes the limit on decoded bytes has that page.** The document ended
  before it and had no part, which `Validate` refuses. The first page of a document that is not attached
  to another is now read again under what is left, as far as the limit goes, with `limit.exceeded` on it;
  the document ends with it. Any later page that would pass the limit ends the document before it, as
  before, and an attached document may still be listed with no part. A form drawn on every page:
  169.8 / 945.1 MiB, no part, to 30 / 57 to 66 MiB (the peak moves with how the workers are
  scheduled).
- **The pages read side by side decode no more than what is left of the limit, together.** Each worker
  decoded its page in full before the page was counted, so a reading held as many pages' content as it
  had workers. Pages now take from a pool of what is left as they decode, and give it back when done; the
  page that is next to be handed on never waits, so the reading always goes on, and the result is the
  same for any number of workers (`internal/extract/pool.go`).
- **Fonts count against the limit on decoded bytes**, their CMaps and their program, once for a document
  with the first page that uses them, and a font is parsed once while the other pages that want it wait.
  They were not counted, and each worker could parse the same font. One page decodes no more than the
  limit, nor 512 MiB. A font program used on every page: 1139.5 / 1667.7 MiB to 14.7 / 44.9 MiB. One
  content stream named many times by a page: 677.9 / 552.1 MiB, no part, to 8.5 / 32.5 MiB.
- **Object streams count against the limit on decoded bytes** when they are first decoded, and one that
  the limit cuts says so. The table of an object stream was made as long as its /N said, whatever its
  data held; it is now made from the numbers its header has. The cache of decoded object streams counts
  their tables, and is no larger than the limit (`ObjectStreamCacheBytes`: 64 MiB, or the limit if
  less). Object streams that say they hold millions of objects: 219.1 / 834.0 MiB, with no warning, to
  10.6 / 40.9 MiB.
- **Each page of the page tree counts 280 bytes against the limit on decoded bytes**, and the arrays and
  dictionaries of one object hold no more values than the limit has room for at 64 bytes each (65,536 at
  least). A page
  tree whose /Kids are in an object stream named a million pages that nothing counted, and the walk of the
  tree held every node it had still to visit. The walk now holds the kids of the nodes it is in, and a
  tree that the limit ends says at which page; `File.Parts` ends with `ErrLimitExceeded` there. The kids
  of the page tree in an object stream: 636.1 / 2634.2 MiB, with no warning, to 31.7 / 83.1 MiB.
- **The text a page collects before it is laid out is held to the limit on text**, with 128 bytes for
  each piece of it, as a block is counted. It was held only to the fixed bounds of a page (16 MiB in
  524,288 pieces) and counted after layout. A page that passes it is cut there, with `limit.exceeded`,
  and ends the document. A form of text drawn over and over on a page, under a limit on text and on
  decoded bytes of 4 and 16 MiB: 786.8 / 812.0 MiB to 20.3 / 44.3 MiB.
- **The pages read side by side hold no more text together than the limit on text**, besides the first
  of them, as they share what they decode: each takes what its text counts from a pool of what is left
  as the text grows, and gives it back when the page is counted; the pages of a PDF read after the page
  that the limit cut collect no text, and the pages after that page are no longer compared with it and
  the pages before it for running headers, heading sizes and hyphens, since whether they had text
  depended on when they were read. Each page was held to the limit by itself, so a reading held as
  many times the limit as it had workers. 200 pages of text, each past the limit, under a limit on text
  of 4 MiB alone, with 24 workers: 1,155 MiB to 68 MiB, and 214 MiB under 16 MiB
  (`TestTextLimitOfPagesReadSideBySide`).
- **XPS: a font part is decompressed once whatever face of it is named**, and no further than the limit
  allows. A part named by 4,096 fragments (`#0`, `#1`, ...) was decompressed once for each, and read in
  full before its size was checked. 55.1 / 99.7 MiB, no part, 9.1 s, to 30.4 / 37.3 MiB. An XPS page that
  is a zip bomb now has its first page: 16.8 / 16.8 MiB, no part, to 25.1 / 25.1 MiB.
- **An object numbered in the millions no longer makes a table of millions.** One entry of the
  cross-reference table numbered 8,388,000, in a file of a few hundred bytes, made a table of 8,388,001
  entries: 192 MiB. The table is now no longer than 65,536 entries or eight times the entries the file
  gives; an object numbered beyond it is kept by itself. `TestFarXRefEntry`.
- The allocation budgets (`TestBudgets`) are unchanged: each font is parsed into the entry that has it
  parsed once, a page's result is held by the interpreter that reads it, the page tree is walked with
  no allocation, and the fonts a document has counted are kept only when it has more than one page.
  Instructions of a reading on one thread (`BenchmarkExtract`, `BenchmarkExtractFiles`, workers=1) go up
  by 0.6 to 1.8%, most on the files that show the most strings, and those of `BenchmarkExtractXPS` by 0.1
  to 0.2%. Bytes allocated go down by 9 to 11% on the generated pages and change by less than 2.1% on the
  files; allocations go down but on the two manuals, which have 1.0 and 1.5% more (the list of the fonts
  each page uses, for the limit on decoded bytes).
- Cost, one worker, instructions against v0.11.2: PDF 0.6 to 1.8% more (counting fonts once a document for the decode limit, and the checks of the text guard), XPS 0.1% more; bytes allocated 9 to 11% fewer on generated pages and within 2.1% on files; allocations fewer everywhere but the two Gutenprint manuals of the benchmarks (1.0% and 1.5% more: a page's list of fonts grows once).
- Output unchanged: go-fast v0.6.7 with this version against v0.6.7, over the whole shared corpus (13,727 files, development and held-out), JSON, Markdown and JSON with spans: no file changed.
- Pins go-fast-core v0.4.9, for `limittest` (tests only).

## v0.11.2 (2026-12-04)

- Pins go-fast-core v0.4.5: non-ASCII text is cleaned in whole stretches (French text about a fifth faster to clean, CJK text twice as fast); output unchanged (Markdown and text the same as v0.11.1 over 250 dev files).

## v0.11.1 (2026-12-04)

- **Coordinates are given to two decimals** (0.01 point, about 3.5 µm: under a pixel at any resolution a page is shown at): the boxes of blocks, table rows and attached files, the pages' size and outline positions, for PDF and XPS. They are rounded as each page is finished, after the layout has used them in full, so what is read and how is unchanged; the digits the arithmetic left (`32.30000000000005`) are gone. Over the shared corpus and the tune set (3,190 files): every coordinate within 0.005 of before, nothing else changed; JSON 6% smaller.
- **Places in the Markdown and text output** (`-loc-markers`, go-fast-core v0.4.2; the source-traceability audit's fix 4): a line before each block that has a place, its part and its location as the JSON gives it (`<!-- loc body 1 offset=1234 length=310 -->` in Markdown, `[loc ...]` in text), so that a chunk of the rendered text keeps its citation. Off by default. Pins go-fast-core v0.4.2; output otherwise unchanged.

## v0.11.0 (2026-12-04)

- **Each row of a table says where it is on the page** (`Table.RowLocs`; the source-traceability audit's fix 8): a box across the table, as high as the text of the row, for ruled, aligned and tagged tables (and XPS's). A row with no text of its own (one a merged cell above reaches over) has none. `TestTableRowPlaces`.
- Over the shared corpus's PDF and XPS files and the tune set (held-out run and counted only): output the same but for the row places; 124,037 of 124,804 rows have a box (the others have no text of their own).
## v0.10.1 (2026-12-04)

- **Every attached file gives its data's bytes in the file** (`Source.Origin.Loc.Offset`/`Length`: its embedded file stream's data as written, still encoded): a file attached to the whole document, which has no page (a Factur-X or ZUGFeRD invoice's XML), now says where it stands; one attached on a page keeps its page and annotation area and gains its bytes. Offsets count from the first byte of the input, also when bytes come before the `%PDF-` header. `TestAttachmentOrigins`, with and without such bytes.
- Over the shared corpus's PDFs and the tune set: output the same but for origins (53 files); all 93 attached files have their bytes. No other change.

## v0.10.0 (2026-12-03)

- **A file attached by an annotation says where it stands** (`Source.Origin`, go-fast-core v0.4; the source-traceability audit's fix 9): the page (`Part`) and the box of the annotation as displayed (`Loc.BBox`), a file the catalog also lists included. A file only the catalog lists has no place on a page and no origin. `TestAttachmentOrigins`.
- **The command writes attached files as documents of their own with `-children=separate`**, each after its PDF with its `source.origin`; JSON one line per document. `TestChildrenSeparate`.
- Pins go-fast-core v0.4.1. Its `Location` holds a page, a path and character positions: one page budget test goes from 110.8 KB to 111.1 KB per page, its ceiling raised to 111.5 KB.
- Over the tune set and the dev Factur-X invoices: output the same but for the two files whose attachments stand on a page.

## v0.9.5 (2026-12-03)

- **The command reads `-key`**: a file of a private key (RSA; PEM or DER, PKCS #1 or #8), for a file encrypted for a certificate (the public-key security handler) and for encrypted files embedded in it; may be given more than once. The library read `Options.Keys` already; the command could not give it any. The flag is go-fast-core v0.3.4's `AddKeyFlag`, as in every go-fast command, so keys are read and refused the same way everywhere (an error names the file and never shows what it holds). Command test `TestKeyFlag` on PDFBox's `AESkeylength128.pdf` (`testdata/fetch.sh pubsec`): read with its key, refused without, and a file with no key named in the error.
- Pins go-fast-core v0.3.4. The library's output is unchanged.

## v0.9.4 (2026-12-03)

- **Running headers and footers that the file declares are taken as declared.** Programs mark running heads, footers and page numbers as artifacts of pagination (marked content `/Artifact` with `/Type /Pagination`); they were not read, and headers and footers were only found where the pages repeat them, so a page number standing alone, a running title the pages around do not repeat, and every header of a page read by itself were paragraphs. Text in such an artifact is now laid out apart from the page's text, and where it stands in the tenth of the page at its top or bottom it is a header or a footer with `OriginNative`; elsewhere it is text of the page, as one program marks the end of a table cell that runs past the page, at 85% of its height, as a footer. The subtype is not used: position decides, as it does for the headers and footers found by repetition, and those the pages around declare count as evidence there. Over the tuning set 17 files change: 404 headers and footers are declared (96 and 308), 369 of which were found by repetition before; 34 paragraphs and 2 headings become headers or footers (page numbers alone, `7`, `A-1`, `xiv`, running titles), no header or footer found before is lost (ten footers that joined a page number with a declared one are two), and the words are the same; a table that a footer line cut short has its last row again. Held-out set (run and counted only): 10 files change, 91 headers and footers declared, the same letters and digits. The renderers leave headers and footers out by default, so the text scored against pdftotext, which keeps them, loses the page numbers: order 0.8612 to 0.8611 over all files, F1 unchanged. Two photo credits printed in the bottom margin of one file are now footers. The roles of the structure tree (note, caption, quote, code, formula) are not read: tagged files use them too loosely. Cost within the noise (instructions +0.04%). `TestPaginationArtifacts`, `TestPaginationEvidence` and `TestHasName` check it.

## v0.9.3 (2026-12-03)

- **A tagged PDF's paragraphs end paragraphs where a sentence ends.** The structure tree says which paragraph (P) each piece of text is in; it was read for headings, lists, tables and order, not for paragraphs, and about 1 paragraph in 10 that the layout made held text of two P (413 over the tuning set's 114 tagged files), as many P were cut in two. Lines that the layout would join are now two paragraphs where the tree puts them in two P, or one in a P and one in none, and the first ends a sentence: its last character, past closing quotation marks and brackets, is a sentence terminal of any script (Unicode's Sentence_Terminal), a colon or a semicolon (`layout.Options.ParaBreaksOnly`). Where it does not, the layout's paragraph stands, and the lines of one P are joined only as the layout joins them: tested, following P in full joined side headings into the paragraphs beside them, a chart's labels, rows of statistics and entries of tables of contents (15 of 15 sampled joins worse or no better), and following every end of a P cut paragraphs line by line in files that tag each line as a P. Over the tuning set, 19 of the 114 tagged files change, their 3,322 paragraphs becoming 3,371, with the same words but one, where a word broken at the end of a line is whole again (`high-tide`); all 44 places where a paragraph is now cut were judged: 34 better (items of lists run together, side headings with the paragraph above them, paragraphs of articles, references, footnotes), 3 worse (a name taken from its label, which ends with a colon; a line of a title page; a paragraph cut at its sentences), 3 unclear, 4 neither, and in each half of the set alike (20 better and none worse; 14 and 3). Held-out set (run and counted only): 8 files change, 712 paragraphs to 746. Scores against pdftotext: no file worse. The fixture of five languages now has a paragraph for each, as its source has. Cost on the tagged files: 0.2% more instructions, 1.2% more bytes allocated; files without tags are not touched. `TestTaggedParagraphs` and `TestEndsSentence` check it.

## v0.9.2 (2026-12-03)

- **The text of a scan has its structure found.** A scanned page that has been through OCR carries its text drawn with no ink (render mode 3) under the picture: it is `no_ink`. That text was laid out into paragraphs but nothing more: no headings, tables, lists, footnotes, running headers and footers, and words broken at the end of a line stayed broken. Text drawn with no ink is now the page's text as text with no reason is (`layout.PageText`), and keeps its reason on every block, tables included; text that the file switches off (`hidden`) is laid out as before, and nothing more. Text with a reason is still laid out apart: its lines are never joined with other text's. Over the public corpus's tuning set (1,089 files) 7 files change: their text drawn with no ink has 130 headings, 89 list items, 35 tables, 14 running headers, 15 running footers and 3 footnotes where it had paragraphs; over the held-out set (561 files, run and counted only) 5 files change, with 2 headings, 6 list items and 1 running header. Shown text is the same in every file but one, where a stamp line at the foot of a scan's pages is now its running footer and a line on page 1 that the scan's text repeats its running header. Scores against pdftotext: the scanned files' F1 0.9963 to 0.9966, order 0.9798 to 0.9801.
- **No empty tables, rows or columns.** A table found by how its text lines up took every glyph of its lines as cell content, also glyphs whose text is only white space that cleaning takes off (U+3000, for one). They made cells that hold nothing: tables whose every cell is empty (53 in one scan), empty rows and empty columns (over the tuning set, 18 tables with 28 empty rows and 7 with 22 empty columns), and rows that made prose or page headers look like tables. A stretch of a line with no text once cleaned is now in no cell, and a row of them is no row. Over the tuning set the tables of shown text go from 370 to 354 and none has an empty row or column; the tables a quarter filled or less from 18 to 6. Gone: 7 running page headers taken for tables, 3 section titles with their paragraphs, 2 empty tables, a chart's scale, 2 forms; 4 tables lose their empty rows; one list of countries in two columns is now a table. Two small tables are no longer found: one of 2 rows once its empty row is out (3 are needed), and a part of a land register whose columns were mostly empty; their text is in paragraphs. Held-out set (run and counted only): 326 tables (325), none with an empty row or column. The shared corpus's XPS specification, whose spaces are glyphs too, goes from 86 tables to 78, none with an empty row (5 had one): 4 tables of XML code and of a list are gone, a table of three columns is found and one loses an empty column; 4 small matrices whose first row was empty, and a table of definitions, are no longer found (their text is in paragraphs), and a bulleted list is now a table. The other files of the shared corpus are unchanged. Scores: order 0.8611 to 0.8612, F1 unchanged. `TestAlignedTableOfNothing` checks a table of nothing and a row of nothing.

## v0.9.1 (2026-12-03)

- **A PDF already in memory is read without a second copy.** `Extract` and `OpenReaderAt` read their whole input into memory; bytes handed over with go-fast-core v0.3.1's `OwnedBytes` (a PDF another library decoded from an email attachment, an embedded object or an invoice, for one) are now read in place, as `OpenBytes` reads them. Any other reader is copied as before. A PDF's own attached files are handed to `ExtractChild` that way too. Measured with a prototype over 1,089 emails each carrying one PDF of the tuning set as a base64 attachment: 15.0% fewer bytes allocated (16.2% over the 561 held-out PDFs, run and counted only), time and instructions within 1%, output identical. `TestOwnedBytes` checks the document is the same and the input not copied.

## v0.9.0 (2026-12-03)

- **A document script's language is `Block.Language` (go-fast-core v0.3.0, schema 0.4)**, `"language"` on the block in JSON, where it was `Attrs["language"]`: the JavaScript of actions, stored as `macro` code blocks.

## v0.8.0 (2026-12-02)

- **Requires Go 1.26** (was 1.25), the oldest Go release still supported, as every module of the series now does (go-fast-core's README, Series conventions: the minimum follows Go's supported releases). CI tests Go 1.26 and the latest stable release.
- **Faster, with the same output** (post-release performance round). Measured with the instruction counter,
  one worker, best of 6 rounds per file (10 for the small sets), with spans; a same-build rerun moves the
  tuning set by up to 0.2%. Base `b9bc4c9` to this change: the public corpus's tuning set (1,089 files,
  4,661 pages) 17.73 to 17.40 billion instructions (-1.9%; -1.7% without spans), its held-out set (561
  files, run and counted only) -2.1%, the shared corpus's PDFs -1.0%, its XPS documents (11 files) -1.0%
  and 10.9% fewer allocations (336,929 to 300,361), its 3 held-out XPS files within the noise;
  allocations of the PDF sets unchanged. Over the
  tuning and held-out sets, the shared corpus's PDF and XPS files and the fixtures (1,749 files) as JSON
  with spans, JSON and Markdown, the output is byte for byte the same.
  - The layout sorts lines, pieces and blocks by keys copied side by side (`sortKeyed`): each key is read
    once, the comparisons are made on the copy, and what is in order already is taken as it is. With a
    NaN among the keys the order is not a strict weak one and the sort that was used sorts as before; a
    test holds the two to the same order on random keys, NaN among them. Tuning set -1.5%, shared PDFs
    -1.2%, shared XPS -0.4%; in a profile of the tuning set, sorting went from 2.5% to 1.0% of the
    processor time. A layout builder keeps up to two buffers of 24 bytes for each element of the longest
    list it sorted, dropped past 65,536 elements as its other buffers are.
  - The numbers of a `TJ` array are read once where the word spacing is set (they were read to look
    for a tab and again to place the text), and the second operand of `TD` once. Of the 3.8 million
    numbers read on the tuning set, 240,000 were these second reads: -0.08% to -0.22% over five runs, near
    the noise. The interpreter keeps the numbers of the longest such array, dropped past 4 MB.
  - An XPS FontUri is resolved to its part once where it was resolved twice (the font, and the bytes read
    of it): XPS -0.6%, 10.9% fewer allocations, 1.4% fewer bytes.
  - A link address of printable ASCII without spaces is kept as written without the passes that clean
    and trim it (32,919 of the 32,920 addresses of the tuning set); no measurable change.

- **Pins go-fast-core v0.2.3. The command's line on standard error names
  only warnings of severity error**, as every go-fast command does
  (go-fast-core's `Document.Remarks`): `file.pdf: warnings:
  limit.exceeded (2)`. It named every warning code, info included
  (`gofastpdf: file.pdf: input.decrypted`), in its own form. Every
  warning is still in the JSON. `-quiet`'s help says what it does in the
  other commands' words.
- **The command says where embedded files of other formats are read.**
  They are still listed only; the command's documentation and the README
  now name the umbrella command `gofast` of go-fast, which reads documents
  with files of other formats in them. Library commands hand embedded
  files only to the extractors they already import, one way
  (go-fast-core's README, Dependencies). Documentation only.
- **Pins go-fast-core v0.2.4; the command writes JSON with
  `Document.AppendJSON`** (core's README, JSON) in place of a
  `json.Encoder`, with the same options (no HTML escaping; indented by
  two spaces for one input, one line per document for several) and the
  same newline after each document. The JSON is appended to one buffer,
  reused from one document to the next and let go after a document that
  leaves it larger than 64 MiB: between documents the command keeps at
  most that much, as much as the largest JSON written so far (16 MiB,
  indented, for the largest of the files below). The output is the same
  byte for byte: over the public corpus's tuning and held-out sets, the
  shared corpus's PDF and XPS files and the fixtures (1,749 files,
  held-out files run and counted only), as JSON with one input and with
  several, each with spans and without, and as Markdown with one input
  and with several, standard output, standard error and the exit status
  are those of the command before. Measured with the processor's
  instruction counter over the whole process (every thread),
  `gofastpdf -workers 1` over the 1,749 files as JSON with
  `GOMAXPROCS=1`, the code before, the code before with only core
  v0.2.4, and this change in turns, best of 5: 36.43 to 33.82 billion
  instructions (-7.2%): core v0.2.4 alone -1.2%, and `AppendJSON` a
  further -6.0%. Peak resident memory, least of 5 runs: 194.8 to
  196.3 MiB, where the runs of one build differ by up to 55 MiB.

## v0.7.0 (2026-12-02)

- **go-fast-core v0.2.2**, in place of v0.2.0 (v0.2.1 came between). Of its changes, `xmlscan`, with which
  the parts of XPS and OpenXPS documents are read, now matches an end tag to its start tag byte for byte and
  takes a prefix that is not declared as an error, as XML requires (the XML packets kept as stored data are
  read with `Recover`, which is unchanged). Over the shared corpus's XPS
  and Factur-X files, the fixtures and the public corpus (1,749 files, the held-out ones run and counted
  only), as JSON with spans, the output is byte for byte the same.
- **The operands of a content stream hold no pointer**: where its text is in the stream, not a slice of
  it (`content.Operand`; the scanner gives the text, `Scanner.Raw`, `Float`, `AppendString`). The stack of
  operands costs the garbage collector nothing to look through, and an operand is 32 bytes, not 40. The
  text of operands read before a stream ends, for an operator in the next one, is kept by the scanner
  for the page. Instructions (bench/compare.sh, best of 3): the scanner -10.7%, extraction -0.6% to -1.3%
  (`gutenprint-manual` -1.3%), XPS unchanged; the output is the same.
- **The values of form fields are placed by a search**: the last block that starts above a field's middle
  is found among the blocks sorted by their tops, not by looking at every block for every field (up to
  65,536 fields times the blocks of the page). A page of 60,000 fields and 1,000 blocks: 4.43 to 3.90
  billion instructions (-12%), the same output. The notes of annotations that mark text, placed by the
  blocks their boxes cover (above), look at no more than 16 million blocks times boxes on a page; past
  that they go at the end of the page.
- **What the metadata packet says beyond the document information is found without the quadratic.** A
  value was looked for in every text said before it, which grows with each property kept: a packet of
  64,000 values in four bags (3.5 MB) took 19.4 seconds. It is looked up so until that has cost 16 times
  the size of the packet and of what was said, and then by an index of the packet's values and of the
  items of their lists (Aho-Corasick, `substrings.go`), shown each text said once: the same packet 0.09
  seconds (449.8 to 1.5 billion instructions, -99.7%); a packet of one bag of 16,000 values, 97 million
  instructions as before. The values kept are the same: a test holds the index to the lookup on random
  values that occur in each other often, and `FuzzSubstrings` to a search of each text (CI fuzzes it).
- **The README has a "Not read" list for PDF**, as it had for XPS.
- **`input.ambiguous` when a hybrid file's cross-reference table and stream disagree**: an object that
  the table of a section puts in one place and the stream it names (`/XRefStm`) in another is read
  differently by a program that knows only tables and one that reads the stream. The message counts
  such objects; the table's place is read, as before. A free entry of the table for an object the stream
  places is how such files are written, and is not counted.
- **Associated files (`/AF`) are attached files**: those of the catalog, of a page, of an annotation, of
  an XObject a page draws and of a structure element of its content (PDF 2.0, PDF/A-3) are handed to the
  `Child` extractor like the files of `EmbeddedFiles`, each once (by its object) however many of these
  name it. Only `EmbeddedFiles` and file attachment annotations were read; a file associated with a page
  or a part of it, and not also embedded by name, was neither extracted nor listed.
- **A form field's tooltip (`/TU`) is read**: its alternate name, what a screen reader says for it and
  often its only label, as an `attribute` note (`attribute` "TU") with the field's name, before its value,
  once for the field however many widgets show it (each radio button of a group can have its own, each
  said once), as go-fast-html gives `title`. The field of a widget
  is read once for all of what is taken from it (it was read up to three times).
- **What a signature says of itself is read**: its `/Name`, `/Reason`, `/Location` and `/ContactInfo`,
  each an `attribute` note at the signature field, with the field's name (`field`) and the entry
  (`attribute`), as go-fast-ooxml gives a signature line's. The signature itself is not read.
- **The images of a tiling pattern are listed**, once on a page, at the box of the largest area the
  pattern fills there (the paths filled while it is the fill colour, `/Pattern cs /P1 scn`), with the ID,
  size and data of the image as any other. They were not listed at all, though "a block for every image"
  was said. Once a page, not once an area: patterns are textures more often than pictures, and one that
  fills the 50 bars of a chart or the 150 rules of a table would be 50 or 150 image blocks; and not at a
  box around all its areas, which put a table drawn with such rules under a picture and lost it. An image
  that several patterns of a page tile (a chart gives each bar a pattern of its own, of one image) is
  listed once. Over the tuning set, 38 images in 16 files: 2 a page in the charts of PDF.js's tracemonkey
  paper and its variants, one a page in a table of `govdocs1-000/000012.pdf`. The cell is read once per
  pattern on a page (at most 256), for its images only: the text of a cell repeats where the tiling puts
  it and is not read, nor its paths. Listing costs little: the fill colour is resolved
  at `scn` and the path followed only while a tiling pattern is the fill colour (a shading pattern is
  none); a cell that can draw no image (no inline image in its content, and no XObject it names that is
  an image or a form that can draw one) is not run, and the file's later pages know it. Against
  following every pattern and running every cell (best of 3, one worker): PDF.js's
  `tiling-pattern-box.pdf` -26.5%, `perf_shadings_axial_radial.pdf` -31.7%, `issue15716.pdf` -39.2%,
  `tiling_patterns_variations.pdf` -6.1%, `transfer_maps.pdf` -4.3%, `issue18816.pdf` -3.2%,
  `perf_patterns_tiling_colored.pdf` -1.8%; the benchmarks within 0.2% (Resolve +1.0%); the output is
  the same, byte for byte.
- **The command has `-spans`**, as every go-fast command does: bold, italic and links as spans, and the
  names of destinations as anchors (`Options.Spans`).
- **An image that is a link has `Image.Href`**, with `Options.Spans` or without (core v0.2.0: it belongs
  to the image, as its ID does). In a tagged PDF, the link annotation that the `Link` element holding the
  image's `Figure` refers to (OBJR); otherwise a link annotation that covers the image by the rule that
  makes a word the text of a link, of several the one that covers the most of it. In an XPS document, a
  path or canvas with a `NavigateUri` around the image. Without spans, the links of a PDF page are read
  only for a page with an image block, when the first image asks for its link: reading every page's links
  for it cost PDF.js's `bug1978317.pdf` 13% more instructions and a third more allocations, and
  `gutenprint-manual` looked up a named destination for every link. Measured against reading them all
  (best of 3, one worker): `bug1978317.pdf` -7.4%, the benchmark `gutenprint-manual` -1.2%, the tuning
  set and shared corpus as one batch -0.48%; the output is the same, byte for byte.
- **The comment of a highlight, an underline, a strikeout or a squiggly line goes after the text it
  marks**, as go-fast-ooxml puts a comment after the paragraph it is on (rule 9: only notes at a point of
  the page go to its end). In a tagged PDF, after the content that comes before the annotation's `Annot`
  element in the order of the structure tree; otherwise after the block that its `/QuadPoints` cover
  most. One without either, sticky notes and stamps stay at the end of the page.
- **What a link (or another annotation that is not markup) writes in its `/Contents` is an `attribute`
  note at its place**, with `Attrs["attribute"]` "Contents", as go-fast-html gives `aria-label` and
  `title`. It was a reviewer's `comment` at the end of the page: TCPDF writes its address in every link's
  Contents, and Word's accessible exports describe each link there. The markup annotations (ISO 32000-1,
  12.5.6.2: sticky notes, highlights, stamps, ink) stay comments. Not markup: Link, Screen, Movie, 3D,
  RichMedia, PrinterMark, TrapNet, Watermark.
- **XPS: text after the end of the archive is kept**, in the stored part as `after_end`, as go-fast-ooxml
  keeps it and as a PDF's text after its last `%%EOF` is; the stored part has `input.trailing_data`.
  Only the number of bytes was said. **`input.trailing_data` is a warning**, for a PDF and an XPS
  document, as go-fast-ooxml gives it; it was info. Bytes that are not text are left out of the output,
  and content left out is never info (core v0.2.0).
- **go-fast-core v0.2.0 (schema 0.3)**, in place of v0.1.34. The JSON says `"schema_version": "0.3"`.
  - An attached file past `Limits.MaxDepth` is a cut like any other: core gives its stub
    `limit.exceeded` (error), no longer `child.not_extracted`.
  - `Validate` rejects a block marked `Continued` after a block of its kind in its own part. A
    paragraph went on from the page before as the first paragraph *in view* of its page, so a page
    whose text without ink came first (laid out apart, before the rest) had the mark on its second
    paragraph: one file of the tuning set (`govdocs1-000/000282.pdf`, 23 pages). A block now continues
    one of the page before only as the first block of its kind on its page; such a page loses the mark.
  - `part.no_text` was already info; go-fast-pdf wrote no `generator`.
- **`input.active_content` counts what is meant to run, worded by core's `ActiveContentMessage`**
  ("2 scripts (read as text into the stored part), 1 action that starts a program or opens a file; none of
  it is run"). It said "the document has scripts or actions that start a program; none was read or
  run", though every script is read as text, stored, on its page or in the stored part. Each script
  (a JavaScript action, or a script of the name tree) and each Launch action counts once however often
  it is named, as places count for `input.external_reference`.
- **The limits on text and on decoded bytes are worded by core's `TextLimitMessage` and
  `DecodeLimitMessage`**, as in every library: "the limit on text (Limits.MaxTextBytes) was reached;
  part 2 is cut there and what follows it is not read", "the limit on decoded bytes
  (Limits.MaxDecodedBytes) was reached; the data of some images is not included". They said "the
  document decodes to more than the limit of N bytes" and "the text and the blocks of the document are
  more than the limit on text of N bytes"; the error that `File.Parts` ends with says the same. The
  limits on one stream (`Extractor.MaxStreamBytes`) keep their own wording.
- **XPS: documents of the sequence past the 65,536th, and documents the package does not have, are
  said.** The first were dropped with their pages and no warning; they give `limit.exceeded` with their
  number. A document that the sequence names and the package does not have gives
  `input.stream_damaged` (warning), with how many. No XPS file of the shared corpus has either.
- **A tagged table too large to be given as a table says so.** A table of the structure tree (or of an
  XPS document's story fragments) whose grid is more than 262,144 cells, rows times columns, was read as
  paragraphs with no warning; its page now has `limit.exceeded`, with the number of such tables. The
  bound stays (unlike the 4,096-row bound on a table found by alignment, removed in v0.1.34's round): it
  bounds the grid a table block gives, rows times columns, which the widest row and the longest column
  make, so it grows as the square of the cells of the tree (a row of n cells and n rows of one cell are
  n by n), not as the input. No file of the tuning set has such a table.
- **A name too long to be an anchor is counted.** A named destination, an identifier of a structure
  element or an XPS link target longer than 512 bytes was left out silently; it is still no anchor (a
  name cut short names nothing), and `limit.exceeded` now counts such names and their bytes: on the
  page for an identifier, on the document for a destination or a link target.
- **What the bounds of go-fast-core's XML scanner cut is reported**, in its words
  (`Stats.CutMessage`): of the metadata packet and an XFA form's data, each bound once on the document
  (attributes past the 256th of one element were reported already; now also values, names and namespace
  declarations cut, entity references not expanded, elements nested past 512 read as part of their
  ancestor); of an XPS document, on the page for the parts of a page (its markup, resource
  dictionaries, story fragments) and on the document for the others (the sequence, the documents, the
  properties, the outline, the signature definitions). Before, only the attributes of a packet were
  counted.
- **The document information's own entries are `custom_property`, with their name in `Attrs["name"]`**
  (core v0.2.0: every library gives a property the author or a program defined so). They were
  `document_variable`, which is Word's variables for fields and macros. The text stays "name: value".
  `-stored=custom_property` selects them in the command; `-stored=document_variable` selects nothing in
  a PDF now.
- **`input.unread_content` counts the media and the dynamic XFA forms that are not read.** A warning of
  the document, as `input.external_reference` is, worded by go-fast-core's `UnreadContentMessage`
  ("3 RichMedia annotations, 2 audio or video clips, 1 3D model"). Counted, once for each annotation or
  form:
  - "audio or video clip": a sound or a movie annotation; a screen annotation that a rendition action
    plays in (by the action's `/AN`, once however many actions play in it; a rendition that names no
    screen counts as itself); a sound that a sound action holds. The name is go-fast-ooxml's and
    go-fast-msbin's for a sound or a video on a slide. A screen annotation that plays nothing, and an
    action that only stops a clip or runs a script, hold no clip and are not counted.
  - "RichMedia annotation"; "3D model", for a 3D annotation.
  - "XFA form template (dynamic form text not read)": the template of a dynamic XFA form, one whose
    catalog says `NeedsRendering true` and whose form has a template. Its pages show what a viewer
    without XFA shows, and its text is in the template, which is not read (its filled-in data is, in the
    stored part, as before). A static form draws its text on its pages, where it is read, and is not
    counted.
  An annotation listed on several pages, or twice on one, counts once; what is on a page that is not
  extracted is not looked at, as for scripts. The note of such an annotation (`/Contents`) is read as
  before. XPS and OpenXPS have no audio, video or model of their own: an XPS document raises none.
  Over the public corpus's tuning set (1,089 files) and the shared corpus's dev PDF and XPS files (4
  Factur-X, 11 XPS), 22 files gain the warning and nothing else in their JSON changes: 21 PDFium and
  PDF.js XFA tests "1 XFA form template (dynamic form text not read)", and PDF.js's
  `multimedia_annotations.pdf` "3 audio or video clips, 2 RichMedia annotations"; no file of the
  shared corpus has any. No other file's JSON changes.
- **go-fast-core v0.1.34**, in place of v0.1.33. No file of the corpora gives another document; what
  reaches go-fast-pdf of it:
  - `UnreadContentMessage`, the one wording of `input.unread_content`, which go-fast-pdf now raises
    (below) and words with it.
  - Code pages 437 and 850, and GB18030's two-byte table now the Encoding Standard's (20 pairs
    corrected). go-fast-pdf reads the legacy Chinese, Japanese and Korean encodings of a PDF by the CMaps
    built into it (Adobe's), not by core's `charset`, and reads a PDF's metadata packet and XFA data as
    UTF-8, or UTF-16 by its mark, whatever their XML declaration says: neither changes. A part of an XPS
    document is read in the encoding its XML declaration names (though XPS allows only UTF-8 and
    UTF-16): a page that declares code page 437 or 850 (`ibm437`, `cp850` and their aliases) failed as an
    encoding core did not know, and is now read; one in GB18030 has the corrected characters (0xA3A0 an
    ideographic space, not a character of the Private Use Area). No XPS file of the shared corpus
    declares anything but UTF-8.
  - Package `order` is for the drawn pages of Office files; go-fast-pdf does not use it.
  - Over the public corpus's tuning set (1,089 files) and the shared corpus's XPS and Factur-X files (15),
    JSON and Markdown are the same as before for every file.
- **A table found by how its text lines up is one table however many rows it has.** A region of rows
  ended after 4,096 rows and the rows after it started a new one (`maxTableRows` in
  `internal/layout/aligned.go`), so a longer table came out as several table blocks: a cut by count,
  which no go-fast library makes (core's README: not a text splitter). The bound is gone. It bounded no
  work either: the regions of a page follow one another, and each row is looked at once, so the rows of
  a page cost the same whether they make one region or several. Measured on pages of 1,000 to 64,000
  rows (instructions of one extraction, one worker), the cost per row stays the same: a grid of 4
  columns 40,000 to 43,000 instructions a row with the bound and without it, 30 columns 326,000 to
  350,000, a column of short lines 10,000 to 11,000, rows with a gap that moves from row to row 19,000
  to 21,000. What bounds such a table is what bounds the page: the text budget and the 16 MiB or
  524,288 pieces of text of one page, with `limit.exceeded`. The README's limitation from the last
  change goes, and the README says this with the tables. No file of the public corpus's tuning set (1,089
  files) or of the shared corpus's XPS and Factur-X files (15) gives another document, as JSON or as
  Markdown.
- **go-fast-core v0.1.33**, in place of v0.1.31. Of what core changed since, `ExternalReferenceMessage`
  reaches go-fast-pdf (below). The rest needs nothing new: `fieldcode` reads Word fields; rules 8 and 9 were
  met (v0.6.7); `Image.Href` is for a picture that is itself a link, and a PDF link is an area of the page,
  not a picture's; rule 10 is for one frame or shape that holds a picture and text, which a PDF page and an
  XPS page do not declare; and a tagged table's header rows could already be all its rows.
- **`input.external_reference` gives the number of places that point outside the document**, worded by
  core's `ExternalReferenceMessage` as in every go-fast library, with what they are as its detail: `3
  references to files or addresses outside the document (a stream whose data is in another file, actions
  that go to other files or start them); nothing was fetched`. It said only "the document refers to files or
  addresses outside itself other than by links". What raises the warning does not change. A place is
  counted once however often it is drawn or named (core's README): a stream or an action by its object
  number, so that an image drawn on every page is one; an action written inside an annotation or a form
  field by that object and its order there, so that a button that is both a field and an annotation, read
  as each, is one; in an XPS document each element that names a resource outside the package, by its part
  and its place in it, so that one in a resource dictionary that several pages read is one. A page read
  twice through a `File` counts nothing twice. The kinds: a stream whose data is in another file, a page
  of another document drawn on a page (a reference XObject), an action that goes to another file or starts
  one (`GoToR`, `Launch` naming a file), one that sends a form (`SubmitForm`), one that loads data
  (`ImportData`), and for XPS a resource outside the package.
- Over the corpora (the 1,650 files of the public corpus, 1,089 tuning and 561 held out; 1,617 more of
  the soak sets and the fixtures; the 18 XPS and Factur-X files of the shared corpus), JSON against main:
  the same 22 files have the warning as before, and only its message changes (4 tuning files, 3 held-out,
  15 others); 1 to 18 places each. Of the 19 not held out, 17 have actions that go to other files or
  start them and 2 an action that sends a form. Every other file gives the same output. The message is
  the same with 1 worker and with 8.

## v0.6.7 (2026-11-30)

go-fast-core v0.1.31. Nothing of go-fast-pdf changes but the pin: no file of the corpora gives another
document, and nothing of the API changes.

- **go-fast-core v0.1.31**, in place of v0.1.27. Of what core changed since, one function reaches
  go-fast-pdf: `clean.Plain`, which v0.1.30 made find printable ASCII eight bytes at a time, with the same
  test. go-fast-pdf calls it through `opc`, for the names of an XPS file's parts and the targets of its
  links that are not short plain ASCII. The rest is in core's `blocktext`, which go-fast-pdf does not use.
  - Core's README rules for extractors 5 to 9 (blocks made of several paragraphs, and where notes go)
    need nothing new: go-fast-pdf gives display reasons to whole blocks only, the blocks it makes of
    several lines (the notes of annotations, a table written as lines) carry no spans, the notes of a
    page's annotations follow the page's own content, and a footnote stays where it is printed.
  - No file of the corpora gives another document: JSON with spans, Markdown, and Markdown and text
    without hidden and no-ink content are the same as v0.6.6's for every file, the XPS files with
    them, and every result with spans is valid.

### Checked before the release

On the code that is tagged: the 3,186 files of the corpora (50,995 pages) read in processes of their own,
three times, with no crash, hang or memory failure and every result valid with spans, at most 2.4 s and
677 MiB for a file; instructions per operation of the 12 benchmarks that count them between 0.2 percent
fewer and 0.2 percent more than v0.6.6's, a median change of 0.0 (`bench/v0.6.7.txt`); fuzzing of its 30
targets for an hour each on machines of four processors, 120 processor hours and 4.16 billion inputs, with
nothing found.

## v0.6.6 (2026-11-29)

go-fast-core v0.1.27, on which core is settled. go-fast-pdf already keeps its rules for spans. Nothing of
the API changes, and no file of the corpora gives another document.

- **go-fast-core v0.1.27.** Its rules for spans (v0.1.26): a style or link covers no white space at its
  ends, the no-break spaces included, and `Validate` checks it; display reasons cover what the file
  declares, white space included, and `DisplayedText` and the renderers only take their ranges out; the
  Markdown renderer writes one link for one link's spans with only white space between them. v0.1.27
  makes core faster and changes no output.
  - go-fast-pdf already keeps the first rule, and gives display reasons to whole blocks only, never to
    spans, so taking them out cannot leave two spaces.
  - No file of the corpora gives another document: JSON with spans, Markdown, and Markdown and text
    without hidden and no-ink content are the same for every file.

### Checked before the release

On the code that is tagged: the 3,186 files of the corpora (50,995 pages) read in processes of their own,
three times, with no crash, hang or memory failure and every result valid with spans, at most 2.5 s and
749 MiB for a file (the peak differs from one run to the next: v0.6.4 and v0.6.5, read the same way on
the same day, reached 585 to 740 MiB); instructions per operation of the 12 benchmarks that count them
between none and 0.4 percent more than v0.6.5's, a median change of less than 0.1 percent
(`bench/v0.6.6.txt`); fuzzing of its 30 targets for an hour each on machines of four processors,
120 processor hours and 3.55 billion inputs, with nothing found.

## v0.6.5 (2026-11-29)

go-fast-core v0.1.25. Page labels, the Roman numerals that end a table-of-contents entry and the spans of
a block whose marker is taken out are core's to make now. Nothing of the API changes, and no file of the
corpora gives another document.

- **go-fast-core v0.1.25.** The XML scanner hands out an element's whole name at its start tag, also past
  1,024 bytes (v0.1.19). What v0.1.24 and v0.1.25 change, `blocktext` and `hidden`, go-fast-pdf does not
  use.
- **Page labels and the labels of a table of contents are core's `label`.** go-fast-pdf wrote Roman
  numerals and letters for page labels, and recognised Roman numerals at the end of a table-of-contents
  entry, with code of its own; `label.RomanN`, `LettersN` and `ParseRoman` do it now, for every go-fast
  library.
  - A page label in Roman numerals past 64,999, or in letters past 1,664, is written in digits. It was a
    value cut short: 64 Ms and the rest, or one letter 64 times, which names another page.
  - Only a well-formed Roman numeral of at most 399 ends a table-of-contents entry. Strings of the same
    letters that are no numeral, such as "ivi" or "xcl", were taken for one.
  - No file of the corpora gives another document.
- **The spans of a block whose marker is taken out of its text** (a list item, a footnote) are moved
  with core's `AppendSpansIn`.
- **CI prints a failing fuzz input** and keeps it as a file of the run, so that it can be added as a test.

### Checked before the release

On the code that is tagged, with core v0.1.25: the 3,186 files of the corpora (50,995 pages) read in
processes of their own, three times, with no crash, hang or memory failure, at most 2.9 s and 713 MiB
for a file, and the same output as v0.6.4 for every one; instructions per operation of the 12
benchmarks that count them between 0.5 percent fewer and 0.2 percent more than v0.6.4's, a median
change of less than 0.1 percent. With core v0.1.23, whose code that go-fast-pdf compiles is the same
(`678a110`): the same reading, at most 3.0 s and 740 MiB for a file (v0.6.4, read the same way on the
same day, at most 2.7 s and 706 MiB: the peak differs from one run to the next); the benchmarks of
`bench/v0.6.5.txt`; fuzzing of its 30 targets for an hour each on machines of four processors, 120
processor hours and 3.81 billion inputs, with nothing found.

## v0.6.4 (2026-11-28)

The metadata packet of a PDF and the data of an XFA form are read with go-fast-core's XML scanner, as
XPS is. Nothing of the API changes, and no file of the corpora gives another document.

- **The metadata packet and the data of an XFA form are read with go-fast-core's XML scanner.**
  go-fast-pdf had a scanner of its own for them, the fourth in the go-fast libraries. Of the 3,186 files
  of the corpora, none gives another document. What differs is at the edges: markup that is not well
  formed is read on through the fault, where the reading stopped at it, and a tag named by a control
  character alone is text, not an element. A one-page document with a packet takes about 1.7 percent
  more instructions; a long one, none that can be measured.

### Checked before the release

On the code that is tagged: the 3,186 files of the corpora (50,995 pages) read in processes of their own,
three times, with no crash, hang or memory failure, at most 2.4 s and 662 MiB for a file; instructions
per operation of 11 of the 12 benchmarks that count them between 0.4 percent fewer and 0.1 percent more
than v0.6.3's, and 1.7 percent more on the twelfth, a document of one page with a metadata packet
(`bench/v0.6.4.txt`); fuzzing of its 30 targets for an hour each on machines of four processors, 120
processor hours and 3.75 billion inputs, with nothing found.

## v0.6.3 (2026-11-28)

go-fast-core v0.1.18, and one correction for XPS: a title, a property or the description of an image that
is longer than is kept is cut between two characters. Nothing of the API changes, and no file of the
corpora is read otherwise.

- **go-fast-core v0.1.18.** Its XML scanner hands out names that are valid UTF-8, as it does text since
  v0.1.17: a byte of an element or attribute name that is part of no character is counted with the
  others in the warning of an XPS page or document.
- **XPS: a string cut at its bound is cut between two characters.** The title of an outline entry or a
  core property longer than 64 KiB, and the description of an image longer than 4 KiB, were cut at the
  byte: a cut inside a character left U+FFFD at the end of the text. They are cut with core's
  `charset.CutUTF8`.

### Checked before the release

On the code that is tagged: the 3,186 files of the corpora (50,995 pages) read in processes of their own,
three times, with no crash, hang or memory failure, at most 2.5 s and 662 MiB for a file; instructions
per operation of the 12 benchmarks that count them between 0.3 percent fewer and 0.5 percent more than
v0.6.2's, a median change of 0.0 (`bench/v0.6.3.txt`); fuzzing of its 30 targets for an hour each on
machines of four processors, 120 processor hours and 3.95 billion inputs, with nothing found.

## v0.6.2 (2026-11-28)

go-fast-core v0.1.17. What go-fast-pdf did for itself for XPS and the other go-fast libraries need too
is core's now: the test of what protects an encrypted package, the giving back of bytes counted to a
page, and the check that text is valid UTF-8. Nothing of the API changes. The words of two messages
change, and the address of a link with a byte that is no character keeps it as U+FFFD.

- **go-fast-core v0.1.17.** Three things that go-fast-pdf did for itself are core's now, shared with the
  other go-fast libraries. No XPS file of the corpus is read otherwise, and PDF is not touched.
  - **What protects an encrypted package** is told by core's `envelope`, with its words. The message for
    a package protected with a password now says "with a password or for the owners of certificates".
  - **The bytes counted to a page are given back to the package** with `opc.Package.Refund`, where a
    negative count to `Charge` was used.
  - **Valid UTF-8 is the XML scanner's to see to.** go-fast-pdf no longer mends the text of a page
    itself. A page whose parts have bytes that are part of no character has the warning
    `text.unmapped_glyphs` with their number, in the words the go-fast libraries share: "N byte
    sequences are not valid UTF-8 and are read as U+FFFD"; it said "text on the page has bytes that
    are no characters; they appear as U+FFFD", for the text of the page alone. The document says the
    same of its properties, outline and signature definitions. The address of a link with such a byte
    keeps it as U+FFFD, where the byte was dropped.

### Checked before the release

On the code that is tagged: the 3,186 files of the corpora (50,995 pages) read in processes of their own,
three times, with no crash, hang or memory failure, at most 2.4 s and 745 MiB for a file; instructions
per operation of the 12 benchmarks that count them between 0.2 percent fewer and 0.3 percent more than
v0.6.1's, a median change of +0.05 (`bench/v0.6.2.txt`); fuzzing of its 30 targets for an hour each on
machines of four processors, 120 processor hours and 4.06 billion inputs, with nothing found.

## v0.6.1 (2026-11-27)

go-fast-core v0.1.15, and one more warning for XPS. Nothing of the API changes, and no file that was
read is read otherwise: an XPS document with character references that name no character has a warning
it did not have.

- **go-fast-core v0.1.15.** Its XML scanner counts the character references below. XPS and PDF read as
  fast as before and give the same output: the changes to the scanner's speed in v0.1.14 make no
  difference that can be measured here.
- **XPS: character references that name no character are reported.** A reference such as `&#0;`, to a
  surrogate or to a number past U+10FFFF was read as U+FFFD and nothing said so. The page whose parts
  have such references now has a warning `text.unmapped_glyphs` of its own with their number, and the
  document one for those in its properties, outline and signature definitions, in the words the go-fast
  libraries share: "N character references name no character (&#0;, a surrogate or a number past
  U+10FFFF) and are read as U+FFFD".

### Checked before the release

On the code that is tagged: the 3,186 files of the corpora (50,995 pages) read in processes of their own,
three times, with no crash, hang or memory failure, at most 2.3 s and 745 MiB for a file; instructions
per operation of the 12 benchmarks that count them between 0.4 percent fewer and 0.6 percent more than
v0.6.0's, a median change of 0.0 (`bench/v0.6.1.txt`); fuzzing of its 30 targets for an hour each on
machines of four processors, 120 processor hours and 3.58 billion inputs, with nothing found.

## v0.6.0 (2026-11-27)

XPS and OpenXPS. The library reads two more formats, whose pages are fixed layouts as those of a PDF
are, into the same parts and blocks. Nothing is taken from the API of v0.5: it gains `FormatXPS`,
`FormatOpenXPS`, `File.Format` and the warning `xps.font_unreadable`, and `Extractor.Formats` lists
three formats. PDF files are read as before, byte for byte on the test files.

On the 14 public XPS files of the shared go-fast corpus, 11 are read and 3 are refused as encrypted. Of
the words PyMuPDF reads, run as a separate program, 99.2 percent are in this library's output on the
453-page specification of the format, the rest being list markers, which are in `Marker`, and
hyphenated words joined; on the other 10 files every word is, the 3 held-out files among them.

- **XPS and OpenXPS documents are read.** They are packages whose pages are fixed layouts, as those of a
  PDF are, and from the placed text on they are read by the same code: reading order, paragraphs,
  headings, lists, tables, running headers and footers, footnotes, paragraphs over page breaks.
  `Source.Format` is `xps` or `oxps` (`FormatXPS`, `FormatOpenXPS`), told by the package and never by the
  name of the file; `File.Format` says it of an open file, and `Extractor.Formats` lists the three. The
  package, its XML and the bounds on what it decompresses to are go-fast-core's (`opc`, `xmlscan`,
  `cfb`), which every go-fast library that reads packages shares.
  - Text is placed by the advances a page states, or else by the font's, read from the font program in
    the package (obfuscated or not, a face of a collection by its number). Text written from right to
    left is given in reading order and stays so. Glyphs without text are read by the font's table of
    characters turned round.
  - Page sizes and boxes are in points, as for PDF. The metadata is the package's core properties.
  - Ligatures and presentation forms are written as their letters, as for PDF.
  - Text of an element without a fill, or whose fill or opacity is fully transparent, is `no_ink`:
    the file's own declarations, and nothing else.
  - A page with damaged markup keeps what stands before the damage (`input.stream_damaged`). Text in a
    font the package lacks is read, with the new warning `xps.font_unreadable`. An encrypted package
    (rights management) is refused with `ErrUnsupported` and what it is.
  - Paths are followed as in PDF: painted thin boxes and lines along the axes are the rules of tables,
    painted filled boxes the grounds of cells. What the file declares to paint nothing (no fill or
    stroke, a fully transparent colour, an opacity of 0) is neither: the areas of links are written
    that way.
  - A path filled with an image is an image block: its ID is the part's name, its media type and size
    are read from the image, its bytes with `ImagesData` are the part's (PNG, JPEG, TIFF, JPEG XR),
    and its text is what the file says it shows (`AutomationProperties.HelpText`, or `Name`).
  - Resource dictionaries are followed, in the page or in a part of their own, for brushes, geometries
    and transformations. One outside the package, or an image outside it, is not fetched
    (`input.external_reference`). The content of a visual brush is read where the brush paints.
  - The outline a document declares is `Document.Outline`, each entry with its page (by number or by a
    name the document lists as addressable). With `Options.Spans`, elements that name an address
    (`NavigateUri`) make the words they cover links, to the address or to `#page=N`, and the names the
    document lists as addressable are `Loc.Anchor` of the blocks that begin there.
  - Story fragments are used as the structure tree of a tagged PDF is: declared paragraphs bound the
    paragraphs (which stay `inferred`, their text being put together from the page), declared list
    items and tables are `native` (a table the page does not bear out is text again), the order of
    the fragments is evidence of the reading order, and a fragment declared the header or footer of
    its page gives header and footer blocks.
  - What a signature definition says its signature is to mean is a `note` of the page it names. Markup
    of a later version of the format (`AlternateContent`) is passed over for its fallback. Bytes after
    the end of the archive are reported (`input.trailing_data`).
  - The limit on decoded bytes is counted page by page, a font with the first page that uses it: a
    document it cuts ends at the same page for any number of workers.
  - Not read: print tickets and thumbnails; the signer, date and place of a signature definition;
    digital signatures.
  - PDF files are read as before: their output is byte for byte that of v0.5.0 on the test files.
- **go-fast-core v0.1.13.** Its `opc`, `xmlscan` and `cfb` read the package, its XML and the envelope of
  an encrypted package.

### Checked before the release

On the code that is tagged: the 3,186 files of the corpora (50,995 pages) read in processes of their own,
three times, with no crash, hang or memory failure, at most 2.5 s and 625 MiB for a file; instructions
per operation of the 10 benchmarks that count them for PDF between 0.5 percent fewer and 0.7 percent more
than v0.5.0's, a median change of 0.0 (`bench/v0.6.0.txt`); fuzzing of its 30 targets for an hour each on machines of
four processors, 120 processor hours and 3.88 billion inputs, with nothing found. A first campaign, on
the code before its last change, found one thing after 17 minutes: an XPS image whose description was
only a space gave a block with white space for its text. It is fixed, and its input is a test.
The 10 small public XPS files that are not held out were read cut at 40 places each and in 120 copies
each with 8 bytes changed: of the 1,600 copies 713 were read and 887 refused, none with an internal
error or a document outside the contract of the shared model. The 453-page specification of XPS takes
0.58 s on one thread and 0.13 s on eight. The table of the README that compares the library with others
is measured again: on its 8 documents the library reads 9,387 pages a second (9,187 at v0.5.0).

## v0.5.0 (2026-11-26)

Tables in files without tags, paragraphs and footnotes. Nothing is taken from the API of v0.4: it gains
`Extractor.NoOffPageText`, and blocks of kind footnote. What changes is which tables are found, where
paragraphs end, and what a note at the foot of a page is.

On 86 tagged files, their tags taken away and the result compared with what the tags say (21 French and
English documents from the web, 65 of the corpora), v0.4.0 against this release: the rows of tables
that are exactly those of the tags go from 36.4 to 56.3 percent in the documents from the web and from
58.7 to 66.1 in the corpora; the paragraphs that are right from 88.0 to 91.2 and from 81.1 to 81.5
percent; of the blocks marked headings, those that are headings from 45.1 to 50.6 and from 49.9 to
50.9 percent, and of the headings of the tags those found from 67.2 to 66.9 and from 78.3 to 77.9.
Each change below says what it costs, and what it was held against.

- **go-fast-core v0.1.11.** Its renderers join a continued block to the block it continues past the
  footnotes between them, and write the footnotes after it. The rendered text and Markdown of a
  paragraph that goes on to the next page over footnotes is one paragraph, as the JSON already said.

- **Footnotes are blocks of kind footnote, and a paragraph goes on to the next page past them.** A note
  at the foot of a page was a paragraph like any other, and it was the last of its page: a paragraph
  above it that goes on to the next page was not marked Continued there, and where the note itself ended
  without a full stop the next page was run on to the note. A paragraph is now a footnote when three
  things hold together: it starts with the mark of a note (a number of up to three digits before a
  letter that is not small or a quote, or up to three of the signs * † ‡ § before a letter), it is set
  smaller than the text of the document, and in its column it has text of the document above it and
  none below it. Its mark is its Marker, out of its text, and the renderers put it back in front. A
  note without a mark, as one that goes on from the page before, and a note set as large as the text
  stay paragraphs. The paragraph above the notes is the last of its page, and the block that goes on
  from it on the next page is Continued: it continues the nearest paragraph before it, as the shared
  model says. The renderers of go-fast-core, from v0.1.11, hold the footnotes until the paragraph has
  ended: the text and the Markdown have the paragraph whole and the notes after it.
  With the tags of 322 files taken away, each file counting once, against the library without this
  change: the paragraphs that are right go from 81.2 to 81.4 and from 78.9 to 79.1 percent in the two
  halves of the corpora (the second is held out), read as the shared model says, a continued block
  with the paragraph before it. The French and English documents from the web stay at 84.0 in the
  held-out half and go from 76.2 to 75.8 in the other, by two paragraphs of one file that are now one
  over a page break where the tags have each page's piece as a paragraph. 20 files do better and 8
  worse; in the held-out half of the corpora the 36 paragraphs that are no longer right are all such
  joins over a page break (38 more of them). Of the 948 footnotes the tags of these files name, 776
  are found. Of the 1,461 blocks marked that are long enough to compare, 1,058 are footnotes of the
  tags, 176 are paragraphs of the tags and 227 are not in the tags; of 54 of the last two read in the
  first halves, 8 were not notes (a footer with a page number, an address, short numbered lines) and
  the others were notes that the tags call paragraphs. The JSON of 412 of the 3,192 files changes and
  the text of 221; the instructions are as before.

- **The lines under the text of a first line with a term run on from it.** A first line with a term, a
  wide gap and then text ("Arsenic", the gap, "An element that is ...") is a line with two entries side
  by side, as is one with a mark that is not a known marker before its text. The lines under the text
  were cut off from it, for a line with entries and one without are not one paragraph. A line without
  entries that starts where the last of the two entries of the first line starts now continues that
  line, and is joined to it with a space as the lines of a paragraph are. A line that starts anywhere
  else, a first line with three entries and lines written from right to left are read as before.
  With the tags of 322 files taken away and their paragraphs compared with what the tags say, each file
  counting once, and against the library without the change before this one: the paragraphs that are
  right go from 79.8 to 80.4 and from 77.9 to 78.1 percent in the two halves of the corpora (the second
  is held out), and stay at 74.1 and go from 81.2 to 81.3 percent in those of the French and English
  documents from the web, which have few such lines. 23 files do better and 1 worse, by one paragraph.
  The short blocks of the tags found inside a longer block of ours go from 19.8 to 19.9 and from 20.0
  to 20.1 percent in the corpora, and stay as they are in the documents from the web. With both
  changes the four figures are 76.2, 84.0, 81.2 and 78.8 percent. Over the 86 files of the accounting,
  this change alone: 88.1 to 88.2 percent in the documents from the web, 81.0 to 81.2 in the corpora;
  the headings are as before. The JSON of 318 of the 3,192 files changes, of 684 with both changes; the
  instructions are as before.

- **A line that breaks off in a sentence does not end its paragraph.** A line that leaves room at its end
  for the first word of the next line was taken for the last line of a paragraph: the line was ended on
  purpose. Text set ragged is not always broken at the last word that fits. Lines are left short to make
  them more even or to keep words together, and such a paragraph was cut in two in the middle of a
  sentence. A line that fills seven tenths of its column, ends in a letter or a comma and is followed
  by a line that starts with a small letter now runs on into it. Two lines that start with the same
  single character and a space stay apart: the entries of a list whose mark is not a known marker.
  Writing without capitals is read as before.
  With the tags of 322 files taken away and their paragraphs compared with what the tags say, each file
  counting once, the paragraphs that are right go from 74.1 to 76.2 and from 81.2 to 83.9 percent in
  the two halves of the 21 French and English documents from the web, and from 79.8 to 80.6 and from
  77.9 to 78.6 percent in the two halves of the corpora (the second of each is held out). Of the files
  of the four halves, 72 do better and 3 worse (by 4 paragraphs in two, 1 in one). The short blocks of
  the tags (15 to 99 letters) that are found inside a longer block of ours, which is what joining too
  much would show in, stay at 8.1 and 10.8 percent in the documents from the web, and go from 19.8 to
  19.9 and from 20.0 to 20.2 percent in the corpora; most of those that were looked at are an entry of
  a table of contents or a sentence made whole. Over the 86 files of the accounting, the paragraphs
  that are right go from 88.1 to 91.2 percent in the documents from the web (those cut in two from 7.2
  to 4.1) and from 81.0 to 81.3 in the corpora; of the headings of the tags 66.9 percent are found,
  from 67.3, and 77.9, from 78.1. The JSON of 485 of the 3,192 files changes; the instructions are as
  before. In three files of the public corpus, made of words without meaning in three ragged columns,
  the order agrees a little less with that of `pdftotext` (by 1.5 to 3.1 points) now that their lines
  are paragraphs.

- **A line with a tab is a heading only when what stands before the tab numbers it.** A line set in bold
  or large type with one wide gap in it was taken for a heading with its number ("1.4", a tab, the
  title). Most such lines are two cells of a row: the heads of two columns ("Activities", "Outcomes"), a
  label and its figure. The text before the tab must now be what numbers a heading: one or two words
  ending in a number, a Roman number or a capital letter ("Chapter 3", "Annex B"), or one word with a
  digit in it ("ESI=1").
  With the tags of 163 files taken away and their headings compared with what the tags say: 142 fewer
  lines are marked as headings, of which 85 are not headings by the tags and 9 are (the others matched
  one in part). Each file counting once, the headings of the tags that are found stay at 61 and 88
  percent in the two halves of the French and English documents from the web, and go from 75.3 to 74.6
  and from 73.2 to 72.8 percent in the two halves of the corpora (the second of each is held out); a
  file with few headings loses one. Over the 86 files of the accounting, of the lines marked as headings
  in the documents from the web 50.6 percent are headings, from 49.2, and in the corpora 50.7, from
  50.1. The JSON of 296 of the 3,192 files changes, the text of 4; the instructions are as before.

- **Tables drawn with shades are found by the boxes of their cells.** Many tables of reports have no
  rules between their rows, or none at all: each cell is drawn as a box filled with a shade, the cells of
  a row side by side, often every other row. Such a table was looked for by the alignment of its text
  alone, and a cell of several lines was several rows. A filled box that stands edge to edge with
  another of the same height beside it is now the ground of a cell, and its edges are rules: they make a
  grid with the rules of the page, and the grid is a table as one drawn with rules is. A row of such
  cells under another with the same edges belongs to the same table when the text between them keeps to
  the columns, so the rows that are not shaded are rows too. A box by itself, boxes of unequal height
  (the bars of a chart) and boxes one over the other (the lines of a shaded paragraph) say nothing; what
  a box is filled with is not looked at. Shades are tried after the rules, for the text that no table
  drawn with rules has, and a box inside a grid of rules is left alone.
  With the tags of 203 files taken away and their tables compared with what the tags say, each file
  counting once, the rows that are right cell for cell go from 58 to 61 and from 52 to 57 percent in the
  two halves of the 19 French and English documents from the web, and stay at 60 and go from 51.7 to 52.4
  percent in the two halves of the corpora (the second of each is held out). Of the files of the four
  halves, six do better and two a little worse (by 1 and 4 points, both from the web, held out). Over
  the 86 files of the accounting, row by row: 46.7 to 56.3 percent in the documents from the web, 66.1 as
  before in the corpora; paragraphs are as before, and of the lines marked as headings in the documents
  from the web 49 percent are headings, from 46. 11 of the 3,192 files change; the instructions are as
  before. `Extractor.NoRuledTables` turns this off with the rules.

- **A rule drawn in pieces is one rule where a rule across it passes through the gap.** Some programs
  draw the border of each cell by itself, and where the rule between two rows crosses an upright border
  they draw that crossing as a piece of its own, a few points long. A piece shorter than six points is not
  kept as a rule, so the upright border was left in pieces that each met one level rule and no other:
  no grid, and the table was looked for by the alignment of its text, with a cell of several lines taken
  for several rows. Two pieces of one rule less than six points apart are now one where a rule of the
  other direction passes through the gap between them; a gap that nothing crosses stays a gap.
  With the tags of 203 files taken away and their tables compared with what the tags say, each file
  counting once, the rows that are right cell for cell go from 55 to 58 percent in the first half of the
  19 French and English documents from the web and stay at 52 in the second, and stay at 60 and go from
  51 to 52 percent in the two halves of the corpora (the second of each is held out). No file of the four
  halves does worse. Over the 86 files of the accounting, row by row: 45.4 to 46.7 percent in the documents
  from the web, 66.0 to 66.1 in the corpora; paragraphs are as before. 17 of the 3,192 files change.

- **Tables drawn with rules across them and none between their columns are found by their rules.** A
  rule over the table, one under its header and one at its end, or a rule between every two rows, make no
  grid, and such a table was looked for by the alignment of its text alone: among the text beside it on a
  page of several columns, with its columns taken from its first row, and never when its cells hold
  sentences of several lines. Level rules of one width, one under the other, now say where the table is.
  Its columns are the white space that runs down all its rows. Where it has three rules or more and its
  rows can be told from them, a row is what stands between two rules and the lines of a cell are its
  text; a body of rows of text under a header is split into them. Otherwise its rows of text are weighed
  as before, by themselves.
  With the tags of 203 files taken away and their tables compared with what the tags say, each file
  counting once, the rows that are right cell for cell go from 53 to 55 percent and from 47 to 52 percent
  in the two halves of the 19 French and English documents from the web, and from 58 to 60 and from 50 to
  51 percent in the two halves of the corpora (the second of each is held out). Over the 86 files of the
  accounting, row by row: 36.4 to 45.4 percent in the documents from the web, 63.0 to 66.0 in the
  corpora. Paragraphs are as before. 150 of the 3,192 files change; the instructions rise by 0.1 percent.

- **A space set wide with word spacing is a gap, and the cells it separates are found.** Some programs,
  Word among them, move to the next cell of a row with a space made wide by word spacing, and draw the
  cell where the space ends. The space was taken for part of the text before it: the text had no gap,
  the row was one piece ("Other 0.03299"), its box reached far past its letters, and the table was not
  found. Spaces at the end of a string that reach further than the font size are now the gap to what
  follows, and no part of the box. The same holds inside a string where the array takes the spacing back
  after its other spaces, which is how such a program makes one space of a line a tab; the spaces of a
  justified line, all as wide, are left as they are.
  With the tags of 203 files taken away and their tables compared with what the tags say, each file
  counting once: in the files of the corpora, the rows that are right cell for cell go from 49 to 58
  percent in the half that is read, and from 42 to 50 percent in the half that is held out. The 19 French
  and English documents from the web do not change: none is made that way. Paragraphs are as before (81.1
  and 81.0 percent right in the corpora, 88.0 in the documents from the web). 476 of the 3,192 files
  change. The instructions rise by 1 to 1.5 percent on the two manuals of the benchmarks, and by less
  than 1 percent elsewhere.

- **`Extractor.NoOffPageText`, and `--exclude-off-page` of the command, leave out the text outside the
  page.** Off by default: the document has everything the file holds, as before, and nothing changes for
  a caller that does not set it. With it, text that is wholly outside the visible box of its page (the
  crop box inside the media box) is not in the document: the notes of a printer beside the trim marks,
  text moved off a page and not deleted. A run of text that is partly on the page stays whole. Images,
  annotations and form fields are not looked at.

- **A hyphen at the end of a line is left out where the document shows that it is the line break's.** A word
  broken at a line end was joined with its hyphen, "décla-ration", since the page does not say whether the
  hyphen is the word's ("well-known") or the line break's: a search for the word did not find it. The document
  often says: where it has the two parts as one word in another place, and nowhere with a hyphen inside a
  line, the hyphen is left out. Otherwise it stays, as before. The words are those of the page, of the four
  pages after it and of the pages before it; a page read by itself (`Page.Part`) has its own. Words of fewer
  than four letters are not looked at.
  On 50 French and English documents from the web, 3,483 of the 4,841 hyphens at line ends are left out, in
  21 documents, and nothing else in their text changes; 70 of them, drawn at random from the half of the
  documents that is read, are all hyphens of the line break. In the 2,631 files of the corpora that are not
  held out, 32,706 are left out, in 465 files; of 9,893 in the half that is read, the ones that could be a
  compound ("pre-empt", "mid-band", "sub-part") are words that their document writes without the hyphen
  elsewhere. 481 of the 3,192 files change. A document without a hyphen at a line end pays nothing; on the
  two manuals of the benchmarks, which have them, the instructions rise by 3.3 and 3.9 percent.

### Checked before the release

On the code that is tagged: the 3,186 files of the corpora (50,995 pages) read in processes of their own,
three times, with no crash, hang or memory failure, at most 2.5 s and 680 MiB for a file; instructions
per operation within 0.8 percent of v0.4.0's on 10 of the 12 benchmarks, with a median change of +0.5,
and 5.2 and 5.5 percent more on the two manuals with many tables, for the tables now looked for by
their rules and shades (`bench/v0.5.0.txt`); fuzzing of its 25 targets for an hour each on machines of
four processors, 100 processor hours and 3.19 billion inputs, with nothing found.
The table of the README that compares the library with others is measured again: on its 8 documents the
library reads 9,187 pages a second, where the table of v0.2.2, which had stood since, said 10,184; the
other programs are within 5 percent of what they were.

## v0.4.0 (2026-11-25)

Paragraphs and reading order. The API is that of v0.3; what changes is the text's division into
paragraphs, headings and list items, and the order of text with Hebrew or Arabic in it.

The largest change is that a sentence is no longer cut where it passes between two copies of one typeface.
On 50 French and English documents from the web (3,644 pages; the notes of the release said 3,661, which
counted 17 parts that are not pages: forms, reports, contracts, manuals, journals),
collected for this after the changes were made and used to change nothing, 13.8 percent of the sentences
that plainly run on from one line to the next were cut in v0.3.1, and 2.2 percent are now; by the tags of
the 23 that have them, lines of one paragraph taken apart fall from 8,684 to 1,997 and lines of two put
together from 1,192 to 1,019, 18 files better and 1 worse. In those documents 10,797 such sentences are
joined that were cut, and 18 cut that were joined. 55 headings, nearly all in two files, are no longer
found: the headings that a page can have are bounded by its blocks of text, which are fewer.

- **An entry of a table of contents is a paragraph of its own.** Entries with dot leaders ran on into each
  other, in any language: "Preface .... iv Introduction .... 1". A line that ends in more than three points
  and a page label (a number, "A-3", "1a", a Roman numeral) now ends its paragraph; an entry of several
  lines stays one, and entries with a tab stay rows of one paragraph, as they were. Such a line is not taken
  for a heading either, nor counted as text of its page where headings are. In the 2,631 files of the
  corpora that are not held out, 5,266 of the 7,740 entries without a tab had been joined to what follows;
  60 of these, drawn at random in two lots, are right on their pages, and 3 of them all are before a line in
  small letters. Against the tags 58 files are better and 8 worse; in the half that was read, the tags that
  disagree are of one P over several entries. Entries taken for headings fall from 159 to 7. An entry with a
  section number is now a list item: "2.3.1" is its marker, no longer in its text. 213 of the 3,192 files
  change; one score of the public corpus moves, by +0.0001. Not covered: entries without leaders, or with
  several page numbers. Three fixtures (`testdata/gen-contents.sh`: English, French, Arabic) check it.
- **A typeface that a file embeds twice is one typeface.** A line in another font than the line above it
  is taken for a heading, and what follows it. The fonts were compared as objects of the file, and many
  files embed a typeface several times, a subset for each part they were put together from: a sentence
  that passed from one to another was cut there. Two fonts are now one typeface when their names are the
  same but for the tag of a subset and both or neither are bold, and slanted. Over the 3,192 files of the
  corpora 97 change. Held against the tags of 415 tagged files 30 are better and 3 worse: lines of one
  paragraph taken apart fall from 11,999 to 11,232, lines of two put together rise from 14,010 to 14,042.
  One join was drawn at random from each of 35 of the files and looked at on its page: 26 are right, 5
  wrong and 4 cannot be judged. The wrong ones are short lines one under another, of an address or of the
  labels of a drawing, that had been apart only because their typeface is there more than once; so are,
  in Arabic files, some lines of a table of contents. Seven scores of the public corpus move, three up
  and four down; the largest, -0.125, is of a small page of such labels (`pdfjs/issue15092.pdf`). On 31
  tagged Hebrew and Arabic files from the web, not part of the corpora, 11 are better and 4 worse.
- **A line reads in the direction of its paragraph, and a bracket whose partner is on another line as it
  is set.** Three changes to text with Hebrew or Arabic in it:
  - A closing bracket whose partner was on the line before always read as an opening one, "(" for ")".
    Such a bracket now reads as its line was drawn.
  - A line's direction was decided by that line alone, so the last line of a Hebrew paragraph, of Latin
    words for the most part, read ".Austen או Tolstoy" for "Tolstoy או Austen.", and a line of an English
    one, of Hebrew and a comma, the other way round. The line is now read in the direction of most of its
    paragraph, if it starts where a line next to it does and would not begin with its own full stop. A
    line of Latin words with the mark that ends a sentence at its left end is taken for one that ends
    there, and continues the paragraph above it.
  - A line mostly of Latin words, in another font for want of those letters in the first, was taken for
    one that starts a paragraph. It no longer is where its Hebrew or Arabic letters are all in the font of
    the line above. A heading of Latin words in another font with a Hebrew or Arabic word in the font of
    the text above it looks the same, and can be joined to that text.

  On 40 pages of Hebrew and Arabic set narrow by LibreOffice and Firefox, 29 read with the source's
  paragraphs, word for word, where 5 did, and on 20 of English with Hebrew and Arabic in it 11 where 8
  did; 10 of the other 11 of the 40 have a letter that Firefox gives as another one. Of 180 pages made to
  mislead these rules, with a heading or a line of Latin words set close between two paragraphs, 5 have
  it joined to one of them no longer, and 4 have it joined that had not. Eight fixtures
  (`testdata/gen-rtl-narrow.sh`) check it. Over the 3,192 files of the corpora nothing changes.
- **The first word of a line is measured in characters on every line.** A paragraph ends where the line
  above has room for the next line's first word, and the width of that word was its share of the line's
  bytes: too wide where it has characters of two or three bytes (a quotation mark, a bullet, a letter
  before Latin text), too narrow where the rest of the line has them. It is now its share of the line's
  characters, as it already was on lines with letters written from right to left. Over the 3,192 files
  of the corpora 159 change, 10 of them in the tuning set: held against the page images, 28 of the 29
  paragraphs that change there with text a reader can judge are now as the page shows them, and one, on
  a page of random letters, is not. Two scores of the public corpus move, by 0.0001, one up and one down.
- **Arabic given as ActualText reads in whole words, whatever order its glyphs are drawn in.** A run of
  `/ActualText` began where the first glyph drawn began. LibreOffice, with fonts such as Noto Sans
  Arabic, draws the dots of a letter before its body, so the letter began at its dots, the gap to the
  letter before looked like a space, and words were cut ("ف ي" for "في"). Such a run, in letters
  written from right to left, now reaches over all its glyphs, on the baseline of the widest. A fixture
  checks it (`rtl-ar-noto-libreoffice.pdf`, from `testdata/gen-rtl.sh`). Over the 3,192 files of the
  corpora one changes, PDFium's `arabic_actual_text_ordering.pdf`: the word it sets four times in
  different orders reads the same each time, where three were cut. No score changes.
- **Columns of text written from right to left are read from right to left.** Where the reading order
  cuts a page, or a part of it, into blocks side by side, they were read from left to right whatever
  the script; they are now read from right to left where most of their text is in lines that read so,
  as the columns of a page in Hebrew or Arabic are. Five fixtures set by LibreOffice and Firefox
  (`testdata/gen-rtl-columns.sh`) check it, one of them English with Hebrew and Arabic in it, whose
  columns stay from left to right. Over the 3,192 files of the corpora, one file of the public corpus
  is read otherwise, with the same score.
- **A number at the start of a line reads after the letter before it in its paragraph.** The Unicode
  bidirectional algorithm resolves a paragraph, and the library resolved a line: a number that starts
  a line of Arabic, after an Arabic letter at the end of the line before, is an Arabic number, and a
  percent sign after it stands at its left; it was read as a European number, "%75" for "75%". And a
  paragraph with letters written from right to left is no longer split before a short number: the
  width of a line's first word was its share of the line's bytes, and a digit is one byte where an
  Arabic or Hebrew letter is two. Two Firefox fixtures check it; over the 3,192 files of the corpora
  nothing changes.
- go-fast-core v0.1.9, whose changes since v0.1.5 are not used here: the output is byte-identical.

### Checked before the release

On the code that is tagged: the 3,186 files of the corpora read in processes of their own, three times, with
no crash, hang or memory failure, at most 2.4 s and 658 MiB for a file; instructions per operation of the
benchmarks within 0.8 percent of v0.3.1's, a median change of 0.0 (`bench/v0.4.0.txt`); fuzzing of its 25
targets for an hour each on machines of four processors, 100 processor hours and 3.16 billion inputs, with
nothing found.

## v0.3.1 (2026-11-24)

Two releases of go-fast-core, v0.1.4 and v0.1.5, with the same output except for the words of one
warning: an error of a damaged stream now begins `inflate:` where it said `zlib:`.

- go-fast-core v0.1.4: `Document.Text`, `Document.Markdown`, `Part.Text` and `Part.Markdown` allocate
  their result once, and `WriteText` and `WriteMarkdown` write straight into a `strings.Builder` or
  `bytes.Buffer`. The output is the same: over the 1,650 files of the public corpus, the JSON, Markdown
  and text of the command and the text and Markdown of the library are byte-identical to v0.3.0's.
  `Table.RowLocs` (core v0.1.3) is not filled.
- go-fast-core v0.1.5: the decompressor of zlib streams is go-fast-core's `inflate`, which is this
  library's moved to core for every library (`internal/inflate` is gone). Its tests and fuzz targets
  are in core; `TestCorpusLikeCompressZlib` and `BenchmarkZlibCorpus` stay here, on the streams of PDF
  files. On the 11,394 streams of the tuning set it takes 3.0 percent fewer instructions than before,
  and gives the same bytes as compress/zlib. The CJK CMaps are decompressed with it too, in place of
  compress/flate. An error of a damaged stream in a warning now begins `inflate:` where it said `zlib:`.

Over the 3,192 files of the corpora, the Markdown and text are byte-identical to v0.3.0's, and the JSON
too except in 5 damaged files of the pdf.js and PDFium suites, whose 12 warnings about a stream say
`inflate:` for `zlib:`.

### Checked before the release

On the tree that is tagged: the 3,186 files of the corpora read in processes of their own, three
times, with no crash, hang or memory failure, at most 2.3 s and 666 MiB for a file; instructions per
operation of the benchmarks within 1.1 percent of v0.3.0's, a median 0.3 percent fewer
(`bench/v0.3.1.txt`); fuzzing of its 25 targets for an hour each on machines of four processors,
100 processor hours and 3.5 billion inputs, with nothing found. The two targets of the decompressor
went to go-fast-core with it.

## v0.3.0 (2026-11-23)

Two shared warning codes of go-fast-core v0.1.2, for events that were silent until now. No code is
renamed; the output gains warnings, and loses control characters that were U+FFFD.

### Added

- **`input.decrypted`** (info) on every document that was decrypted, with `Metadata.Encrypted`. The
  message names the security handler (standard, with its revision, or public-key, with its
  sub-filter), the cipher (RC4 with the length of its key, AES-128, AES-256) and what opened the
  file: the user or the owner password given, the empty user password, or which of the private keys
  given. A file that opens with the empty user password is encrypted all the same. An encryption
  dictionary of null is none: such a file is not `Encrypted`.
- **`text.control_characters_removed`** (info), with the count, once for the document (its
  information and metadata packet, outline, page labels, names and attached files), once for a page
  (its notes, form fields, link addresses, and the descriptions and identifiers of its structure),
  and once for the stored part.
- **What the settings of the garbage collector cost and give**, in the README and in
  `bench/gc.md`: the time and the memory with GOGC at 100 (the default), 200 and 400, one document at
  a time with one worker and with 24, and 24 documents at once. The library still leaves the
  settings alone; `go run ./bench/compare -gc` measures them on another machine.

### Changed

- **Control characters in the strings of a file are removed, not U+FFFD.** In the strings outside the
  pages' content, a control character other than a tab or a line end was U+FFFD; it is now removed
  and counted. NUL is among them, and so are the zero bytes a C program leaves at the end of a
  string, which were removed silently. A vertical tab, a form feed and U+0085 are white space, as on a
  page, and become a space: a title that PowerPoint broke over two lines reads as one. A byte that
  PDFDocEncoding leaves undefined among 0x00 to 0x17, and 0x7F, is the control character of that
  number. A glyph of a page whose text is a control character is still U+FFFD with
  `text.unmapped_glyphs`: that is a mapping that is wrong, not a control character in text.
- **A language escape is no text.** UTF-16 and UTF-8 text strings can say in which language the text
  that follows is written: ESC, a language code, perhaps a country code, ESC (ISO 32000-2,
  7.9.2.2.1). It is left out; it was a CJK character between two U+FFFD.
- go-fast-core v0.1.2.

Over the 3,190 files of the corpora, 3,150 of which are read (the other 40 fail with both versions),
the documents are the same JSON as with v0.2.2 except for the new warnings, in all but 36 files.
In 34 of those, U+FFFD is gone or is a space, in outline titles, descriptions of figures and
the document information. In one, the language escapes of its document information. In one more, the
description of a figure was one control character and is now empty. `input.decrypted` is on 97
documents and `text.control_characters_removed` on 45.

### Checked before the release

On the tree that is tagged: the 3,186 files of the corpora read in processes of their own, three
times, with no crash, hang or memory failure, at most 2.4 s and 657 MiB for a file; the speed of the
benchmarks the same as v0.2.2's (`bench/v0.3.0.txt`); fuzzing of its 27 targets for an hour each on
machines of four processors, 108 processor hours and 4.0 billion inputs, with nothing found.

## v0.2.2 (2026-11-23)

Faster, with the same output: for each of the 3,253 PDF files of the corpora and fixtures, the
document is the same JSON as with v0.2.1. The public corpus is read in 1.22 s on one thread, against
1.31 s.

### Faster

- **The content tokeniser reads numbers where it stacks them** (#71). Reading the 1,089 files of the
  public corpus's tuning set on one worker takes 4.5 percent fewer instructions, and the tokeniser's
  share of the time falls from 16 to 10 percent. The output is unchanged: the same JSON for all 3,253
  files of the corpora and fixtures, and a fuzz target that compares it with the reader as it was.
- **Decompression is 9 percent faster** (#74) on the zlib streams of the tuning set, which are a fifth of
  the time to read it: the Adler-32 checksum is computed 32 bytes at a step, 1.7 times as fast as
  `hash/adler32`, and the first level of the decoding tables is of 10 bits for literals and 7 for
  distances, where 9 and 6 took more second looks. Reading the tuning set takes 1.3 percent fewer
  instructions; the output is unchanged.

### The comparison with other libraries

`go run ./bench/compare` also measures three Rust libraries (pdf_oxide, pdf-extract and lopdf), each
on one thread (#70); scores each program's words against pdftotext's, as a word F1 (#72); and writes
into `bench/comparison.md` how far each pair of programs agree, each as the reference in turn (#73).
The F1 measures agreement with pdftotext, not correctness. The time of go-fast-pdf in the table now
includes making the text of the document, as the other programs' times do.

### Checked before the release

On the tree that is tagged: the 3,186 files of the corpora read in processes of their own, three
times, with no crash, hang or memory failure, at most 2.3 s and 656 MiB for a file; the documents the
same as those of v0.2.1; fuzzing of its 27 targets for an hour each on machines of four processors,
108 processor hours and 3.9 billion inputs, with nothing found.

## v0.2.1 (2026-11-22)

What a fixed bound of the library leaves out of the output is reported, never left out silently:
`limit.exceeded`, an error, once for each bound on the part or the document it cut, with a count, in
the words the go-fast libraries share: "X longer than N bytes were cut there (K X, B bytes left
out)", "X past N were not read (K X)", or where reading stops and nothing can be counted, "… has more
than N X; the rest were not read". A bound on what is used only inside the library (the saved
graphics states, the widths of a font) says nothing, and no other code is used for a cut: a document
without `limit.exceeded` lost nothing to a bound. This is go-fast-core's rule from its v0.1.1 (core
PRs #3 and #5). An audit of v0.2.0 found bounds that cut without a word; each of them now reports, and
SECURITY.md lists them all. Over the 3,186 files of the test corpora, documents are the same as in
v0.2.0, except for the nine named below, which gain what a bound cut; no file of them meets a bound
that is newly reported.

### Fixed

- **A ToUnicode text longer than one code may have (4,096 bytes)** was dropped, and the code read by
  the font's encoding: wrong text. It is cut at 4,096 bytes instead, and counted. A CMap of a font
  past its entries or text, and a font program longer than 33,554,432 bytes, are counted on the pages
  that show text in the font.
- **Annotations past the bound of a page** were not read, with no warning: their appearances, notes,
  form values, links and attached files. The page says how many are not read; the bound is now 65,536
  (it was 16,384; a file of the corpus has 32,768 links on one page, which are now read).
- **The values of a property of the metadata packet** were cut at 256. Illustrator's list of swatches
  has up to 512 in the corpus (8 files); the bound is now 16,384 for a property and 65,536 for the
  packet.
- **Reported now, where they were silent:** the elements of an operator's arrays past 1,048,576; the
  options of choice fields past 4,096; names longer than 1,024 bytes; form field names past 32 levels;
  the outline past 131,072 entries or 64 levels; name and number trees past their bounds; attached
  files, scripts and form fields past theirs; entries of the document information and properties of
  the metadata packet past 1,024; XML attributes past 256; XFA data past 64 levels, or 4,096 pieces of
  text of a field; descriptions of figures longer than 65,536 bytes; marked-content identifiers of a
  page past 65,536; links with an address longer than 4,096 bytes; marked content nested past 4,096;
  dictionaries of inline images longer than 65,536 bytes.
- **The bounds that reported already** (images of a page past 100,000, forms nested or repeated past
  their bounds, the text of a page) say it in the same words, with a count.
- **An image past the pixels or the work whose data is made** gives `limit.exceeded`, not
  `image.unsupported_encoding`.
- **Attached files and images over the bound on one stream** (`MaxStreamBytes`) were reported as the
  document's decoding budget running out; they are now reported as what they are, with a count.
- **Several bounds on one page** gave one `limit.exceeded`, the first; each bound now gives its own.
- **The warnings of the document as a whole** were kept up to 100, and the rest dropped without a
  count. Eight of each code are kept, in the order of their messages, and one more warning counts the
  others.
- **A ruled table could lose the text of a cell** when a line of text crossed one of its rules, as on
  a page whose rules are broken or turned: two cells had their text in one place, and the table kept
  one. Such a band of rows is not cut along its lines, and two cells never share a place; where they
  would, the text stays paragraphs.
- **The text of a list item could start with a space outside ASCII** (U+00A0 and the like) after its
  marker, against the shared model's rule that a block's text has none at its ends.
- **The box of a note or of a form field's value** could fall past the range of coordinates when the
  page's matrix moved it there (a page turned, or its box moved). Such a box is none.
- **q and marked content opened past their bound (4,096)** were not kept, but the Q or EMC that closed
  each closed a level that was: the matrix of a q around them, or a sequence with its replacement text,
  ended early. Their closers close nothing kept now.
- Found by fuzzing while this was checked: a warning that quotes a name of the file (the colour
  space of an inline image) could hold a C1 control character, and an author, title or subject taken
  from the metadata packet could hold a ligature (U+FB00 to U+FB06), against the rules of the shared
  model. Both are cleaned now, as the document information is.

### Faster

- **Fewer collections with many workers.** Each goroutine that reads the pages of a document keeps
  its working state (the interpreter of the content and the builder of the layout, with their lists)
  from page to page for as long as the document is read, rather than in a `sync.Pool` that loses it
  at every collection; when the document is read it goes to the pool. On the documents of the
  comparison, with 24 workers, collections went from about 450 to about 110, and the time from 28 ms
  to 16 to 19 ms (v0.2.0: 19 to 21 ms). A font's name is no longer given to a new `strings.Replacer`
  for every font.
- **Nothing of a document is kept after it is read.** The pooled state of the reading and of the
  layout kept the options of its last page, whose functions hold the document's structure tree and so
  all of the document, and the interpreter references into the document's data; they let go of all of
  it now. The soak's largest resident memory, which moves from run to run with the collections, was
  516 to 674 MiB over six runs, against 659 to 775 MiB before.
- **The annotations of a page are read once.** The reading of their appearances hands each one to what
  else is taken from it (notes, form values, links, attached files, actions), which read the page's list
  again each before. A page of 32,768 links (a file of the corpus) is read in half the instructions,
  and the tuning set of the public corpus in 6 percent fewer than with v0.2.1's higher bound on
  annotations alone. The objects a file holds in its cache are cleared by their numbers when the cache
  is emptied, rather than every slot of the file.

### Changed

- go-fast-core v0.1.1: `Part.Warn` and `Document.Warn` keep at most 1,000 warnings, then count the rest
  in one `warnings.omitted`; `limit.exceeded` covers a library's fixed bounds.

### Checked before the release

On the tree that is tagged: the 3,186 files of the corpora read in processes of their own, three
times, with no crash, hang or memory failure, at most 2.4 s and 675 MiB for a file; the documents
the same as those of v0.2.0 except for the nine that gain what a bound cut; fuzzing of its 25 targets
for an hour each on machines of four processors, 100 processor hours and 3.4 billion inputs, with
nothing found (on the way to it, fuzzing found the five defects fixed above); the public corpus read
in 1.3 s on one thread.

## v0.2.0 (2026-11-21)

The library was rebuilt. It returns the document model shared by the go-fast libraries
([go-fast-core](https://github.com/AOShei/go-fast-core)), reads files that v0.1 could not, is bounded on
files made to exhaust it, and is several times faster. The tag follows that of go-fast-core v0.1.0.

### Breaking

- The API is new and lives in the root of the module: `gofastpdf.Extract`, `ExtractFile`, `Open`. The
  packages `pkg/loader` and `pkg/model` are gone, and so is their JSON. [MIGRATION.md](MIGRATION.md) has
  the table of what became what.
- The output is a `gofastcore.Document`: one part per page, blocks in reading order. A page is no longer
  one string.
- Go 1.25 is the minimum.
- Nothing is printed. v0.1 wrote a line per page to standard error.

### Added

- **Paragraphs and reading order.** Lines are joined into paragraphs. Columns, tables drawn row by row
  and pages drawn out of order are put in the order they are read. In a tagged PDF the order of the
  structure tree takes the place of the order of drawing where the white space of a page leaves the
  order open.
- **Running headers and footers** are tagged by comparing each page with its neighbours, and a paragraph
  split by a page break is marked as continued.
- **Headings**, with levels: named by the structure tree of a tagged PDF or by the outline, or found by
  their size and weight.
- **Descriptions of figures**: an image of a tagged PDF has the alternative text (`/Alt`) of its figure.
- **Tables of tagged PDFs** as table blocks, with header rows, merged cells, and a table over several
  pages continued on each.
- **Tables in files without tags** (`OriginInferred`), found by the rules they are drawn with, and
  otherwise by how their text lines up in columns: cells of several lines, cells over several columns
  (a rule missing inside a grid), header rows in bold, tables set side by side as a table each, a table
  ruled only between its columns read row by row, with a row at each code where entries take several
  lines, and the entries of two cells drawn as one string split at the rule between them. Columns of prose, boxes around paragraphs, the grids of
  charts and forms left mostly empty, lists, tables of contents, code and labels repeated side by side
  are not taken for tables. Finding ruled tables costs about 5 percent of the instructions over a mixed
  set of documents; `Extractor.NoRuledTables` turns it off.
- **List items**, bulleted and numbered, with their markers and nesting. In a tagged PDF the items of
  the lists of the structure tree are list items with `OriginNative`: each its own block, its label as
  its marker, also an item whose bullet is drawn rather than written. `ListNumbering` says whether a
  list is ordered.
- **Bold, italic and links** as spans, with `Options.Spans`.
- **Anchors**: a block that a named destination (with `Options.Spans`) or an element of a tagged PDF
  names has that name in `Loc.Anchor`.
- **What the file declares about how text is shown**, in `Block.Display`: `hidden` for optional content
  that is off and for annotations whose flags say they are not shown, `no_ink` for text drawn in render
  mode 3 or 7 or with an opacity of 0. Nothing is judged: not colour, size, position or what covers the
  text. Characters are kept as the file gives them.
- **Data after the last `%%EOF`** is reported with `input.trailing_data`, and its text, where it is text,
  is in the stored part with `Attrs["stored"]` = `after_end`.
- **Reading a page at a time**: `Open`, `File.Parts`, `File.Page`. A file of any number of pages is read
  in bounded memory.
- **Lines and words**: `Page.Lines`, with the font and size of each line and the box of each word.
- **Encryption**: AES-256 (revisions 5 and 6) beside RC4 and AES-128; owner passwords; Unicode passwords;
  files encrypted for a certificate, opened with a private key (`Options.Keys`).
- **Damaged files**: cross-reference data that is broken or missing is rebuilt by scanning; a page that
  cannot be read is a part with `part.failed` and the rest is returned.
- **Images** as blocks in reading order, with position and size; with `ImagesData`, JPEG and JPEG 2000 as
  they are in the file, and as PNG: samples of 1 to 16 bits in gray, RGB, CMYK, Lab, ICC or indexed
  colours with their Decode arrays, CCITT fax images (Group 3 and 4, decoded by this library), and
  stencil masks; soft masks, mask images and colour-key masks make the alpha. Images inside content
  streams (inline images) are delivered the same way, their abbreviations and named colour spaces read.
  Images in inks (Separation, DeviceN, NChannel) are made colours by the file's function of their
  tints, of any of the four types: sampled, exponential, stitching and PostScript calculator. A function
  is read once for a reading of the document however often it is referred to, and its samples and
  program count against `MaxDecodedBytes`. Images of a palette, of gray to 4 bits, and stencil masks
  (scans among them) are written to PNG from their rows of samples as they are, and 8-bit gray, RGB
  and CMYK are made a row at a time: a scanned file of 124 pages gives its images in 0.7 s instead of
  5.3 s, and the PNG bytes are those of `image/png`.
- **Forms and annotations.** The appearances of annotations are read as part of the page: the values
  that filled form fields show, stamps, notes written on the page. What is written in a comment is a
  `note` block; the value of a field that shows nothing is a block with the field's name; the options of a list or
  combo box are a `choices` note. Those whose flags say they are not shown have the reason `hidden`.
- **What a file stores and shows nowhere** is extracted: scripts, the metadata packet, entries
  of the file's own making in the document information, form fields on no page, the filled-in data of an
  XFA form (which only Adobe's viewer shows). A page's scripts are on
  the page; the rest is in a last part of kind `stored`. Each block of it says what it is in
  `Attrs["stored"]`, and the renderers leave it out unless `RenderOptions.Stored` asks for it. Nothing
  is run.
- **Outline, page labels, document information, attached files** (through `Options.Child`). The
  metadata packet (XMP) gives the lists of authors and keywords, an entry for each item, and fills in what
  the document information leaves out.
- **Warnings** for what a file has that a consumer may want to know: active content, references to
  other files, repaired input, fonts without a mapping.
- **Chinese, Japanese and Korean text without ToUnicode**: the CMaps the PDF specification predefines for
  the legacy encodings (Shift-JIS, EUC-JP, GBK, GB2312, Big Five, UHC, EUC-KR and the others) are built
  in from Adobe's resources (about 1.2 MB), giving CIDs, their widths, and through each collection's map
  their characters; a CID TrueType font takes its characters from its program's cmap. Public corpus:
  F1 of the CJK files 0.79 to 0.93.
- **Glyph names and characters from embedded font programs**: a simple font without ToUnicode or a
  named encoding takes the encoding of its CFF program (custom charsets and encodings, with
  supplements) or the cmap of its symbolic TrueType program; names in /Differences are looked up in the
  TrueType 'post' table. Ligatures, braces and accented letters that were guessed wrong or unmapped now
  read right on six files of the public corpus.
- **Text written from right to left** (Hebrew, Arabic) in the order it is read, whatever order the
  page draws it in, by the Unicode bidirectional algorithm on lines put together from where their glyphs
  stand; numbers and Latin words within them read from left to right, ligatures keep their letters in
  order, brackets are mirrored where the file gives the glyph drawn. The warning `pdf.rtl_visual_order` is
  gone with the need for it.
- **Arabic as Firefox prints it.** Arabic presentation forms are written as their letters. A mark drawn
  by itself on the glyph before it is read with that glyph. The letters that Firefox's subsets of the
  Noto fonts draw in pieces without characters (a body and its dots) are read by the outlines of their
  glyphs, for Noto Sans, Naskh and Kufi Arabic, Regular and Bold: a page printed by Firefox reads as its
  source, where pdftotext reads few of its letters. Such a page has the warning
  `pdf.glyph_text_by_outline`, with the number of characters read that way, since the file itself gives
  those glyphs no text.
- **Limits** on input size, decoded size, the text of a document, pages, nesting and more; see
  [SECURITY.md](SECURITY.md). Decoded bytes and text are counted for a document and the files attached to
  it together. Cancellation through the context, also inside a long page.
- **The command `gofastpdf`**: JSON, Markdown or text, for files and directories, with the render flags
  every go-fast command shares: `-furniture`, `-stored` (all of it, or kinds: `-stored=macro,form_field`),
  `-part-markers`, `-children` (on by default) and `-exclude-display` (`=all`, or reasons).
- **A decompressor of its own** for zlib streams (`internal/inflate`), about twice as fast as
  `compress/zlib` on the streams of a PDF, and checked against it on every input by a fuzz target.

### Fixed

Every defect found in the review of v0.1.1 is closed, each with a test:

- **Text that was silently wrong or missing.** Characters above 0x7E were dropped, for want of the
  standard encodings. Text drawn through forms (Form XObjects) was not extracted. Spaces and line breaks
  were found from positions and widths in two different units. Composite fonts were read without their
  widths and with guessed code lengths. The glyph list had 250 names. Resources and page boxes inherited
  from the page tree were ignored. One unexpected byte in a content stream discarded its page. A ligature
  was lost or kept depending on the order of the objects in the file. The document information was not
  decoded. The output could hold bytes that are not UTF-8.
- **Crashes and hangs.** Operators without their operands, truncated arrays and wrong types panicked.
  Forms that draw themselves, circular page trees and deeply nested objects overflowed the stack. A
  character map with an unexpected byte looped forever. Lengths and counts in the file were trusted, and
  decompression had no limit.
- **File structure.** No rebuilding of damaged cross-reference data; no hybrid files, no cross-reference
  streams with all their forms, no bytes before the header, no `endstream` when `/Length` is wrong. Only
  Flate: now also LZW, ASCII85, ASCIIHex, RunLength and the predictors. A damaged Flate stream now gives
  what precedes the damage.
- **Encryption.** A file with a user password gave no pages and no error; an AES-256 file crashed. The
  key is now checked, crypt filters are followed, and a password can be given.
- **A page that failed** was named on standard error and left out of the result.

### Speed

Against v0.1.1, on the same machine (AMD Ryzen 9 9900X), one worker, best of five runs. v0.2.0 does
more in that time: it reads the text that v0.1.1 dropped and lays it out.

| | v0.1.1 | v0.2.0 |
|---|---:|---:|
| 1,000 synthetic pages | 61.9 ms | 20.0 ms |
| A 157-page manual with graphics | 29.1 ms | 9.2 ms |
| A 3-page text document | 0.278 ms | 0.107 ms |
| Resolving every object of a file that keeps them in object streams | 411 ms | 1.5 ms |
| Allocations per page of the synthetic document | 975 | 21 |

Against other libraries, see the table in the README, which `go run ./bench/compare` writes.

### Checked before the release

What "ready for production" was taken to mean, and what each point was measured by:

| Property | Measured |
|---|---|
| Never crashes | 3,186 files and 50,995 pages read, each file in a process of its own, with the default options and with a second set of options: no panic, no stack overflow, no hang. Fuzzing: 24 targets for an hour each on machines of four processors, 96 processor hours and 3.3 billion inputs, with nothing found |
| Bounded resources | In six runs of it no file took more than 3.8 s of the 60 s allowed or more than 775 MiB of the 1 GiB allowed, for a process that reads the file twice and checks the results. The limits and fixed bounds are listed in SECURITY.md; cancellation is tested between pages and inside a long page. The text and the number of blocks of a document, with the files attached to it, are bounded by `MaxTextBytes` |
| Correct text | Word-level F1 against `pdftotext`: at least 0.988 on each of the 27 born-digital Latin files of the fixture corpus (the floor is 0.98), 1.0 on each of the 8 files in other scripts (floor 0.95). Public corpus: mean F1 0.923 and order 0.860 over 1,650 files; 0.983 and 0.908 on the 200 ordinary documents of GovDocs1 |
| Conforms to the shared model | Every document of the runs above passes `Validate` and the contract checks, and is equal after a round trip through JSON |
| Honest failure | 21 files that need a password and 15 that are not readable PDFs return the matching error; 27 pages that cannot be read are parts with `part.failed`. No file gives text that is not valid UTF-8 |
| Reports what the file declares | Every declaration has a fixture that asserts its reason and that the other text is unchanged; every case that is not a declaration (white on white, a 1-point font, text off the page, under an image or a shape, outside a clip) has one that asserts no reason; characters that display as nothing survive |
| Safe for concurrent use | The suite passes under the race detector on linux/amd64, linux/arm64, darwin/arm64 and windows/amd64; one open file is read from many goroutines; the result is the same for 1 and 8 workers on every file of the corpus |
| Fast | Budgets for allocations per page are tests; the nightly job compares every benchmark with the last release on one runner; the comparison with other libraries is one command |
| Stable API | The public surface is a snapshot under test; every exported name is documented; ten examples run as tests |
| Standard library and go-fast-core only | Checked by CI on every change |

Display reasons in the soak run, as blocks (and files with such a block), of 729,492 blocks of text in
3,150 files: `hidden` 89 (10), `no_ink` 34,580 (92).

## v0.1.1 and v0.1.0 (2025-12-25)

The first releases: text and image metadata through `pkg/loader`.
