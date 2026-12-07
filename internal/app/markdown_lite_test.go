package app

import (
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestParseMarkdownBlocksAndInlines(t *testing.T) {
	src := strings.Join([]string{
		"<!-- hidden comment -->",
		"## [0.9.4+109] - 2026-12-02",
		"",
		"### 新增",
		"- **类磁贴启动器**：支持 `local_cfg` 与 `auto_detect` 检查",
		"  - 二级列表项：保留 _斜体_ 与 snake_case_ident",
		"1. 第一步：查看 [GitHub](https://github.com/youzhiran/CarryDock)",
		"",
		"> 提示：支持 ~~旧语法~~ 与 *重点*",
		"",
		"---",
		"",
		"```go",
		`fmt.Println("hi")`,
		"```",
		"",
		"| 选项 | 说明 |",
		"| --- | --- |",
		"| Fast | **快速** |",
	}, "\n")

	blocks := parseMarkdownBlocks(src)
	if len(blocks) < 8 {
		t.Fatalf("expected at least 8 parsed blocks, got %d: %+v", len(blocks), blocks)
	}
	if blocks[0].kind != mdHeading || blocks[0].level != 2 {
		t.Fatalf("expected first block to be H2 heading (HTML comment stripped), got %+v", blocks[0])
	}
	if blocks[1].kind != mdHeading || blocks[1].level != 3 {
		t.Fatalf("expected second block to be H3 heading, got %+v", blocks[1])
	}
	if blocks[2].kind != mdListItem || blocks[2].ordered || blocks[2].level != 0 {
		t.Fatalf("expected top-level bullet list item, got %+v", blocks[2])
	}
	if blocks[3].kind != mdListItem || blocks[3].ordered || blocks[3].level != 1 {
		t.Fatalf("expected nested bullet list item level 1, got %+v", blocks[3])
	}
	if blocks[4].kind != mdListItem || !blocks[4].ordered || blocks[4].marker != "1." {
		t.Fatalf("expected ordered list item '1.', got %+v", blocks[4])
	}
	if blocks[5].kind != mdBlockquote {
		t.Fatalf("expected blockquote block, got %+v", blocks[5])
	}
	if blocks[6].kind != mdRule {
		t.Fatalf("expected horizontal rule block, got %+v", blocks[6])
	}
	if blocks[7].kind != mdCodeBlock || blocks[7].lang != "go" || blocks[7].raw != `fmt.Println("hi")` {
		t.Fatalf("expected go code block, got %+v", blocks[7])
	}
	if blocks[8].kind != mdTable || len(blocks[8].headers) != 2 || len(blocks[8].rows) != 1 {
		t.Fatalf("expected 2-column table with 1 body row, got %+v", blocks[8])
	}

	// 验证 snake_case_ident 不会被斜体下划线拆坏，而独立 _斜体_ 正常识别
	inlines := blocks[3].inlines
	var hasItalic, hasSnakePlain bool
	for _, tok := range inlines {
		if tok.kind == mdTextItalic && tok.text == "斜体" {
			hasItalic = true
		}
		if tok.kind == mdTextPlain && strings.Contains(tok.text, "snake_case_ident") {
			hasSnakePlain = true
		}
	}
	if !hasItalic || !hasSnakePlain {
		t.Fatalf("expected _斜体_ italic and intact snake_case_ident, got %+v", inlines)
	}

	// 验证链接解析
	var foundLink bool
	for _, tok := range blocks[4].inlines {
		if tok.kind == mdTextLink && tok.text == "GitHub" && tok.url == "https://github.com/youzhiran/CarryDock" {
			foundLink = true
		}
	}
	if !foundLink {
		t.Fatalf("expected parsed link token in ordered list item, got %+v", blocks[4].inlines)
	}
}

func TestRenderMarkdownLiteWithUITester(t *testing.T) {
	a := newTestApp(t)
	md := strings.Join([]string{
		"### 最新版特性",
		"- 支持 **Markdown 渲染** 与 `auto_detect`",
		"  - 嵌套子项：访问 [发布页](https://example.com/releases)",
		"",
		"> 轻量渲染器提示",
		"",
		"```sh",
		"echo ok",
		"```",
		"",
		"| 模块 | 状态 |",
		"| --- | --- |",
		"| UI | 正常 |",
	}, "\n")

	tt := ui.NewTester(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12)).Children(func() {
			a.renderChangelogBody("test-cl", md)
		})
	}, 720, 560)

	if !tt.HasText("最新版特性") || !tt.HasText("Markdown 渲染") || !tt.HasText("auto_detect") || !tt.HasText("发布页") || !tt.HasText("echo ok") || !tt.HasText("轻量渲染器提示") {
		t.Fatalf("expected rendered markdown texts, got %q", tt.Texts())
	}
	if tt.HasText("### 最新版特性") || tt.HasText("**Markdown 渲染**") {
		t.Fatalf("expected raw markdown syntax stripped, got %q", tt.Texts())
	}
}
