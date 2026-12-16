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
