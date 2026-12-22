- **Pictures are made faster where a document has many large ones: those made at the same time may take 1 GiB together,
  from 256 MiB.** The pictures of two pages scanned at a high resolution filled the 256 MiB, so that the other workers
  waited, however many there were. It concerns `ImagesData` only: without the data of images no picture is made. What is
  given is the same.
  - Measured with `-images data` at the default limits, four processors for each file: 41 scanned books whose pages are
    stored in layers took 359 s, from 481 s, the slowest 17.9 s, from 24.7 s; 185 brochures took 44 s, from 50 s. The cost
    is memory: the most that one of these files took is 1,820 MB, from 1,094 MB, and the most that one took beyond before
    is 920 MB. The output of all 226 is the same. Without the data of images, neither the time nor the memory of 1,130
    files changed.
