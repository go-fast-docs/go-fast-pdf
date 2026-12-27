# Untrusted files

The library is made to be given files from anywhere. Every size that a file decides is bounded: the
input (1 GiB by default), what its streams decode to (1 GiB and 8 times the size of the file together, 64
MiB each; 16 times as much again for the data of images, where that is asked for, of which no more is handed on than the limit), the text and the blocks of the document (256 MiB and 8 times the size of the file), pages,
objects, nesting, the text and the shapes of one page. Decoded bytes and text
are counted for a document and the files attached to it together. Fonts, object streams and the pages of the page
tree count against the limit on decoded bytes, and the pages read side by side decode no more than what is left of
it together, and hold no more text than the limit on text, so the memory of a reading follows its limits whatever
the file stands for and however many workers read it, but for what [SECURITY.md](../SECURITY.md) says is not bounded. For an XPS document the same limits bound what its package
decompresses to, counted page by page. A limit that cuts a document is reported as a warning or
an error, never passed over. When `Extract` fails because its input could not be read, `errors.Is` finds both `ErrMalformed` and the reader's own error; when the context is done, the error is the context's. The library sets no limit of time of its own: a program sets one by giving `Extract` a context with a deadline (`context.WithTimeout`), and a service that reads untrusted files must. Reading stops when the context ends, also inside a long page and, in `Extract` and `ExtractFile`, while a
file whose cross-reference data is unusable, or wrong about an object, is scanned for its objects. One opened
file can be read from many goroutines, and the result is the same for any number of workers.
[SECURITY.md](../SECURITY.md) has the threat model, every default, and how to report a problem.
