# svg

Converts a Mermaid file to SVG.

## Usage

```sh
go run ./examples/svg examples/diagrams/overview.mmd > overview.svg
```

Without a file, the command reads standard input. If the diagram is invalid, it prints the error and exits with status 1.

| Flag | Description |
| --- | --- |
| `-css file` | Embed a stylesheet in the SVG |
| `-width px` | Available width. Wide diagrams use a narrower layout if possible |

## Themes

An SVG that is displayed with `<img>`, or opened as a file, does not inherit CSS variables from a page. Use `-css` to embed them:

```sh
go run ./examples/svg -css examples/diagrams/dark.css examples/diagrams/overview.mmd > overview-dark.svg
```

The stylesheet is inserted as is, so only use trusted files.

The images in the main README were created with this command. Run the following from the root of the repository to update them:

```sh
for f in examples/diagrams/*.mmd; do
  name=$(basename "$f" .mmd)
  go run ./examples/svg "$f" > "docs/images/$name-light.svg"
  go run ./examples/svg -css examples/diagrams/dark.css "$f" > "docs/images/$name-dark.svg"
done
```
