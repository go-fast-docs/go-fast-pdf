# Warnings

A page that could not be read whole, or not as it is written, says so in its `warnings`, and so does the
document for what belongs to no page. Most codes are those all go-fast libraries share
([go-fast-core](https://github.com/go-fast-docs/go-fast-core), Warnings). These are this library's own:

| Code | The fact it states |
|---|---|
| `pdf.glyph_text_assumed` | characters of a font that does not say what its glyphs are were read as the characters their codes stand for |
| `pdf.glyph_text_by_outline` | glyphs the file gives no text were read by their outlines, those of the Noto Arabic fonts the library knows |
| `pdf.font_missing` | text is set in a font that the page's resources do not define |
| `pdf.content_stream_damaged` | a content stream is damaged; what came before the damage was read |
| `pdf.content_stream_unreadable` | a content stream could not be decoded, is not a stream, or is not in the file |
| `pdf.content_bytes_skipped` | bytes of a content stream are not valid syntax and were skipped |
| `pdf.object_unreadable` | an object could not be read |
| `pdf.page_tree_damaged` | a node of the page tree is not what it should be |
| `pdf.xref_section_unreadable`, `pdf.xref_entry_unreadable` | a section of the cross-reference data, or an entry of it, is unusable |
| `pdf.string_undecryptable` | a string of an encrypted file could not be decrypted |
| `xps.font_unreadable` | text of an XPS page is set in a font the package does not have or that cannot be read |
