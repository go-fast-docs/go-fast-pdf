- **The pictures of a book take less time where its pages are stored in layers, and more of its pages are one picture.**
  - The ink of such a page is drawn through its mask without a picture of the whole page being made of it first, and of the
    paper, which has fewer rows, each row is made once.
  - Decoding JPEG 2000 goes past the bands in which the file has nothing, as those of ink mostly are.
  - JPEGs are written by go-fast-core's `picture.WriteJPEG`, in less than half the time. The bytes of the pictures that are
    written as JPEG are others than before for it, and the same with every version of Go; without it the output of 1,315
    files is the same, byte for byte.
  - go-fast-core's room for making pictures is 16 times `MaxDecodedBytes`, from 8, and so is the room for pages in layers.
  - Measured with `-images data` at the default limits, four processors for each file, on 41 scanned books in layers: 6,722 of
    7,903 pages are one picture, from 4,845, and 1,417 images are left as JPEG 2000, from 5,136, in 286 s, from 375 s. The
    slowest book takes 19.5 s, from 18.9 s. With the room as it was, the same pages take 201 s. The output is 8.3 GB, from
    6.0 GB, for the pages it has more of as pictures.
  - New `TestSeenThrough`, `TestEmptyRows` and `TestEmptyBands`, which hold the short ways against the long ones.
