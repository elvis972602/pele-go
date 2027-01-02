# playground

A web page that renders Mermaid text while it is being edited. pele-go is compiled to WebAssembly and runs in the browser. The page consists of static files and needs no server-side code.

## Usage

```sh
sh examples/playground/build.sh
python3 -m http.server -d examples/playground/dist 8080
```

Then open <http://localhost:8080>. Any web server that sends `.wasm` files as `application/wasm` can be used. The page cannot be opened as a local file.

`build.sh` creates the directory `dist`, which contains everything that is needed to publish the page:

| File | Source |
| --- | --- |
| `pele.wasm` | `main.go`, compiled with `GOOS=js GOARCH=wasm` |
| `wasm_exec.js` | `lib/wasm` of the Go installation that compiled `pele.wasm`. The two files must be from the same Go version |
| `examples` | [`examples/diagrams`](../diagrams) |
| `icon.svg` | [`docs/images/icon.svg`](../../docs/images/icon.svg) |
| `LICENSE.txt`, `LICENSE-go.txt` | Licenses of pele-go and Go |
| Other files | `web` |

## Structure

| File | Purpose |
| --- | --- |
| `main.go` | Defines the JavaScript function `peleRender`, which calls `pele.ParseTolerant` and `pele.RenderParsed` |
| `web/worker.js` | Runs `pele.wasm` in a web worker |
| `web/app.js` | Preview, examples, links and download |
| `web/canvas.js` | Pan and zoom canvas for the diagram preview |
| `web/split.js` | Resizable split divider between panels |
| `web/editor.js`, `web/highlight.js` | Text editor and syntax highlighting |
| `web/diagram.css` | Default text of the CSS tab |
| `web/theme.js`, `web/style.css` | Theme and layout of the page |

The worker renders one diagram at a time. It is restarted if the Go program exits, or if a diagram takes longer than 10 seconds.

The diagram is displayed in a shadow tree, so the text of the CSS tab does not affect the rest of the page. Downloaded files contain this CSS.

## Limitations

- In Gantt charts, WebAssembly programs use the current UTC offset of the browser for all dates and ignore changes to and from daylight saving time.
- Links contain the complete text of the diagram, so links to large diagrams are long.
