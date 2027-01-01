# svg

Converts a Mermaid file to SVG.

## Usage

```sh
go run ./examples/svg examples/diagrams/overview.mmd > overview.svg
```

Without a file, the command reads standard input. If the diagram is invalid, it prints the error and exits with status 1.

| Flag | Description |
| --- | --- |
| `-theme name` | Theme of the SVG: `light`, `dark`, or `auto` to select one by the color scheme of the page |
| `-values` | Write colors without CSS variables, for software that does not support them |
| `-css file` | Embed a stylesheet in the SVG |
| `-width px` | Available width. Wide diagrams use a narrower layout if possible |

## Themes

An SVG that is displayed with `<img>`, or opened as a file, does not inherit CSS variables from a page. Use `-theme` to set the colors:

```sh
go run ./examples/svg -theme dark examples/diagrams/overview.mmd > overview-dark.svg
```

Use `-css` for a stylesheet with other variables or rules, such as [`dark.css`](../diagrams/dark.css). It is inserted as is, so only use trusted files.

The images in the main README were created with this command. Run the following from the root of the repository to update them:

```sh
for f in examples/diagrams/*.mmd; do
  name=$(basename "$f" .mmd)
  go run ./examples/svg "$f" > "docs/images/$name-light.svg"
  go run ./examples/svg -theme dark "$f" > "docs/images/$name-dark.svg"
done
```
