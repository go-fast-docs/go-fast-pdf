# Changelog

## Unreleased

- **Each control character of a page is counted once in the warning that says how many there are** (`text.unmapped_glyphs`). Lines weighed as a table and found to be none counted the control characters of their cells, and the paragraphs they are in counted them again: two columns of prose with one control character said 2. The texts that weighing a table looks at counted theirs too, so a table between level rules with one control character in a cell said 3. A table's cells now count theirs only when the table is made, and the texts it is weighed by count none.
  - New `TestControlsCountedOnce` (two columns of prose and a table between level rules fail on the main branch; a table, a table drawn with rules and a paragraph are guards).
- **Documentation: README Limitations says what happens to paragraphs set double on a page of lines set single** (review finding PDF-R12). The space allowed between two lines of one paragraph is that most common on the page, so on a page where lines set single outnumber those set double or one and a half times, each line of the paragraphs set wider is a paragraph by itself. No behaviour changes: a rule that holds on any page mixing the two is not known yet, and a known limitation is easier to build around than an unreliable one.
- **What programs keep for themselves in the metadata packet is kept, and the document information's `Trapped` is read** (Andrew's decision of 2026-12-12 on the questions left open by PDF-R7).
  - 21 properties of the packet were not read, by their names in any namespace: `DocumentID`, `InstanceID`, `OriginalDocumentID`, `VersionID`, `RenditionClass`, `History`, `DerivedFrom`, `ManagedFrom`, `Manifest`, `Ingredients`, `Pantry`, `Thumbnails`, `DocumentAncestors`, `ICCProfile`, `format`, `PDFVersion`, `part`, `conformance`, `amd`, `corr`, `Trapped`; with them went words (`photoshop:History`, the name of a colour profile) and any property of another schema of the same name. They are now kept as any other. The one value left out is the picture of a thumbnail (`xmpGImg:image`, base64); its size and format are kept. The values written in attributes of a property and of the structures in it (`<xmpMM:DerivedFrom stRef:instanceID="..." stRef:documentID="..."/>`, `<rdf:li stEvt:action="saved" .../>`) were lost, whatever the property; they are now values of the property, in the order of the packet. A field of a structure (the value of an attribute, or the text of an element that is not of the syntax of RDF) is kept each time it is written: two saves of a history by one program are `saved; Adobe InDesign 7.0; ...; saved; Adobe InDesign 7.0; ...`, and a thumbnail 256 wide and 256 high is `256; 256; JPEG`. The same text twice among the items of a list (an `rdf:Alt` that says one thing in two languages) is given once, as before. An address given in `rdf:resource` (`<cc:license rdf:resource="https://creativecommons.org/licenses/by/4.0/"/>`, `xmpRights:WebStatement`) was lost with the other attributes; it is now the value of its element, as its text would be.
  - The document information's `Trapped` (whether the document was trapped for printing: the names `True`, `False`, `Unknown`) was not read. It is now `Metadata.Extra["trapped"]`, as written; a value that is not one of those names (a string, a boolean, another name) is kept and said with `input.repaired` (info), and one with no text (an empty string) is not kept and is said. The packet's `pdf:Trapped` is not given again where the document information states the same.
  - `TestPacketPropertiesKept`, `TestInfoTrapped`; `TestStoredContent` now has the three values it left out (`pdf:Trapped`, `xmpMM:DocumentID`, `xmpMM:History`). They fail before the change.
  - Over the tune set of the public corpus (1,089 files), against the main branch: 312 files differ in their JSON, none in their Markdown, no exit status. 297 gain 955 stored values and lose none: `DocumentID` (292 files), `format` (287), `InstanceID` (257), `RenditionClass` (24), `VersionID` (15), `DerivedFrom` (15), `History` (12), `Thumbnails` (11), `OriginalDocumentID` (10), `part` (10), `conformance` (8), `Manifest` (6), `PDFVersion` (5), `pdf:Trapped` (2, whose document information has none). 22 properties that were read before, in 17 files, now give the fields they repeat (`pdfaExtension:schemas` in 10 files, `xmpTPg:SwatchGroups` 6, `xmpTPg:Fonts` 3, `xmpTPg:MaxPageSize` 2, `pdfd:declarations` 1): the three equal numbers of a swatch were one. No file of the tune set has an `rdf:resource` that was lost. 41 gain `Metadata.Extra["trapped"]` (`False` in 40, `false` in 1); 2 of them say it is not a name (a string, a boolean), and 11 say their `Trapped` is an empty string. Of the 561 held-out files, 144 differ in their JSON, none in their Markdown, no exit status.
