# Editor support

`pele.Parse`, `pele.Render` and `pele.RenderScene` stop at the first error. For text that is being edited, use the tolerant functions:

- `pele.ParseTolerant` returns a model.
- `pele.RenderPreview` returns a scene.

Both also return a `[]pele.Diagnostic`. If there are diagnostics and the first result is not nil, it is a partial preview. If it is nil, the text cannot be displayed as a diagram.

```go
src := "flowchart TD\n  A --> B\n  B -->"
sc, diagnostics := pele.RenderPreview(src)
// sc contains A and B.
for _, d := range diagnostics {
	if d.Fix != nil {
		fixed := src[:d.Fix.Range.Start.Offset] + d.Fix.NewText + src[d.Fix.Range.End.Offset:]
		suggest(d.Message, fixed)
	}
}
```

## Diagnostics

`Range` is half-open and refers to the original text, including front matter. Offsets count bytes from zero. Lines and columns count from one, and columns are in UTF-16 code units. `Range` is nil if the position is unknown, and empty at an insertion point.

`Expected`, `Found`, `Suggestion` and `Fix` are optional. Apply a fix only to the text that it was reported for.

`pele.DiagnoseRender` converts an error from `RenderParsed` or `RenderParsedScene` to a diagnostic.

## Recovery

The strict parser is run again, up to eight times, on a copy of the text in which the reported error is repaired or its statement is removed. Incomplete edges and labels in flowcharts, and missing terminators of some blocks, are repaired.

Limits, semantic errors and unsupported diagram types are not recovered from. Use the strict functions to validate text before it is saved or exported.
