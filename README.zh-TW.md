<div align="center">

<img src="docs/images/icon.svg" width="128" height="128" alt="">

# pele-go

[English](README.md) | [繁體中文](README.zh-TW.md) | [简体中文](README.zh-CN.md)

[![Go Reference](https://pkg.go.dev/badge/github.com/elvis972602/pele-go.svg)](https://pkg.go.dev/github.com/elvis972602/pele-go)

</div>

pele-go 是純 Go 的 [Mermaid](https://mermaid.js.org) 圖表繪製套件，輸出 SVG。不需要瀏覽器、JavaScript 執行環境或第三方模組。可以在[線上試用頁](https://elvis972602.github.io/pele-go/)直接試用，所有計算都在瀏覽器中執行。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/overview-dark.svg">
  <img src="docs/images/overview-light.svg" alt="流程圖：Mermaid 文字解析成模型，再繪製成網頁用的 SVG，或 canvas 與 GUI 用的 scene。">
</picture>

本專案是 kepano 的 [Pele](https://github.com/obsidianmd/pele) 1.13.0 的非官方移植，與 Pele、Obsidian、Mermaid 沒有隸屬關係。圖表採用 Pele 的佈局和視覺風格，和 Mermaid.js 不同。

v1 之前 API 可能變動。

本文件譯自[英文版](README.md)，內容如有出入，以英文版為準。

## 安裝

```sh
go get github.com/elvis972602/pele-go
```

需要 Go 1.26 以上。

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

匯入 `all` 會註冊所有圖表類型。只需要部分類型時，可以個別註冊：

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

`Register` 修改的是整個程式共用的預設 registry。需要獨立的一組類型時，可以建立自己的 registry，再透過選項傳入。套件 `diagrams` 會列出內建類型，但不會註冊：

```go
registry := pele.NewRegistry(diagrams.All()...)
result, err := pele.Render(src, pele.Options{Registry: registry})
```

`Render` 可以傳入 [`Options`](https://pkg.go.dev/github.com/elvis972602/pele-go/core#Options)，設定可用寬度、字型、圖示和各種上限。同一張圖要繪製多次時，先呼叫 `Parse`，再把結果傳給 `RenderParsed`。

在命令列轉換檔案：

```sh
go run github.com/elvis972602/pele-go/examples/svg@latest diagram.mmd > diagram.svg
```

## 圖表類型

<table>
  <tr>
    <td width="50%" align="center">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/sequence-dark.svg">
        <img src="docs/images/sequence-light.svg" alt="循序圖">
      </picture>
    </td>
    <td width="50%" align="center">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/class-dark.svg">
        <img src="docs/images/class-light.svg" alt="類別圖">
      </picture>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/gantt-dark.svg">
        <img src="docs/images/gantt-light.svg" alt="甘特圖">
      </picture>
    </td>
    <td width="50%" align="center">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/mindmap-dark.svg">
        <img src="docs/images/mindmap-light.svg" alt="心智圖">
      </picture>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/git-dark.svg">
        <img src="docs/images/git-light.svg" alt="Git 圖">
      </picture>
    </td>
    <td width="50%" align="center">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="docs/images/xychart-dark.svg">
        <img src="docs/images/xychart-light.svg" alt="XY 圖表">
      </picture>
    </td>
  </tr>
</table>

原始檔在 [`examples/diagrams`](examples/diagrams)。

支援 Pele 的全部 33 種圖表，包括流程圖、循序圖、類別圖、狀態圖、ER 圖、甘特圖、圓餅圖、心智圖和 Git 圖。關鍵字和對應的套件請見[英文版的列表](README.md#diagram-types)。

## 主題

顏色和字型都是 CSS 變數，可以設在 SVG 或它外層的任何元素上：

```css
.pele {
  --pele-bg: #fffcf0;
  --pele-fg: #100f0f;
  --pele-surface: #f2f0e5;
  --pele-border: #cecdc3;
  --pele-font: sans-serif;
}
```

SVG 當成圖片使用時，不會繼承網頁的變數，這時可以在 Go 裡設定顏色。同時設定兩個主題時，圖片會跟隨網頁的淺色或深色模式：

```go
result, err := pele.Render(src, pele.Options{
	Theme:     &pele.Theme{Background: "#fffcf0", Foreground: "#100f0f"},
	DarkTheme: pele.DarkTheme(),
})
```

軟體不支援 CSS 變數時，請把 `Options.Colors` 設為 `pele.ColorValues`。所有變數和選項請見 [Theming](docs/theming.md)（英文）。

佈局之前會先測量文字寬度，預設使用 Arial 的字元寬度。使用其他字型時，請設定 `Options.FontFamily` 和 `Options.Measurer`。獨立的模組 [`fontmeasure`](fontmeasure) 可以測量 TrueType 和 OpenType 字型。

## Scene

`RenderScene` 回傳圖表的形狀、路徑和文字，而不是 SVG，並提供點擊測試，適合在 canvas 或原生視窗中繪圖的程式。請見 [Scenes](docs/scene.md)（英文）和 [`examples/scene`](examples/scene)。

## 編輯器

`ParseTolerant` 和 `RenderPreview` 能從許多語法錯誤中復原，並回報原始碼範圍和建議的修正。請見 [Editor support](docs/editors.md)（英文）。

## 擴充

程式可以替換或包裝內建的圖表類型，也可以加入新的類型。以下範例設定所有流程圖的字型大小：

```go
d := *flowchart.Diagram
d.Render = func(model any, in pele.RenderInput) (pele.Rendered, error) {
	in.Options.FontSize = 32
	return flowchart.Diagram.Render(model, in)
}
pele.Register(&d)
```

新增圖表類型的範例請見[套件文件](https://pkg.go.dev/github.com/elvis972602/pele-go)。

## 安全性

圖表中的文字會經過跳脫，連結、圖片和樣式會經過過濾。除非在 `Options` 另外設定，連結只允許 `http`、`https`、`mailto` 和 `tel`，圖片只允許 `http` 和 `https`。原始碼和 SVG 的長度，以及流程圖和 agentflow 圖的邊數，也都有上限。

以下由呼叫端負責：

- `Options.Icons` 和 `Options.Math` 回傳的標記會直接插入，不經過過濾。
- 錯誤訊息可能包含圖表內容，插入 HTML 之前必須跳脫。
- `Internal` 為 true 的連結是筆記名稱，不是過濾後的網址。

## 與 Pele 的差異

`testdata` 的 522 個範例和隨機修改的輸入，都經過測試，SVG 與 Pele 1.13.0 相同。已知的差異：

- JSON 格式錯誤的訊息文字不同。
- 不符合 `dateFormat` 的日期只接受常見格式。Pele 會交給 JavaScript 的 `Date` 處理。
- 轉換國際化網域名稱時，沒有使用完整的 IDNA 對照表。
- 在 Go 會合併乘加運算（FMA）的平台上，例如 arm64，捨入結果在極少數情況下可能不同，通常相差 0.01 像素。
- 不包含 Pele 的瀏覽器功能，例如 `mount` 和縮放。

以下是 Pele 沒有的功能：scene、容錯解析、在 Go 裡設定主題、自訂圖表類型，以及兩個預設關閉的流程圖佈局選項：

- `Options.EnhancedLayout` 會嘗試不同的節點順序以減少邊的交叉，並分開重疊的邊標籤。
- `Options.Orthogonal` 以圓角的直角折線繪製邊，圖表有指定曲線時除外。

## 參與開發

測試方式和如何與 Pele 比對輸出，請見 [CONTRIBUTING.md](CONTRIBUTING.md)（英文）。各版本的變更請見 [CHANGELOG.md](CHANGELOG.md)（英文）。

## 授權

[MIT](LICENSE)。pele-go 衍生自 Pele，Copyright (c) 2026 kepano。測試資料的來源請見 [`testdata`](testdata/README.md)。

[圖示](docs/images/icon.svg)改作自 [Egon Elbre 的作品](https://github.com/egonelbre/gophers/blob/master/vector/superhero/standing.svg)（CC0）。[Go gopher](https://go.dev/blog/gopher) 由 Renée French 設計，以 [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) 授權。
