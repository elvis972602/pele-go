# Changelog

Notable changes to this project are documented in this file. The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and versions follow [Semantic Versioning](https://semver.org). Before v1, minor versions can contain breaking changes.

## [Unreleased]

### Added

- `Options.Theme` and `Options.DarkTheme` set the colors of a diagram in Go, including for SVG that is used as an image. `Options.Colors` and `Options.ThemePlacement` select how they are written.
- `ColorValues`, for software without support for CSS variables.
- `Registry`, `NewRegistry`, `DefaultRegistry` and `Options.Registry`, for sets of diagram types that are independent of the default registry. `DetectType`, `Supports` and `DiagnoseRender` accept options.
- Package `diagrams`, which lists the built-in diagram types.
- Module `fontmeasure`, which measures text with TrueType and OpenType fonts.
- `Scene.Fill`, the initial fill of a scene.

### Fixed

- A panic for architecture diagrams with a title that consists of a single quotation mark, such as `service a["]`.

## [0.1.0] - 2026-12-31

Initial release, based on Pele 1.13.0.

### Added

- Rendering of all 33 Pele diagram types to SVG.
- Rendering to a scene of vector primitives, with hit testing.
- Tolerant parsing with diagnostics and suggested edits, for editors.
- Replacement of built-in diagram types, and custom diagram types.
- Custom text measurers, icons and formulas.
- Optional flowchart layouts: `EnhancedLayout` and `Orthogonal`.
- [Playground](https://elvis972602.github.io/pele-go/) that runs in the browser, using WebAssembly.

[Unreleased]: https://github.com/elvis972602/pele-go/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/elvis972602/pele-go/releases/tag/v0.1.0
