- **What is kept of the objects of a hostile file is weighed whole.** `Extractor.ObjectCacheBytes` did not weigh
  the bytes of strings and names, nor values nested more than 64 deep. A file of 3.3 KB, 100 objects that lead to
  one string of 1 MiB, held 102 MiB for as long as it was open, and holds 1.1 MiB. An object of an object stream
  does not keep the decoded stream, and the objects that only a scan finds are kept within the same bound. The
  prefix of a page label is held to 1,024 bytes, as other names are. This costs 0.3 to 0.4 percent of the
  instructions over real files, and 4 to 16 percent for most long generated files whose objects are in object
  streams (19 at the most). A file whose objects only just fitted without their strings is now parsed again in
  part: one of 60 KB took 88 percent more, 4 milliseconds.
- **A deadline ends every reading.** The context is asked for each object of a PDF file that is looked up, also
  while the outline, the destinations, the form fields, the page labels, the attached files and the structure
  are read, and before an object stream is decoded again. Nothing of a reading that was ended is kept: the next
  one of the same `File` is whole. `SECURITY.md` names the costs that only a deadline ends.
- **What stands where the header of an object should be is read for 4 KiB at most.** Each entry of the
  cross-reference data that led into one long number, string, comment or run of white space read it to its end. An
  object whose header ends further on is found by scanning. The warning of objects found so (`input.repaired`)
  no longer says that the cross-reference data is wrong about them, but that they could not be read where it says.
- **A nil key in `Options.Keys` is skipped.** It panicked when the document was encrypted for a certificate;
  the other keys are now tried, and with none the error is `ErrKeyRequired`.
- **An object that is there and empty is said to be empty.** For a page whose `/Contents` names
  `9 0 obj endobj`, the warning said that the file does not have the object.
