# Contributing

Bug reports and pull requests are welcome. For larger changes, open an issue first.

## Reporting bugs

Include the diagram source, the options, and the expected and actual output. Check whether [Pele](https://pele.run) renders the diagram in the same way. Behavior that is the same in Pele should be reported to Pele, because this project follows its output.

## Making changes

- The SVG output must match that of the Pele version in `pele.UpstreamVersion`. New behavior that differs from Pele must be optional and off by default.
- Do not add dependencies. The root module uses only the standard library. Code that needs other modules belongs in a separate module, such as `fontmeasure`.
- Code that is ported from Pele must keep JavaScript semantics. Use `jsstr.Regexp` instead of `regexp.MustCompile`, and the functions in `internal/jsstr` and `internal/util` for white space, numbers, UTF-16 offsets and URLs.
- Do not edit the expected results in `testdata` to make a test pass. They are generated with Pele.

## Testing

```sh
gofmt -l .
go vet ./...
go test ./...
(cd fontmeasure && go vet ./... && go test ./...)
```

Changes to parsing, layout or rendering should also be compared with Pele. This requires Node.js 22.15 or later:

```sh
git clone --branch 1.13.0 --depth 1 https://github.com/obsidianmd/pele ../pele
PELE_UPSTREAM=../pele go test ./internal/difftest -v
```

Set `PELE_SEED` to a different number to test other inputs.

On arm64, Go combines multiplications and additions, which can change the rounding. Turn this off to compare only the logic:

```sh
PELE_UPSTREAM=../pele go test -gcflags=all=-d=fmahash=qn ./internal/difftest -v
```

If you fix a difference from Pele, add a case to `testdata/regressions.json`. Generate the expected result with Pele:

```sh
echo '{"source":"pie\n \"A\" : 1","options":{}}' |
  TZ=UTC node internal/difftest/upstream.mjs ../pele
```

To search for inputs that cause a panic or an endless loop, run one of the fuzz tests:

```sh
go test -run '^$' -fuzz FuzzRender -fuzztime 1m -fuzzminimizetime 10x .
go test -run '^$' -fuzz FuzzParseTolerant -fuzztime 1m -fuzzminimizetime 10x .
go test -run '^$' -fuzz FuzzTheme -fuzztime 1m -fuzzminimizetime 10x .
go test -run '^$' -fuzz FuzzBuildFromSVG -fuzztime 1m -fuzzminimizetime 10x ./scene
```

Go writes a failing input to `testdata/fuzz`. Add a test for it with the fix.

## License

Contributions are licensed under the [MIT License](LICENSE).
