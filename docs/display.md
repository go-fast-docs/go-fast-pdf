# What the file declares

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

An image of a tiling pattern's cell is one block for all the areas the pattern fills (Images, in [What it reads](reading.md)): it has
a reason only when the reason holds for every one of them, or is said in the cell itself. With no image
blocks (`ImagesNone`), the note that keeps what the file says an image shows has the reasons the image
block has with them.

The searchable text of a scanned page is text in render mode 3 over the picture of the page, so it is
`no_ink`: leaving out `no_ink` leaves out a scan's text. The page says that it is such a page ([Scanned pages that hold their text](images.md#scanned-pages-that-hold-their-text)).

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