- **Documentation: what is said of running headers and of tables of contents is exact** (review findings PDF-R1 and PDF-R15). The comment on running headers and footers said a block repeats on at least two of the pages around it; it is two of those read, up to four on each side, or the one other page of a document of two pages. README said tables of contents are not taken for tables; only those set with dot leaders are not, and one without leaders is taken for a table of its titles and page numbers. Nothing else changes.
- **Text set in the vertical writing mode, Chinese or Japanese, reads its blocks side by side from right to left, and a few columns set one and a half font sizes apart are one paragraph** (review finding PDF-R3). The columns of one paragraph were read from right to left, but where white space split the page into parts side by side, the parts were read from left to right unless most of their text was Hebrew or Arabic: two paragraphs of vertical text, side by side, came out the left one first. The direction of the parts is now decided by the writing mode too: parts whose text is mostly in lines of the vertical writing mode (a font with a vertical encoding, as `Identity-V`) are read from right to left. And a page with too few columns to show how far apart its lines are held its columns against the leading of horizontal text, 1.2 font sizes, so that three short columns 1.5 font sizes apart were three paragraphs; for vertical text that default is now 1.75, as Chinese and Japanese set vertically leave half an em to an em between columns. On the 1,089 files of the tuning set this changes 3 test files of pdf.js and PDFium and nothing else: in `vertical.pdf` the two columns are one paragraph, in the order pdftotext gives; in `vertical_text.pdf` the vertical word comes after the horizontal line to its right, as in pdftotext; in `pattern_text_rotated_fallback_glyphs.pdf` the second pair of samples is joined as the first pair already was. README ("Paragraphs and reading order") says so.
  - New case in `TestReadingOrder` ("vertical writing": two paragraphs of four columns side by side, and three short columns); both fail on the main branch.
- **Two columns of prose that the page draws row by row, a line of the one and then the line on its baseline in the other, are read as two columns** (review finding PDF-R11). Pieces drawn one after the other on one baseline were one line whatever the gap between them: with a gutter under two font sizes the two lines were joined by a space into one garbled sentence, with a wider one into a row of two cells set apart by a tab, read across. Such a region was already looked at as a table and turned down as columns of prose; it is now cut at its gutter, as tables set side by side are, when each of its columns is prose (most of its cells have three words or more, and its text runs on from row to row a third of the time or more), the gutter is wider in every row than any space between the words of a cell, and it runs down more than three rows. A line cut in two no longer keeps the mark of a tab it had before. A page with a table above such columns no longer fails with an internal error: lines cut after the last table of a group were not counted (`findTables`). On the 1,089 files of the tuning set this changes 5 files and no table: in 4 the columns of a page, or a caption beside the text, are read apart (`000168`, `000381`, `000853`, and clipped text in `issue13447`); in `000956`, whose pages each hold two pages side by side, the footers are cut at the gutter: the right one is now a footer where it was a heading and a paragraph, and the left one, "2 Labeling Natural History Specimens", is now taken for a heading on two pages. Not changed: where the gutter is narrower than the font size, the page's interpreter makes one string of the two lines, and they are still read as one. README ("Paragraphs and reading order", Limitations) says so.
  - New cases in `TestReadingOrder` ("two columns drawn row by row", with gutters of 56 and 15 points, and under a table); all fail on the main branch.
- **A small line at the foot of a page that starts with a number is a footnote only where the page sets that number raised** (review finding PDF-R13). A small paragraph under the text of a page that started with up to three digits before a capital was taken for a note: the address at the foot of a letter, "100 Main Street, Springfield", became a footnote marked "100" with the text "Main Street, Springfield", and Markdown wrote `[^100]:`. The number must now also stand somewhere on the page raised above the baseline of its line, as the mark of a note is set, where the text refers to the note or at the head of the note itself (so notes referred to from another page are still found). Notes marked with * † ‡ § are found as before. On the 1,089 files of the tuning set this changes 7 files and 12 of 535 footnotes, all lines that are no notes, now paragraphs: two addresses, a running footer ("11 Agricultural Research/July 2008"), lines of notes cut at "47 U.S.C." and "29 U.S.C.", two entries of a botanical key, a column heading of a tax form, numbered 3, three times. No note is lost. README ("Footnotes") says so.
  - New cases in `TestFootnotes` ("not referred to", "the number in the text, not raised", "another number raised"), which fail on the main branch, and "its mark raised at its head". The cases that find a numbered note now draw the text that refers to it.
- **A short paragraph right after a list, set flush with the list's markers, is no longer joined to the last item** (review finding PDF-R14). Whether a line was ended on purpose is judged by the room left at its end for the first word of the next line, up to the right edge of the column. That edge was taken from the line's paragraph and the two lines under it; the first line of a list item has no paragraph over it, and an item is no wider than its text, so after a short last item a short line set flush with the markers showed no room and ran on in it: "• a short guide to assembly." took in "Contact us if one is missing.", and a French line of narration after lines of dialogue went into the last of them. For the first line of an item the edge is now also taken from the lines over it in the column that start where the next line starts: the lines of the list and what is over it. On the 1,089 files of the tuning set this changes 3 files: in one a bullet under a numbered item is now a paragraph of its own; in two a line now stands apart from an item whose marker is a telephone area code, "(843) 740-1200", or whose first line has the rest of its text drawn elsewhere. In 3 more only the box of a list item changes: it no longer takes in a line under the item that has no text.
  - New cases in `TestParagraphs` ("a short line after the last item of a list", "a short line after lines of dialogue"; both fail on the main branch) and a guard ("a quotation set in from both sides").
