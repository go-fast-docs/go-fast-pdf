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
