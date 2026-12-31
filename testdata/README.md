# Test data

`golden/` holds 522 diagrams across all 33 types, with the SVG, size and links
that Pele 1.13.0 produces for each. The sources come from the documentation
corpus in Pele's test suite (`tests/corpus`), which is based on the Mermaid
documentation.

`regressions.json` holds inputs for which this port once differed from Pele.
The expected results were also generated with Pele 1.13.0.

Do not edit expected results by hand. To compare against a checkout of Pele,
see `internal/difftest`.

Pele and Mermaid are both released under the MIT License (see `LICENSE` in the
root of this repository for its terms):

- Pele: Copyright (c) 2026 kepano, https://github.com/obsidianmd/pele
- Mermaid: Copyright (c) 2014 - 2026 Knut Sveidqvist, https://github.com/mermaid-js/mermaid