- **XPS: an archive cut before the part that lists its documents, or a package without it, is read: its FixedDocument parts are the documents, in the order the archive stores them.** Writers often store the FixedDocumentSequence last, so a cut archive had lost it, and the whole package was refused with `ErrMalformed`, without a word of text, though whole FixedDocuments and pages came before the cut. Now the parts that the table of content types declares FixedDocuments (by name or by extension), and the parts named `.fdoc`, are read in archive order as the documents a sequence names are, and the document says so in its `input.stream_damaged`: "the part that lists the documents of the sequence is missing; the 2 fixed documents found in the archive are read in the order it stores them" ("the 1 fixed document found in the archive is read" for one). A sound archive without the part is read and said in the same way, as a document the sequence names and the package lacks is. Past 65,536 documents the rest are counted (`limit.exceeded`: "the archive holds N fixed documents more than the 65536 that are read; their pages are not read"). A package with no such part, or whose such parts list no page, is still refused with `ErrMalformed`, and the error says why. doc.go and README say this; doc.go also says that a package without a table of content types is read without it, and that a cut archive's table is read up to the cut.
  - New `TestXPSDocumentListMissing` (a cut archive with the table and without it, a sound archive without the part, past the bound, and the two refusals); it failed on the branch's base.
  - A synthetic XPS document of 453 pages (7.8 MB) cut at 30, 60 and 90 percent of its size was refused; now 187, 362 and all 453 pages are read. The pages the fixed document lists that were past the cut are failed parts ("the document names a page that the package does not have"), and images past the cut are said by their pages, as for any package that lacks them. Cut at 99 percent, past the part that lists the documents, it reads as before.
- **XPS: a package without a table of content types ([Content_Types].xml) says so.** It was read with no warning; it is read as before, by the relationships and references that lead to its parts and by their names, and now has `input.repaired` (information), as go-fast-ooxml says of such a package.
  - New `TestXPSNoContentTypes` (fails on the main branch); a package with the table says nothing of it.
