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
