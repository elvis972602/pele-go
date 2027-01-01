# pele-go

pele-go renders Mermaid diagrams to SVG. It is a Go port of [Pele](https://github.com/obsidianmd/pele); `pele.UpstreamVersion` is the ported version.

## Layout

- `pele.go`, `diagnostic.go`: public API.
- `core/`: public types. Package `pele` has aliases for them.
- `diagrams/<type>/`: model, parser and renderer of each diagram type. The structure follows `src/diagrams/<type>/` in Pele.
- `diagrams/diagrams.go`: list of all diagram types. `all/` registers them in the default registry.
- `fontmeasure/`: separate module that measures text with font files. It can use `golang.org/x/image`.
- `scene/`: vector representation of a rendered diagram.
- `internal/engine/`: registration, parsing and rendering.
- `internal/layout/`, `internal/svg/`, `internal/text/`: shared layout, SVG output and text measurement.
- `internal/jsstr/`, `internal/jsmath/`: JavaScript string, number and regular expression semantics.
- `internal/theme/`: applies `Options.Theme` to rendered SVG. It is not ported from Pele.
- `internal/difftest/`: comparison with a checkout of Pele.
- `testdata/`: expected results generated with Pele.

## Rules

- SVG output must be identical to that of Pele. Port the logic of the TypeScript source, including its quirks.
- Do not change the expected results in `testdata` to make a test pass.
- Do not add dependencies to the root module.
- Use `jsstr.Regexp` for patterns ported from Pele, and `internal/jsstr` for white space, numbers and UTF-16 offsets.
- Only export what callers need, and document every exported identifier.

## Validation

Run `gofmt -l .`, `go vet ./...` and `go test ./...`, also in `fontmeasure` if it is affected. After changes to parsing, layout or rendering, also run the comparison with Pele described in [CONTRIBUTING.md](CONTRIBUTING.md#testing).