- **A page where tables set side by side cut lines across no longer fails with an internal error.** Lines cut at the gutters of tables side by side (`cutAcross`) were added after the record of which lines tables had taken was sized, so when none of the parts then made a table the record was shorter than the lines, and the page failed with "index out of range" in `takeLines`. The record now covers every line before the lines of tables are taken. Found by `FuzzPage`; both inputs are kept as seeds (`testdata/fuzz/FuzzPage/00f2ffc0b142bf8a` and `f2303593710e3743`), which fail on the main branch.
- **Metadata and the structure of the document are read as the file states them: every stored value is kept once, a date that cannot be read is kept as written, a figure is described once, and a tree the reading repairs says so** (review findings PDF-R7, PDF-R29, PDF-R31, PDF-R30, PDF-R9, PDF-R10).
  - Stored part (PDF-R7). Entries of the document information of the file's own making and values of the metadata packet (XMP) that said nothing in words (a number, a date, an identifier, a yes or a no) were left out, and so was a value whose words another value held (`within`): a version number, a page count, a date of the packet, `xmp:MetadataDate`. Each is now kept, once: a value of the packet is left out only where the metadata holds it in the field its property fills (dc:title and the title, dc:creator and the authors, dc:subject and pdf:Keywords and the keywords, dc:description, dc:language, xmp:CreatorTool, pdf:Producer, a date that is the same time in the same zone), where an entry of the document information of the same name gives the same value, or where it is the same value twice in one property. The 21 properties that programs keep for themselves and the document information's `Trapped` were left as they were here; the entry above reads them. `substrings.go` and `FuzzSubstrings`, which served the `within` rule only, are removed. `TestGiven` (in place of `TestMechanical`), `TestMetadataValuesKept`; `TestStoredContent` now has the three values it left out.
  - Dates (PDF-R29). A date was read by a parser that took what it could: `2017124` was 1 December 2017, `D:191040521141859` a date in the year 1910, a zone of `+00'112'` 11 minutes; a date it could not read at all was dropped. A date is now read only where it is one (D:YYYYMMDDHHmmSSOHH'mm', of which everything after the year may be missing, and nothing more); one that is not is kept as written in `Metadata.Extra` under the name of its entry in lower case (`creationdate`, `moddate` of the document information; `createdate`, `modifydate` of the packet; `created`, `modified` of an XPS document's core properties), and the document says so with `input.repaired` (info). A note's date (`/M`) that is not a date is given as written in its `date`, with `input.repaired`. `TestUnreadableDatesKept`, `TestXPSUnreadableDates`, `TestNoteDateAsWritten`.
  - XFA data (PDF-R10). Rich text (XHTML) was joined with a space between its pieces, and the text an element has beside the elements in it was lost. Rich text now has its white space made one space and a line for each paragraph and line break, and nothing added; text beside elements is a value of its own, where it stands. `TestXFAValuesAsWritten`.
  - Figures (PDF-R31). A figure's description (`/Alt`) was the text of every image drawn under it, so a figure of two images gave it twice; with no image blocks (`ImagesNone`) it was lost. It is now the text of the first image drawn under the figure, once; with `ImagesNone` it is kept where that image stands, as a `note` of type `attribute` (`Alt`), as an annotation's `/Contents` is, and a page with nothing else has no `part.image_only`. `TestFigureDescriptionOnce`.
  - Trees repaired (PDF-R30). Of page labels out of the order of the pages, only the entries before the first out of order were read, and the pages after it lost their labels without a word; each entry is now read for the page it names, and the document says so (`input.repaired`, info); an entry for a page that an entry before it names is not used, as before, and that is now said with a count (`input.repaired`, warning). A page tree that leads back to itself, lists a page again or has a `/Count` that is not the number of its pages, and an outline that leads back to an entry, were read without a word; each now says so with `input.repaired` and a count. `TestDocumentTreesRepairedSaid`; the test of the bound on pages in `internal/file` now expects the repair said as well as the cut.
  - Visibility expressions (PDF-R9). A membership dictionary of optional content with a visibility expression (`/VE`) was judged by its groups and policy (`/OCGs`, `/P`), which ISO 32000-1 8.11.2.2 says the expression overrides. The expression now decides (And, Or, Not, to a depth of 32 and 4,096 steps); one that cannot be read leaves the decision to the groups and the policy, and the page says so with `input.repaired`. README (the reason `hidden`) says so. `TestDisplay` (five cases), `TestVisibilityExpressionUnread`.
  - The tests of the text of the fixtures read their pages only (`pagesOnly`): the LibreOffice fixtures now have a stored part, the dates of their packets.
  - Over the tune set of the public corpus (1,089 files), JSON and Markdown against the main branch: 303 files differ in their JSON and 3 in their Markdown; exit statuses are the same. 282 files gain stored values (626 of the packet, 32 of the document information); 26 keep an unreadable date of the document information as written (26 `CreationDate`, 12 `ModDate`) and 1 the two dates of its packet; 6 files say their page tree was repaired and 1 its page labels; 1 gives 5 dates of notes as written, which were read as other times; the 3 whose Markdown changed (and JSON) give each figure's description once where they gave it two to eight times. Of the 561 held-out files, 141 differ in their JSON, none in their Markdown, and no exit status changed. Instructions per reading (`BenchmarkExtract` 100 and 1,000 pages and `BenchmarkExtractFiles`, one worker, four runs): within the run-to-run spread of the main branch.

- **XPS: a list of documents or of pages that breaks off no longer loses the whole package: the documents and pages it names before the damage are read, and the sound documents after a damaged one (R2).** A FixedDocumentSequence or a FixedDocument whose markup broke off, and a FixedDocument part that could not be opened, refused the whole package with `ErrMalformed`. Now what each list names before the damage is read, a document whose list cannot be read at all has no pages and the others are read, and the document says which lists break off (`input.stream_damaged`: "the part that lists the documents of the sequence cannot be read to its end; the documents it names after the damage are not read", "the list of pages of 1 fixed document cannot be read to its end; ..."). A package whose lists name no page before their damage is still refused. (An archive cut before the part that lists its documents is read too: see the entry above.) doc.go and README now say this exactly.
  - New `TestXPSDamagedLists`; `TestXPSDamaged`'s broken list of pages now expects the page before the damage. Both failed on main.
- **XPS: reading the structure of a document of many pages takes time in proportion to its size (R6).** The page a signature definition's SpotLocation names was looked for over all pages, and the document an outline entry or a link names over all documents, once per location or address: 300,000 locations over 300,000 pages took 24.8 s, 600,000 links over 65,536 documents 17.6 s. The pages and documents are now looked up by their parts in maps built once: 132 ms and 245 ms. The structure is read once per open file and shared by every call (a `sync.Once`), so it is not cut by the context of the call that happens to read it; with the work linear, it no longer needs to be.
  - New `TestXPSStructureCost` (each case bounded at 10 s; failed on main).
- **XPS: the note of a signature definition has the box of the point where its SpotLocation says the signature goes (StartX, StartY) (R27).**
  - New `TestXPSSignatureSpot` (failed on main).
- **XPS: text whose fill names a resource not defined where it is used is no longer `no_ink`, and the page says the name is undefined; a resource dictionary of another part that the package lacks is said (R16).** Such a fill was read as no fill, so its text had the reason `no_ink`. It is now a fill whose brush is not known: the text has no reason, and every reference to a resource that names none defined (fill, transformation, geometry, brush) is counted in `input.repaired` ("1 reference to a resource ({StaticResource name}) names none that is defined where it is used: ..."). A remote dictionary that the package does not have gives `input.stream_damaged` ("1 resource dictionary that the page draws on is not in the package; the resources it would define are not read"); one that cannot be opened is said to be damaged.
  - New `TestXPSUnresolvedResource` (failed on main).
- **XPS: text of font size 0, of no stated size or of a malformed one, and text drawn through a transformation past 1e9, is read and no longer dropped (R17).** A Glyphs element with `FontRenderingEmSize` 0 (which the format allows), missing, negative or not a number ("12,5") was passed over, and so was one whose transformation had a number past 1e9 or not a number. Now text of size 0 is read at its origin, as a PDF's is (`size0.pdf`); a missing or malformed size is read as 0 and counted in `input.repaired`; text through a far transformation is read, its boxes bounded at 1e9 points by the layout as a PDF's are, with `limit.exceeded` and a count. `extract.Fixed.Show` places text of size 0 with no advance.
  - New `TestXPSFontSize` and `TestXPSFarTransform` (both failed on main).
- **XPS: of alternate content, the first Choice that requires only XPS or OpenXPS is read, else the Fallback (R18).** Every Choice was passed over for the Fallback, so content that a writer put only in a Choice that this reader understands was lost. The prefixes of `Requires` are looked up in the declarations of the Choice, of the AlternateContent and of the Canvas elements and the FixedPage around them (ECMA-376 Part 3); a Choice that requires an unknown namespace, or nothing, is passed over, and alternate content with nothing understood and no Fallback is still not read.
  - New `TestXPSAlternateChoice` (failed on main).
- **XPS: an image that the package lacks, or one outside it, is an image block with its place and what the file says it shows (R19).** Such a path gave no block, and its HelpText was lost. Now it is an image block with an empty image (no ID, no bytes), the box of the path and its HelpText or Name; a part the package lacks is said by the page (`input.stream_damaged`), an image outside the package by the document (`input.external_reference`, as before).
  - New `TestXPSImagesNotInPackage` (failed on main).
- **XPS: an outline title or a core property cut at 64 KiB says so, and an outline level out of range is said (R20).** Titles and core-property values longer than 65,536 bytes were cut silently; now with `limit.exceeded` and a count. An OutlineLevel above 64, a fraction, or one that is not a number was read as 64, the whole number below or 1 without a word; now with `input.repaired` and a count.
  - New `TestXPSOutlineBounds` and `TestXPSLongProperty` (both failed on main). `TestXPSSharedFontsWorkers` now spreads its 100 KiB of properties over three properties, each under 64 KiB, so that it still tests what it did.
- **XPS: the opacity of a Path counts for the text of its visual brush, and a `ContextColor` of alpha 0 is transparent (R25, R26).** Text in the visual brush of a path of opacity 0 was not `no_ink`, and neither was text filled with `ContextColor profile 0,...`; both are now, as a fill of `#00rrggbb` is.
  - New `TestXPSPathOpacityVisual` and `TestXPSContextColor` (both failed on main).
- **XPS: a page that states no valid width or height is read as US Letter for what it lacks, and says so (R28).** A page without a width or a height above 0 was read as 816 by 1056 units, both replaced even when one was stated, without a word. Now only the missing one is replaced, and the page says which (`input.repaired`: "the page states no height that is a number above 0 (Height): it is read as 1056 units high (792 points)").
  - New `TestXPSPageSize` (failed on main).
- **XPS: the `input.repaired` and `input.stream_damaged` of a page, and the `input.stream_damaged` of the document, are each one warning, their messages joined (go-fast-core's rule: a shared code once per part or document).** The document said each kind of damage (pieces of parts, the outline, relationships, core properties, signature definitions, documents missing) in a warning of its own; the page's new messages above join the warning of their code that the page has.

- **Fonts: a CMap range whose two codes differ in length is read, and every entry of a font's CMaps that breaks the rules is said with `input.repaired` (R21)** A ToUnicode `bfrange` such as `<0041> <5A> <0041>`, or a `cidrange` of an encoding CMap, whose first and last codes are written with different numbers of bytes was dropped without a word, and its codes came out as U+FFFD with only `text.unmapped_glyphs`. It is now read by the values of its codes, as codes of the longer length, as pdftotext reads it ("BAD aa" where three U+FFFD and "aa" were read). What else breaks the rules of CMaps is counted too: a text that is not well-formed UTF-16 (an odd number of bytes, half a surrogate pair), read as before, and an entry that cannot be read at all (a code that is no string of 1 to 4 bytes, a range that ends before it starts, a text that is neither a string nor a known glyph name, a CID that is no number, more texts than a range has codes, an entry cut short by a keyword, a codespace range whose ends differ in length), left out as before. Each CMap that has any says so in one document warning, `input.repaired` at severity warning, naming the font by its object number and giving each count ("the ToUnicode CMap of the font of object 4 breaks the rules of CMaps: 1 range whose two codes differ in length, read by the values of its codes"). The package documentation (Warnings) says so.
- **Fonts: Adobe's CMaps whose codes are UTF-8 are read as UTF-8, and an encoding this library does not know is said with `input.repaired` (R22)** A composite font whose encoding is `UniJIS-UTF8-H`, `UniGB-UTF8-H`, `UniCNS-UTF8-H`, `UniKS-UTF8-H` (or their `-V` forms, or any other CMap with UTF8 in its name) had its codes read as two bytes each, giving U+FFFD; they are now read as UTF-8 ("日本A", as pdftotext reads it), and for those eight their CIDs, and with them their widths, are those that the CMaps of the same name with UTF16 (built in) give the characters: Adobe's UTF-8 and UTF-16 CMaps of the four collections map every character to the same CID (checked against Adobe's cmap-resources, 87,990 mappings). A font whose encoding names a CMap this library does not have, an embedded CMap without codespace ranges that uses no CMap this library has, or no encoding, still has its codes read as two bytes each, or by the codespace ranges of its ToUnicode CMap, and now says so with `input.repaired` at severity warning ("the font of object 2 names /Foo-H as its encoding, a CMap this library does not have; its codes were read as two bytes each"). The comments that said the tables of the legacy CMaps are not carried are corrected: cjk.bin has 64 of them (R33).
- **Fonts: the width of a CID is found in `/W` however many entries come between it and its range (R32)** The lookup looked back only four ranges from the last one starting at or before the CID, so a CID inside a wide range that five narrower ones followed got `/DW`: a false space in "AB CD" and a wrong box. The ranges are now made disjoint once, when the font is read, and a width is one binary search. Of two ranges that hold a CID, the one that starts at the greater CID gives its width, whatever their order in `/W`, and of two that start at the same CID the later: what the lookup gave before wherever it found a range. A nest of ranges costs at most twice its entries.
  - New tests: `TestCMapRangeOfTwoLengths`, `TestUTF8EncodingCMap` and `TestCIDWidthsPastFourRanges` (the three repros of the review, end to end; all three fail on the main branch), and in internal/font `TestCMapRangeCodeLengths`, `TestCMapDamageCounted`, `TestPredefinedCMapsWellFormed` (the 72 built-in CMaps count no damage), `TestCMapWarnings`, `TestUTF8CMaps`, `TestUnknownCMapWarned`, `TestCIDWidthsAnyOrder` (against a direct reading of the rule over 300 random `/W` arrays) and `TestCIDWidthsNested`. `TestCMapDamage` expects the mismatched range read and counted. `FuzzCMap` and `FuzzFont` have seeds of these, and `FuzzFont` checks that the ranges of widths are sorted and disjoint.
  - Over the public corpus's tune set (1,089 files) and held-out set (561, by hash), JSON and Markdown against the main branch, 0 files missing: Markdown the same for every file; the JSON of 8 tune files and 4 held-out files differs, each only by the new CMap warnings (the same once they are removed). Of the tune files, 6 have identity ToUnicode CMaps whose ranges `<D800> <D8FF> <D800>` to `<DF00> <DFFF> <DF00>` give each code half a surrogate pair ("8 texts that are not well-formed UTF-16"), 1 (issue18099_reduced) a range whose text is the single byte `<00>`, and 1 (issue11922_reduced) the range `<0000> <FFFFFFFF> <>`, now read, whose codes have no text either way. No file of the corpus names an encoding this library does not know, and no width changed. Instructions over every eighth file of the tune set (137), the least of five readings, one worker, two runs: 1.3317 and 1.3349 billion against 1.3309 and 1.3355 billion on the main branch, within the machine's noise; the text of 200,000 two-byte codes of a composite font takes 7 to 8% fewer (80.1 against 87.2 million with 3 ranges of widths, 99.8 against 107.3 million with 400).
- **Fonts: two more things the CMaps of a font hold are said, not passed over.** A range of several codes whose text is empty (`<0050> <0052> <>`), whose text cannot be counted up from code to code, is counted in the CMap's `input.repaired` warning ("1 range whose text is empty, read as giving each of its codes no text"); each of its codes is read with no text, as before. A CMap keeps 256 codespace ranges, and those past them were left out with no warning; they are now counted, and the page gives `limit.exceeded` with their number ("codespace ranges of CMaps past 256 were not read ... (44 ranges)"). New tests: `TestCMapBoundsAndEmptyRanges` (end to end; fails on the main branch), `TestCodespaceRangesPastTheCap`, and a case of `TestCMapDamageCounted`. Over the tune set and the held-out set, JSON and Markdown, against this branch before the change: only issue11922_reduced, whose range `<0000> <FFFFFFFF> <>` is now counted in its CMap's warning, differs.
- **Chains of actions and lists of form fields that name the same object many times are read in time and memory that follow the file** (review findings PDF-R4, PDF-R5).
  - An action whose list of next actions (`/Next`) names one object twice, as `6 0 R` naming `[6 0 R 6 0 R]`, was looked at once for each path through the chain: twice as often at each of the 32 levels a chain may have, so a file of 690 bytes did not end, and a list of next actions that is an object of its own did the same through the actions written in it. Each action object, and each such list, is now looked at once for a page, for its annotations and for the document; what it does is the same each time, and the warnings and stored scripts of real files are the same as before. The bounds on a chain, 32 levels and the first 32 of one list, now say what they leave out, with `limit.exceeded` and a count; they cut it without a word. `TestActionChainsAreWalkedOnce`, `TestActionChainCutIsReported`.
  - A form field put all of its kids on the walk before any was checked against those already met, so fields that all named one list of kids put the whole list on the walk again for each: 50,000 fields naming one list took more than 2 GiB. A field is now put on the walk once, the first time a list names it, and a list of kids that is an object of its own is read once, also to tell whether a field has kids; 100,000 fields naming one list of 100,000 had it parsed again for each once the cache of parsed objects let it go. Both walks of the form, for its actions and for the values no page shows, are held. A field that two lists of kids name is now named from the list that first puts it on the walk; it was named from the one that put it there last before it was read. `TestSharedFieldKidsAreWalkedOnce`.

- **A page whose content stream the limit on decoded bytes cuts keeps the text before the cut** (review finding PDF-R8). The stream took all that was left of the page's limit before it was read, and every font was then refused, those that decode nothing included (the standard 14, and fonts whose program is read only where their text needs it), so the page had no text at all; the warnings said that "the rest" was not read and the page was given `part.no_text`. A font that decodes nothing now takes no room and is used; one that decodes anything is still not loaded once the page has used its limit, and its warning says so with its size and the limit. The warning of a cut content stream gives the bytes read and which limit cut it (what was left of the page's limit, or the limit on one stream), and a page that a limit cut is no longer said to have no text or only images. Pages within their limits read as before: the tune set and held-out files are the same, JSON and Markdown. `TestDecodeCutKeepsTheTextBefore`.
- **XPS: a resource dictionary of another part that a page draws on, nested deeper than 512 elements, is no longer said to be damaged, and its text is read (D20, after D19)** Such a dictionary was scanned with a bound of 512 elements on nesting and no way past it: one nested deeper stopped there, with `input.stream_damaged` "the markup of a resource dictionary that the page draws on is damaged; the resources after the damage are not read", and the text of the visuals of its brushes from there on, with the resources after them, was lost. It is now scanned as the page is, with `DeepNames`: the elements past the bound are given as elements, their end tags counted and not matched, counted in the scanner's `limit.exceeded`, and the dictionary is read to its end; the canvases of its brushes' visuals nested past 255 are read without recursion, as those of the page are (D19), in the page's `limit.exceeded` of them. A dictionary nested a million elements deep is read with under 1 MB allocated. README (XPS, "Nesting") says so.
  - New `TestXPSDepthRemoteDictionary` (a brush's visual nested 300, 600 and 100,000 canvases deep in a dictionary of its own: its text and the resource after it read, the warnings counted, nothing said damaged) and a fourth shape in `TestXPSDepthHostile` (a dictionary of its own a million elements deep). Both fail on the main branch. New fuzz target `FuzzXPSDictionary` (a dictionary of its own that two pages draw on, read with one worker and with four), with seeds nested past the bounds; it is in `.github/fuzz-targets.txt`.
  - Over the public corpus's tune set and the shared corpus's XPS files (1,100 dev files, 564 held-out: 1,089 and 561 PDF files, 11 and 3 XPS), JSON and Markdown against the main branch, 0 files missing: every file byte for byte the same, exit statuses and messages too (the held-out files by hash). Instructions, the least of five readings of each file, one worker, the collector off, two runs: over the 11 dev XPS files 6.1628 to 6.1629 billion against 6.1632 billion on the main branch, and over every eighth file of the tune set (137) 1.3302 to 1.3305 billion against 1.3304 to 1.3305 billion, within the machine's noise.

- **XPS: the text of Canvas elements nested deeper than the reader's bound is read, and a page nested deeper than 512 elements is no longer said to be damaged (D19); pins go-fast-core v0.7.1, which adds `xmlscan.Options.DeepNames`** A Canvas nested more than 255 deep (or the visual of a brush that deep) was passed over with what it held, its text lost, with `limit.exceeded` "the page nests Canvas elements more than 255 deep; what is nested deeper is not read". It is now read, with all it holds, without recursion: the text of each Glyphs element in it is read as any is, placed as the Canvas around the bound places what it holds; the transforms, clips, opacity, names and links of the canvases and brushes in it are not applied, its paths draw nothing, its resources are not read, and of its alternate content the fallbacks are read. Alternate content nested more than 256 deep, read by recursion and bounded by nothing but the scanner, is read so too. The page says how many elements were read so, in a `limit.exceeded` of its own. A page was scanned with a bound of 512 elements on nesting and no way past it: a page nested deeper stopped there, with `input.stream_damaged` "the markup of the page is damaged at byte N; what follows it is not read", and everything after it on the page was lost. Pages are now scanned with `DeepNames`, which gives elements past the bound as elements, their end tags counted and not matched, counted in the scanner's `limit.exceeded`; the page is read to its end. Neither the stack nor the memory a reading takes grows with the depth: a page nested a million elements deep (canvases, visuals of brushes, alternate content) is read with under 1 MB allocated. README (XPS, "Nesting") and SECURITY.md say so.
  - The scanner's two new counts of what its bound cuts (`Stats.DeepNamed`, `Stats.DeepBindings`) are carried with the others in the warnings of the XML read in a PDF (`xmlScanCuts`), with go-fast-core's messages, as `TestXMLScanCutsAll` asks; that reading does not set `DeepNames`, so they stay 0 there.
  - `TestXPSDepth` now holds the new behaviour (it held that the text was lost): 300, 600 and 100,000 nested canvases, their text read and the warnings counted, nothing said damaged; alternate content 300 deep, its fallback read. New `TestXPSDepthHostile` (a million elements deep in three shapes, a ceiling of 16 MB allocated); `FuzzXPSPage` has two seeds nested past the bounds. Both tests fail on the main branch.
  - Over the public corpus's tune set and the shared corpus's XPS files (1,100 dev files, 564 held-out: 1,089 and 561 PDF files, 11 and 3 XPS), JSON and Markdown against the main branch, 0 files missing: every file byte for byte the same, exit statuses too (the held-out files by hash).
- **Pins go-fast-core v0.7.0 (from v0.6.6): reading allocates a little less, and the output is unchanged.** v0.7.0 makes `Location.Chars` and `CharsLength` `uint32`, not `int64`, so that a `Block` is 248 bytes again, not 256: an object of more than 512 bytes that holds pointers carries an 8-byte header inside its size class, so from 256 bytes every array of a `[]Block` grown by append from 3 blocks up took the next size class (go-fast-core: 10 to 20 percent more bytes for such arrays). This library does not name the two fields; the JSON and schema 0.4 are unchanged. Measured with one worker, the collector held off, each file's least of 15 readings (5 rounds of 3; a round of 3 alone varied by up to a few percent from one run to the next), in MB of 10^6 bytes: over the tune set of the public corpus (1,089 files), the 33 files of `testdata/corpus.json` on disk (of 39) and the shared corpus's 15 development PDF and XPS files, 1,230.11 MB allocated where it was 1,232.05 (0.2% less; 339 files less, 15 more), and 7 allocations more. Over the same files and the held-out files (561 of the public corpus, 3 of the shared corpus), JSON with default options, against the main branch: byte for byte the same, exit statuses and messages too, the held-out files compared by hash.
- **Pins go-fast-core v0.6.6 (from v0.6.5): reading allocates a little less, and the output is unchanged.** v0.6.6 declares the fields of `Block`, `Span` and `Part` in the order that leaves the least padding: a `Block` takes 256 bytes where it took 264, a `Span` 56 where it took 64, and a `Part` 112 where it took 120; go-fast-core measured 0.03 percent fewer bytes allocated over every fourth file of the tune set (273). core's `AppendJSON` and `JSONWriter`, which the command writes with, write the keys in the order of the schema as before; `encoding/json` on a document now gives the same keys and values in another order. v0.6.6 also adds the stored kind `master`, which this library does not give. Over the public corpus (1,089 tune files, 561 held out), the 33 files of `testdata/corpus.json` on disk (of 39) and the shared corpus's PDF and XPS files (15 development, 3 held out), JSON with default options, against the main branch: byte for byte the same, exit statuses and messages too, the held-out files compared by hash.
- Pins go-fast-core v0.6.5, which the entry below uses. Its `inflate.Decompressor` no longer puts a buffer too small for the member it read back in its pool, where every larger stream taken from the pool then allocated a buffer of its own; the output is unchanged (the corpus check below).
- **Every place on a page has the page's label: `Loc.PageLabel` (JSON `page_label`, go-fast-core v0.6.5), the page a reader cites, so that one field gives the printed page in every format.** Where the file states page labels (`/PageLabels`), each block of a page, each row of a table (`Table.RowLocs`) and a file attached to the page (its `Source.Origin.Loc`) carry the page's label (`xii`, `A-7`): the label that was already the part's `Name`, which stays as it was. It is given also where the label is the page's number (a range in digits from 1), which `Name` leaves out: the file states it, and a page with a label is told from one without. A page the file labels with nothing (a range with no style and no prefix), and every page of a file with no page labels, gives none. A label longer than 256 bytes (`maxPageLabelBytes`, as go-fast-html bounds an e-book's), which would be written again with every block, is the part's `Name` only, and the page says so with `limit.exceeded` (severity error): "the page's label is longer than 256 bytes and is not given as the page label of the blocks on the page (N bytes)"; a cut label would name another page. The label is counted against the limit on text with its block, as an anchor is. XPS states no page labels (a `PageContent` gives its page's part, size and link targets; a page is numbered by its place in the document), so its pages have none. `TestPageLabelOnEveryPlace` (Roman numerals, digits that are the page's numbers, digits with a prefix; every block, a table's rows and an attached file, with 1 and 4 workers; the JSON and the places of `-loc-markers`; none without page labels) and `TestPageLabelTooLong` (255 and 256 bytes of prefix) fail on the main branch.
  - Over the tune set of the public corpus (1,089 files) and the shared corpus's 15 dev PDF and XPS files, against the main branch: 76 files gain `page_label`, and nothing else changes in their JSON, with spans or without, nor in their Markdown; the other 1,028 are byte for byte the same, as is every exit status and message. The JSON (default options) of the 1,104 files grows from 57,919,542 to 58,986,840 bytes (+1,067,298, +1.84%): 29,020 blocks and 3,778 rows of tables gain a label, 28,433 of those blocks one that is their page's number (65 of the 76 files label every page by its number). Of the 564 held-out files, 31 differ by `page_label` alone and 533 are the same.
  - Cost, measured by the instructions counted in user space for reading the 1,104 dev files above once with one worker, with the garbage collector off (`GOGC=off`, `GOMAXPROCS=1`), the least of 5 runs: 22,824.3 million before and 22,830.3 million after (+0.03%); writing their JSON, 605.7 million and 611.3 million (+0.93%, for the bytes added).
- **Reading a page allocates less: what reading the pages in page order (v0.13.0) added to each page is taken out (D18).** The output is unchanged. The nightly job had found the benchmarks with one worker up to 14.7% slower in processor time than `bench/BASE`, most of it in the garbage collector: v0.13.0 measured its cost with the collector off.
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
