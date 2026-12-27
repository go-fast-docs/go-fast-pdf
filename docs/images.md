# The data of an image

With `--images data` (`ImagesData`) the first block that shows an image has its data, and the data is the
picture as the page shows it, however the file stores it.

- **The right way up** - the file places a picture on the page by a matrix, which can turn or mirror it, and
  the page can be turned as a whole: a scan is often stored upside down and turned over where it is drawn.
  The data is given as it is seen, in one of eight positions: the right angles, and each mirrored. A picture
  drawn at another angle is given in the nearest of them.
- **In its colours** - samples and JPEG are made gray or RGB by the image's `Decode` array and colour space. A JPEG
  of four inks (CMYK), which other programs show as a negative or not at all, is one of those. Inks are made the
  colours measured of them in print ([Fogra](https://www.fogra.org)'s data of offset printing, FOGRA47L): cyan is a
  printed cyan, not the (0, 255, 255) of a screen. White paper stays white, solid black is black, and black alone
  a gray without a tinge.
- **With its mask** - a soft mask, a stencil mask or a range of colours left out is the alpha of a PNG. A mask
  can have more pixels than its image: in a scan stored in layers the image is a coarse layer of colour, and
  the mask is the letters. The data then has the pixels of the mask, each in the colour of the pixel of the image it
  lies in.
- **The layers of a scanned page as one picture** - a scanner that keeps files small stores a page as an image of the
  paper and, over it, its ink: images seen through a mask of one bit a pixel, or stencils painted in the colour of
  the ink. None of them alone is the page. Where a page is stored so, there is one image block for all of them:
  its ID is theirs, in the order they are painted, joined by `+` (`obj-38+obj-39`), `"attrs": {"layers": "2"}` says how
  many they are, its place is that of the paper, and with `ImagesData` its data is one picture of the page, with as many
  pixels as the finest layer has where it lies: a JPEG, gray where every layer is, or a PNG where every layer is
  gray and has one bit a pixel, is a stencil or is of one pixel, which is a page in black and white. A page is taken for one when an image covers half of it or more, and
  each image painted after that one lies within it, to half a percent of the page, the same way up, is seen through
  such a mask or is such a stencil, and has nothing painted before it since the image before that could show: text
  with ink, a path or a shading. The page has no text, or is a scan that holds its text (`part.image_text`); it is a page of a PDF, not of an XPS document; and a picture of more than 64 images is not made.
  Nothing is decoded to find that out, so the blocks are the same without the data, but in one case: where the data is
  asked for and one of the layers cannot be made as the page shows it, or there is no room left for the picture of
  all of them, each image has its own block and its own data, as on any other
  page. The colour of a stencil is read where the page writes it as gray, as red, green and blue or as four inks, in
  a colour space of the device or an `ICCBased`, `CalGray` or `CalRGB` one, without the profile; a stencil in another
  colour space is no layer.

| In the file | Given as |
|---|---|
| JPEG that is this picture as it is: upright, gray or RGB, with no mask | the file's own bytes, not decoded. Only an orientation in its EXIF data, which a PDF viewer does not follow and other programs do, is set to upright in the copy |
| Any other JPEG | decoded and written again: JPEG of quality 92, with half the resolution in colour (4:2:0), and the colour profile of the first where the colours are still its own; with a mask PNG |
| Samples of 1 to 16 bits (gray, RGB, CMYK, Lab, indexed, inks), CCITT fax, JBIG2, stencil masks | PNG |
| JPEG 2000 | decoded and written again: JPEG of quality 92, or PNG where the image has a mask, opacity of its own (`SMaskInData`), a table of colours or is a stencil |

`width` and `height` are those of the picture as it is shown, with `--images meta` too: of its mask, where
that has more pixels. So is the `id`:
`obj-12` is the image of object 12 the way it is stored, `obj-12-r90`, `-r180` and `-r270` are the same turned
clockwise, `obj-12-m` is mirrored left to right, and `obj-12-m90`, `-m180` and `-m270` mirrored and then turned
clockwise. An image drawn in two positions is two pictures, and each has its data once in the document; equal
IDs are equal data. The bounding box is where the picture is on the page, and does not depend on any of this.

A picture is always given whole, so that a program sees all that is in its documents. What a page does not
show — the part outside a clipping path (`W`, `W*`) or a form's `/BBox` — is stated, not done: `crop` says,
as parts of the stored width and height (`left`, `top`, `right`, `bottom`) and the stored `width` and `height`
in pixels, what the page cuts off, so that a program can cut the part shown itself. It is nil where the page
shows all of the picture.

What cannot be done is said. A JPEG that is damaged, or that a limit leaves no room for, is given as the file
holds it (its block then gives the type, the size and the ID it is stored with, which `--images meta` cannot know), and so is a JPEG 2000 image that cannot be
decoded; a picture whose mask cannot be read is given without it, one whose mask
is too fine for the limits with its own pixels, and one whose
colours are mixed with those of a matte (`/Matte`) keeps them so. The page has the warning
`image.as_stored` with the number of such images and the reason for the first, and `limit.exceeded`
where it was a limit. An object of more than 65,536 elements that an image names as its colour space,
colour key, decode array or filters is not read: the image is read as if the entry were not there, and the
file says so with one `limit.exceeded`.

What is decoded for pictures is counted apart from what the pages take, so that asking for the data never costs a page or its text. It follows
from the limit on decoded bytes (`--max-decoded-bytes`), and so does the data handed on:

- **Work**: 16 times the limit may be decoded and made for pictures, so 16 GiB and 128 times the size of the file by default, and
  16 times whatever smaller limit is set. A letter page scanned at 600 dpi in black and white takes 4 MB of it, and one at 300 dpi in colour 59 MB
  as samples, or 34 MB as a JPEG that is written again: 1,000 pages of the first kind take a quarter of it. Once it is used up, a JPEG is given as the file
  holds it, and an image of any other kind has no data.
- **Data**: the data of all images together is at most the limit. The first image past it, in the order of the pages, and all
  after it have none.

The pages of the images that are cut say so (`limit.exceeded`).

Decoding a JPEG and writing it again takes from 4 (plain gray) to 66 milliseconds (noise with a mask, written as PNG) for a
million pixels on one core. The pictures are made beside the pages, and both share the workers: no more run
at a time than `--workers` says. Each is made once however many pages show it, and the result is the same for any number. Most documents have no such JPEG and
take no longer for it. A report of 2,410 pages, 423 MB, with 38,000 pictures in CMYK, most of them tiny:

| With the data of the images | 1 worker | 4 | 12 | 24 |
|---|---|---|---|---|
| Time | 20 s | 7 s | 4 s | 4 s |
| Peak memory | 1.8 GB | 2.0 GB | 2.4 GB | 2.6 GB |

On one core 7 of the 20 seconds go into the JPEG pictures that are decoded and written again. (At most 12 cores were used, for 24 workers too.)

## Scanned pages that hold their text

Many scans have text under the picture: a scanner or another program recognised it (OCR) and put it on the page,
where it can be searched and copied but not seen. **That text is somebody's OCR and can be wrong or incomplete.
The picture is the original. So by default you get both**: the text, marked `no_ink` where the file draws it so, and the picture.

Such a page says what it is:

- The page has the warning `part.image_text` (info): "pictures cover 100% of the page; 1975 of its 1975 characters have
  no ink or lie under a picture". It is given when pictures cover at least half of the page, and at least half of its characters
  are drawn with no ink, or 85% of them are either drawn with no ink or painted first and then covered by a picture. Spaces are not counted.
- Each picture with such text in its box says how many characters, on any page: `"attrs": {"text_under": "1975"}`.
  None there means no such text. A scan with none, or with very few, still needs OCR.

Both are facts of the file. Neither says that the text is right. A page of pictures with no text has `part.image_only`, as before.

To work with the text alone, and not pay for the pictures, hold them back: `Extractor.SkipScanImages`
(`--skip-scan-images 200`), off by default. With `ImagesData`, the pictures on pages with that warning and at least that many
such characters then have no data. They are not decoded, which saves time. They are still listed, with place and size, and say why they are
empty: `"no_data": "part.image_text"`; the warning says it too. Pages with fewer characters, scans without text and all other pages
keep their pictures. A picture that is also on such another page has its data there.

132 files that are mostly scans, 17,684 pages, read with `--images data` and one worker:

| `--skip-scan-images` | Time | Data of pictures | Pages held back |
|---|---|---|---|
| 0 (default) | 48 s | 1,082 MB | 0 |
| 200 | 27 s | 505 MB | 10,746 |
| 1 | 18 s | 341 MB | 12,376 |

**What you lose**: whatever is only in the picture. On about one in five of the scanned pages looked at for this, that was a figure or an equation;
on some it was a signature or a note by hand.

Not found: a scan whose picture covers less than half of the page, because it was cut to the printed area. In the other direction, a designed page
whose pictures cover it, with hardly any text but what is hidden, is marked too, which is why the setting takes a number: of 4,950 pages of brochures,
magazines, slides and picture books 54 had the warning, and one of them, a photographed flyer, 200 such characters or more. A picture that can be seen through (a stencil, a mask,
an opacity below 1, a blend mode, a pattern) is not taken to cover what was painted before it, and neither is one cropped to a shape other than a rectangle.
Of a picture cropped to a rectangle, the part that shows counts; of one cropped to another shape, the box of that shape counts as part of the page covered. In XPS the same holds, but only for text
with no ink: whether an XPS picture can be seen through is in its data, which is not read for this, and a picture counts whole there, cropped or not.
