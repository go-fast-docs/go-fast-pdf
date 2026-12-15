- **What a file can make the reader hold and parse again is bounded.** An object read counts as the bytes
  read for it and 64 bytes for each of its values, at any depth. That is what it weighs in
  `Extractor.ObjectCacheBytes`, and what each page (128 MiB and 256 times the size of the file, 1 GiB at
  most) and each reading of a document (1 GiB and 4,096 times the size of the file, with the PDF files
  attached to it) may read. A page or a document holds what it read last, and an object that it holds is not
  read again and counts 64 bytes. A page that reaches its bound is cut and says so, and the pages after it are
  read; a document that reaches its own ends there, and where that cuts the outline, the form fields or the
  attached files, the warning says which, all as `limit.exceeded`. None of 2,614 real files reaches a bound
  or reads differently: the page that counts the most takes 20 percent of its bound, and the document that
  does 1.4 percent.
  - Memory: the bytes of strings and names were not weighed, nor values nested more than 64 deep. A file of
    3.3 KB, 100 objects that lead to one string of 1 MiB, held 102 MiB for as long as it was open, and holds
    1.1 MiB. An object of an object stream that was decoded again keeps copies of its strings and not the
    stream.
  - Time: an object heavier than what is kept, named by every page, was parsed for every page. 400 pages and
    one object of 300,000 values (5 KB) took 8.3 seconds, and take 0.08 seconds. With three such objects,
    more than is held, they took 23.8 seconds; the document ends after 19 pages and 1.1 seconds.
  - Time: objects named in turn from two large object streams had a stream decoded again for each. 1,600 of
    them in a file of 97 KB took 28 seconds, and end at the bound of the page after 0.14 seconds.
  - Time: each entry of the cross-reference data that leads into one long token where the header of an object
    should be read the rest of it. 4,000 entries into 800 KB of digits took 6.7 seconds and take 5 ms; white
    space and comments are counted.
  - The objects of an object stream that are never closed are counted for what is read of each.
  - A deadline is honoured while the objects of one page are read, and between object streams decoded again.
  - New `TestStringsOfObjectsKeptAreBounded`, `TestDeepValuesAreWeighed`, `TestObjectKeptDoesNotKeepItsStream`,
    `TestRecoveredObjectsKeptAreBounded`, `TestReadingObjectsIsStopped`,
    `TestDecodingObjectStreamsAgainIsStopped`, `TestHeavyObjectsOfEveryPageAreBounded`,
    `TestPageThatReachesItsBoundEndsNothingElse`, `TestWhatTheDescriptionLeavesOutIsSaid`,
    `TestAnnotationsOfAPageAreBounded`, `TestObjectsHeldByAnOpenFileAreBounded`,
    `TestAttachedFilesShareTheBoundOnReads`, and `TestLongDocumentsAreReadWhole`, which holds long outlines,
    structure trees and forms to a quarter of each bound.
- **A nil key in `Options.Keys` is skipped.** It panicked when the document was encrypted for a certificate;
  the other keys are now tried, and with none the error is `ErrKeyRequired`.
- **An object that is there and empty is said to be empty.** For a page whose `/Contents` names
  `9 0 obj endobj`, the warning said that the file does not have the object.
