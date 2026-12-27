# XPS and OpenXPS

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
  again the way the page shows it, and its ID is the part's name with the position after it, as `-r90` ([The data of an image](images.md)); and what the file says it shows. An image the package does not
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
