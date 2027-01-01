<div align="center">

<img src="docs/images/icon.svg" width="128" height="128" alt="">

# pele-go

[English](README.md) | [繁體中文](README.zh-TW.md) | [简体中文](README.zh-CN.md)

[![Go Reference](https://pkg.go.dev/badge/github.com/elvis972602/pele-go.svg)](https://pkg.go.dev/github.com/elvis972602/pele-go)

</div>

pele-go 是纯 Go 实现的 [Mermaid](https://mermaid.js.org) 图表渲染库，输出 SVG。不需要浏览器、JavaScript 运行时或第三方模块。可以在[在线试用页](https://elvis972602.github.io/pele-go/)直接试用，所有计算都在浏览器中执行。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/overview-dark.svg">
  <img src="docs/images/overview-light.svg" alt="流程图：Mermaid 文本解析为模型，再渲染为网页使用的 SVG，或 canvas 与 GUI 使用的 scene。">
</picture>

本项目是 kepano 的 [Pele](https://github.com/obsidianmd/pele) 1.13.0 的非官方移植，与 Pele、Obsidian、Mermaid 没有隶属关系。图表采用 Pele 的布局和视觉风格，与 Mermaid.js 不同。

v1 之前 API 可能会有变动。

本文档译自[英文版](README.md)，如有出入，以英文版为准。

## 安装

```sh
go get github.com/elvis972602/pele-go
```

需要 Go 1.26 或更高版本。

## 使用

```go
package main

import (
	"fmt"
	"log"

	pele "github.com/elvis972602/pele-go"
	_ "github.com/elvis972602/pele-go/all"
)

func main() {
	result, err := pele.Render("flowchart LR\n  A[Mermaid text] --> B[SVG]")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(result.SVG)
}
```

导入 `all` 会注册所有图表类型。如果只需要部分类型，可以单独注册：

```go
import (
	pele "github.com/elvis972602/pele-go"
	"github.com/elvis972602/pele-go/diagrams/flowchart"
	"github.com/elvis972602/pele-go/diagrams/pie"
)

func init() {
	pele.Register(flowchart.Diagram, pie.Diagram)
}
```

`Register` 修改的是整个程序共用的默认 registry。需要独立的一组类型时，可以创建自己的 registry，再通过选项传入。包 `diagrams` 会列出内置类型，但不会注册：

```go
registry := pele.NewRegistry(diagrams.All()...)
result, err := pele.Render(src, pele.Options{Registry: registry})
```

`Render` 可以传入 [`Options`](https://pkg.go.dev/github.com/elvis972602/pele-go/core#Options)，设置可用宽度、字体、图标和各种上限。同一张图需要多次渲染时，先调用 `Parse`，再把结果传给 `RenderParsed`。

在命令行转换文件：

```sh
go run github.com/elvis972602/pele-go/examples/svg@latest diagram.mmd > diagram.svg
```

## 图表类型

<table>
  <tr>
    <td width="50%" align="center">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/sequence-dark.svg">
        <img src="docs/images/sequence-light.svg" alt="时序图">
      </picture>
    </td>
    <td width="50%" align="center">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/class-dark.svg">
        <img src="docs/images/class-light.svg" alt="类图">
      </picture>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/gantt-dark.svg">
        <img src="docs/images/gantt-light.svg" alt="甘特图">
      </picture>
    </td>
    <td width="50%" align="center">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/mindmap-dark.svg">
        <img src="docs/images/mindmap-light.svg" alt="思维导图">
      </picture>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/git-dark.svg">
        <img src="docs/images/git-light.svg" alt="Git 图">
      </picture>
    </td>
    <td width="50%" align="center">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/xychart-dark.svg">
        <img src="docs/images/xychart-light.svg" alt="XY 图表">
      </picture>
    </td>
  </tr>
</table>

源文件在 [`examples/diagrams`](examples/diagrams)。

支持 Pele 的全部 33 种图表，包括流程图、时序图、类图、状态图、ER 图、甘特图、饼图、思维导图和 Git 图。关键字和对应的包请参见[英文版的列表](README.md#diagram-types)。

## 主题

颜色和字体都是 CSS 变量，可以设置在 SVG 或其外层的任意元素上：

```css
.pele {
  --pele-bg: #fffcf0;
  --pele-fg: #100f0f;
  --pele-surface: #f2f0e5;
  --pele-border: #cecdc3;
  --pele-font: sans-serif;
}
```

SVG 作为图片使用时，不会继承网页的变量，此时可以在 Go 中设置颜色。同时设置两个主题时，图片会跟随网页的浅色或深色模式：

```go
result, err := pele.Render(src, pele.Options{
	Theme:     &pele.Theme{Background: "#fffcf0", Foreground: "#100f0f"},
	DarkTheme: pele.DarkTheme(),
})
```

软件不支持 CSS 变量时，请把 `Options.Colors` 设为 `pele.ColorValues`。所有变量和选项请参见 [Theming](docs/theming.md)（英文）。

布局之前会先测量文本宽度，默认使用 Arial 的字符宽度。使用其他字体时，请设置 `Options.FontFamily` 和 `Options.Measurer`。独立的模块 [`fontmeasure`](fontmeasure) 可以测量 TrueType 和 OpenType 字体。

## Scene

`RenderScene` 返回图表的形状、路径和文本，而不是 SVG，并提供命中测试，适合在 canvas 或原生窗口中绘图的程序。请参见 [Scenes](docs/scene.md)（英文）和 [`examples/scene`](examples/scene)。

## 编辑器

`ParseTolerant` 和 `RenderPreview` 能从许多语法错误中恢复，并报告源码范围和建议的修改。请参见 [Editor support](docs/editors.md)（英文）。

## 扩展

程序可以替换或包装内置的图表类型，也可以添加新的类型。以下示例设置所有流程图的字号：

```go
d := *flowchart.Diagram
d.Render = func(model any, in pele.RenderInput) (pele.Rendered, error) {
	in.Options.FontSize = 32
	return flowchart.Diagram.Render(model, in)
}
pele.Register(&d)
```

添加图表类型的示例请参见[包文档](https://pkg.go.dev/github.com/elvis972602/pele-go)。

## 安全性

图表中的文本会经过转义，链接、图片和样式会经过过滤。除非在 `Options` 中另行设置，链接只允许 `http`、`https`、`mailto` 和 `tel`，图片只允许 `http` 和 `https`。源码和 SVG 的长度，以及流程图和 agentflow 图的边数，也都有上限。

以下由调用方负责：

- `Options.Icons` 和 `Options.Math` 返回的标记会直接插入，不经过过滤。
- 错误信息可能包含图表内容，插入 HTML 之前必须转义。
- `Internal` 为 true 的链接是笔记名称，不是过滤后的网址。

## 与 Pele 的差异

`testdata` 中的 522 个示例和随机修改的输入都经过测试，SVG 与 Pele 1.13.0 相同。已知的差异：

- JSON 格式错误的信息文本不同。
- 不符合 `dateFormat` 的日期只接受常见格式。Pele 会交给 JavaScript 的 `Date` 处理。
- 转换国际化域名时，没有使用完整的 IDNA 映射表。
- 在 Go 会合并乘加运算（FMA）的平台上，例如 arm64，舍入结果在极少数情况下可能不同，通常相差 0.01 像素。
- 不包含 Pele 的浏览器功能，例如 `mount` 和缩放。

以下是 Pele 没有的功能：scene、容错解析、在 Go 中设置主题、自定义图表类型，以及两个默认关闭的流程图布局选项：

- `Options.EnhancedLayout` 会尝试不同的节点顺序以减少边的交叉，并分开重叠的边标签。
- `Options.Orthogonal` 以圆角的直角折线绘制边，图表指定了曲线时除外。

## 参与开发

测试方式以及如何与 Pele 比对输出，请参见 [CONTRIBUTING.md](CONTRIBUTING.md)（英文）。各版本的变更请参见 [CHANGELOG.md](CHANGELOG.md)（英文）。

## 许可证

[MIT](LICENSE)。pele-go 衍生自 Pele，Copyright (c) 2026 kepano。测试数据的来源请参见 [`testdata`](testdata/README.md)。

[图标](docs/images/icon.svg)改编自 [Egon Elbre 的作品](https://github.com/egonelbre/gophers/blob/master/vector/superhero/standing.svg)（CC0）。[Go gopher](https://go.dev/blog/gopher) 由 Renée French 设计，以 [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) 许可。
