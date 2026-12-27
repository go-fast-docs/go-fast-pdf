# Limitations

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
  that a limit leaves no room for, is given as the file holds it (`image/jp2`), and the warning `image.as_stored` says why ([The data of an image](images.md))
- **Tagged PDF** - of the structure tree, headings, tables, lists, the descriptions of figures and formulas, where its
  paragraphs (P) end and the identifiers of its elements are read, and its order where the white space of
  a page leaves the order open; where white space separates blocks it decides, so a text box that a word
  processor puts in the tree where it is anchored is still read where it stands. The tree's nesting of lists is not used: their levels are found by indent
- **No OCR** - text that is under a scan is read as the file has it, right or wrong ([Scanned pages that hold their text](images.md#scanned-pages-that-hold-their-text)). A scan without a text layer gives its images and the warning `part.image_only`. A page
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
