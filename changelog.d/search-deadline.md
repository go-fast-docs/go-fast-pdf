- **A deadline ends four more searches over one page, whose time grows by the square.** The search for tables by how the text lines up compares the columns of a page with each other: 8 rows of 60,000 columns, a file of 31 KB, took 39 seconds, and a limit of 1 second ended them after 43. With level rules between the rows it grows with the cube of the columns, and for tables drawn with upright rules with the square of the rows: 100,000 rows in 3 columns, 21 KB, ended after 51. The choice of the block that a named destination is at compares each name with each block, and that of the link of a picture each annotation of its `Link` element with each link. All now look at the context, and these files are given up within 0.2 seconds of a limit of 1 second. A page that is ended there is thrown away. What is read of every other file is unchanged, and costs 0.05% more instructions.
  - Tables drawn with upright rules, when they end for a limit of 100 ms and of 1 second, the same with 1 and with 8 workers:

    | Text of the page | File | Before, 100 ms | Now, 100 ms | Now, 1 s |
    |---|---|---|---|---|
    | 32,000 rows in 3 columns | 7 KB | 5.0 to 5.1 s | 0.13 s | 1.03 s |
    | 8,000 rows in 20 columns | 12 KB | 2.0 to 2.1 s | 0.15 to 0.16 s | 1.05 to 1.06 s |
    | 1,600 rows in 100 columns | 12 KB | 0.53 s | 0.18 to 0.19 s | read whole in 0.53 s |
  - New `TestCalledOffAmongNamesByAnOwnContext`, for a context of the caller's own type that ends before those made from it.
  - New `TestTableSearchOfAPageCalledOff`, `TestAcrossCellsOfAPageCalledOff` and `TestCalledOffAmongNamesAndLinks`.
