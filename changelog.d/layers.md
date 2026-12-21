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
