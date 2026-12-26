- **The descriptions of formulas in tagged PDFs are read.** The `/Alt` of a `Formula` element (words from Word, the
  LaTeX source from LaTeX) follows the block that holds the formula, as a `note` of type `attribute` with the box of
  the formula. The text of the formula stays as it was. A formula drawn as an image gives its description to the image,
  as a figure does.
  - New test `TestFormulaDescription`: it failed before the change.
- **The descriptions of figures and formulas are read up to 16 MiB for a page.** One string that very many figures
  refer to was read again for each: a file of 2.3 MB with 20,000 of them took 1.3 GB of memory, and now takes 60 MB.
  Those past the bound are counted in `limit.exceeded`.
  - `TestLimitStructure` has the case: it failed before the change.
- The warning about a description longer than 64 KiB says "descriptions of figures and formulas".
