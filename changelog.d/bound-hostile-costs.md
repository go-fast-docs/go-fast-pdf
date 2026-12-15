- **What a file can make the reader hold and parse again is bounded.** An object read counts as the bytes
  read for it and 64 bytes for each of its values, at any depth. That is what it weighs in
  `Extractor.ObjectCacheBytes`, and what each page (128 MiB and 256 times the size of the file, no more than
  `MaxDecodedBytes`, and 16 MiB at least) and each reading of a document (1 GiB and 1,024 times the size of
  the file, with the PDF files attached to it) may read, whether or not it was kept. What the bound leaves
  out is said as `limit.exceeded`. Of 1,631 real files, the page that counts the most takes 17 percent of its
  bound and the document that does 4 percent; none reads differently.
  - Memory: the bytes of strings and names were not weighed, nor values nested more than 64 deep. A file of
    3.3 KB, 100 objects that lead to one string of 1 MiB, held 102 MiB for as long as it was open, and holds
    1.1 MiB. An object of an object stream that was decoded again keeps copies of its strings and not the
    stream.
  - Time: an object heavier than what is kept, named by every page, was parsed for every page. 400 pages and
    one object of 300,000 values (5 KB) took 7.9 seconds; the document now ends after 54 pages and 0.9
    seconds. A large object that two pages have used is held for the rest of the reading, up to four times
    `ObjectCacheBytes` of them.
  - Time: each entry of the cross-reference data that leads into one long token where the header of an object
    should be read the rest of it. 4,000 entries into 800 KB of digits took 6.7 seconds and take 5 ms; white
    space and comments are counted.
  - The objects of an object stream that are never closed are counted for what is read of each.
  - A deadline is honoured while the objects of one page are read, and between object streams decoded again.
  - New `TestStringsOfObjectsKeptAreBounded`, `TestDeepValuesAreWeighed`, `TestObjectKeptDoesNotKeepItsStream`,
    `TestRecoveredObjectsKeptAreBounded`, `TestReadingObjectsIsStopped`,
    `TestDecodingObjectStreamsAgainIsStopped`, `TestHeavyObjectOfEveryPageIsBounded`,
    `TestAnnotationsOfAPageAreBounded`, `TestObjectsHeldByAnOpenFileAreBounded` and
    `TestAttachedFilesShareTheBoundOnReads`; they failed before the change.
- **A nil key in `Options.Keys` is skipped.** It panicked when the document was encrypted for a certificate;
  the other keys are now tried, and with none the error is `ErrKeyRequired`.
- **An object that is there and empty is said to be empty.** For a page whose `/Contents` names
  `9 0 obj endobj`, the warning said that the file does not have the object.
