package app

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type mdBlockKind uint8

const (
	mdHeading mdBlockKind = iota
	mdParagraph
	mdListItem
	mdBlockquote
	mdCodeBlock
	mdRule
	mdTable
)

type mdInlineKind uint8

const (
	mdTextPlain mdInlineKind = iota
	mdTextBold
	mdTextItalic
	mdTextCode
	mdTextStrike
	mdTextLink
)

type mdInline struct {
	kind mdInlineKind
	text string
	url  string
}

type mdBlock struct {
	kind    mdBlockKind
	level   int    // 标题级别 1..6；列表缩进层级 0..4
	ordered bool   // 是否为有序列表项
	marker  string // 列表项序号标签，例如 "1."
	lang    string // 代码块语言标识
	raw     string // 代码块原始文本
	inlines []mdInline
	headers [][]mdInline
	rows    [][][]mdInline
}

var (
	mdHTMLCommentRe   = regexp.MustCompile(`(?s)<!--.*?-->`)
	mdHeadingCapRe    = regexp.MustCompile(`^\s{0,3}(#{1,6})\s+(.+?)\s*$`)
	mdFenceCapRe      = regexp.MustCompile("^\\s{0,3}(```|~~~)\\s*([^\\s`~]*)")
	mdQuoteCapRe      = regexp.MustCompile(`^\s{0,3}>\s?(.*)$`)
	mdUnorderedCapRe  = regexp.MustCompile(`^([ \t]*)[-*+]\s+(.+)$`)
	mdOrderedCapRe    = regexp.MustCompile(`^([ \t]*)(\d+\.)\s+(.+)$`)
	mdTrailingHeading = regexp.MustCompile(`\s+#+\s*$`)
)

func stripHTMLComments(src string) string {
	return mdHTMLCommentRe.ReplaceAllString(src, "")
}

func countIndentLevel(prefix string) int {
	spaces := 0
	for i := 0; i < len(prefix); i++ {
		if prefix[i] == '\t' {
			spaces += 2
		} else {
			spaces++
		}
	}
	level := spaces / 2
	if level > 4 {
		return 4
	}
	return level
}

func parseTableRow(line string) []string {
	trimmed := strings.TrimSpace(line)
	trimmed = strings.TrimPrefix(trimmed, "|")
	trimmed = strings.TrimSuffix(trimmed, "|")
	parts := strings.Split(trimmed, "|")
	out := make([]string, len(parts))
	for i, part := range parts {
		out[i] = strings.TrimSpace(part)
	}
	return out
}

func isMarkdownBlockStart(lines []string, idx int) bool {
	if idx < 0 || idx >= len(lines) {
		return false
	}
	line := lines[idx]
	if strings.TrimSpace(line) == "" {
		return true
	}
	if mdFenceCapRe.MatchString(line) ||
		mdHeadingCapRe.MatchString(line) ||
		mdRuleRe.MatchString(line) ||
		mdQuoteCapRe.MatchString(line) ||
		mdUnorderedCapRe.MatchString(line) ||
		mdOrderedCapRe.MatchString(line) {
		return true
	}
	if idx+1 < len(lines) && strings.Contains(line, "|") && mdTableSepRe.MatchString(lines[idx+1]) {
		return true
	}
	return false
}

// parseMarkdownBlocks 将常见 Markdown 文本解析为轻量块级抽象语法树。
func parseMarkdownBlocks(src string) []mdBlock {
	normalized := strings.ReplaceAll(src, "\r\n", "\n")
	normalized = stripHTMLComments(normalized)
	lines := strings.Split(normalized, "\n")

	var blocks []mdBlock
	for i := 0; i < len(lines); {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			i++
			continue
		}

		// 1. 围栏代码块
		if m := mdFenceCapRe.FindStringSubmatch(line); m != nil {
			fenceChar := m[1][:1]
			lang := strings.TrimSpace(m[2])
			var codeLines []string
			i++
			for i < len(lines) {
				trimmedFence := strings.TrimSpace(lines[i])
				if strings.HasPrefix(trimmedFence, strings.Repeat(fenceChar, 3)) &&
					strings.Trim(trimmedFence, fenceChar) == "" {
					i++
					break
				}
				codeLines = append(codeLines, lines[i])
				i++
			}
			blocks = append(blocks, mdBlock{
				kind: mdCodeBlock,
				lang: lang,
				raw:  strings.Join(codeLines, "\n"),
			})
			continue
		}

		// 2. 标题
		if m := mdHeadingCapRe.FindStringSubmatch(line); m != nil {
			titleText := mdTrailingHeading.ReplaceAllString(m[2], "")
			blocks = append(blocks, mdBlock{
				kind:    mdHeading,
				level:   len(m[1]),
				inlines: parseMarkdownInlines(strings.TrimSpace(titleText)),
			})
			i++
			continue
		}

		// 3. 分割线
		if mdRuleRe.MatchString(line) {
			blocks = append(blocks, mdBlock{kind: mdRule})
			i++
			continue
		}

		// 4. 表格（表头 + 分隔行 + 数据行）
		if i+1 < len(lines) && strings.Contains(line, "|") && mdTableSepRe.MatchString(lines[i+1]) {
			rawHeaders := parseTableRow(line)
			headers := make([][]mdInline, len(rawHeaders))
			for ci, h := range rawHeaders {
				headers[ci] = parseMarkdownInlines(h)
			}
			i += 2
			var rows [][][]mdInline
			for i < len(lines) {
				rowLine := lines[i]
				if strings.TrimSpace(rowLine) == "" || !strings.Contains(rowLine, "|") {
					break
				}
				rawCells := parseTableRow(rowLine)
				row := make([][]mdInline, len(headers))
				for ci := range headers {
					if ci < len(rawCells) {
						row[ci] = parseMarkdownInlines(rawCells[ci])
					}
				}
				rows = append(rows, row)
				i++
			}
			blocks = append(blocks, mdBlock{
				kind:    mdTable,
				headers: headers,
				rows:    rows,
			})
			continue
		}

		// 5. 引用块
		if m := mdQuoteCapRe.FindStringSubmatch(line); m != nil {
			var qLines []string
			for i < len(lines) {
				qm := mdQuoteCapRe.FindStringSubmatch(lines[i])
				if qm == nil {
					break
				}
				qLines = append(qLines, strings.TrimSpace(qm[1]))
				i++
			}
			blocks = append(blocks, mdBlock{
				kind:    mdBlockquote,
				inlines: parseMarkdownInlines(strings.TrimSpace(strings.Join(qLines, "\n"))),
			})
			continue
		}

		// 6. 无序 / 有序列表项
		if m := mdUnorderedCapRe.FindStringSubmatch(line); m != nil {
			indent := countIndentLevel(m[1])
			parts := []string{strings.TrimSpace(m[2])}
			i++
			for i < len(lines) && !isMarkdownBlockStart(lines, i) {
				parts = append(parts, strings.TrimSpace(lines[i]))
				i++
			}
			blocks = append(blocks, mdBlock{
				kind:    mdListItem,
				level:   indent,
				ordered: false,
				inlines: parseMarkdownInlines(strings.Join(parts, " ")),
			})
			continue
		}
		if m := mdOrderedCapRe.FindStringSubmatch(line); m != nil {
			indent := countIndentLevel(m[1])
			marker := m[2]
			parts := []string{strings.TrimSpace(m[3])}
			i++
			for i < len(lines) && !isMarkdownBlockStart(lines, i) {
				parts = append(parts, strings.TrimSpace(lines[i]))
				i++
			}
			blocks = append(blocks, mdBlock{
				kind:    mdListItem,
				level:   indent,
				ordered: true,
				marker:  marker,
				inlines: parseMarkdownInlines(strings.Join(parts, " ")),
			})
			continue
		}

		// 7. 普通段落（合并连续普通文本行）
		var pLines []string
		for i < len(lines) && !isMarkdownBlockStart(lines, i) {
			pLines = append(pLines, strings.TrimSpace(lines[i]))
			i++
		}
		if len(pLines) > 0 {
			blocks = append(blocks, mdBlock{
				kind:    mdParagraph,
				inlines: parseMarkdownInlines(strings.Join(pLines, " ")),
			})
		} else {
			i++
		}
	}
	return blocks
}

func isASCIIWordByte(b byte) bool {
	return (b >= 'a' && b <= 'z') ||
		(b >= 'A' && b <= 'Z') ||
		(b >= '0' && b <= '9') ||
		b == '_'
}

func findUnderscoreClose(s string, start int) int {
	for idx := start; idx < len(s); idx++ {
		if s[idx] == '\n' {
			return -1
		}
		if s[idx] == '_' && s[idx-1] != '\\' {
			if idx > start && s[idx-1] != ' ' && s[idx-1] != '\t' &&
				(idx+1 >= len(s) || !isASCIIWordByte(s[idx+1])) {
				return idx
			}
		}
	}
	return -1
}

// parseMarkdownInlines 解析粗体、斜体、行内代码、删除线与超链接等行内语法。
func parseMarkdownInlines(src string) []mdInline {
	var out []mdInline
	var plain strings.Builder

	flushPlain := func() {
		if plain.Len() == 0 {
			return
		}
		text := plain.String()
		plain.Reset()
		if len(out) > 0 && out[len(out)-1].kind == mdTextPlain {
			out[len(out)-1].text += text
			return
		}
		out = append(out, mdInline{kind: mdTextPlain, text: text})
	}

	for i := 0; i < len(src); {
		// 转义字符
		if src[i] == '\\' && i+1 < len(src) {
			next := src[i+1]
			if strings.ContainsRune("\\`*_{}[]()#+-.!~|", rune(next)) {
				plain.WriteByte(next)
				i += 2
				continue
			}
		}

		// 行内代码 `code`
		if src[i] == '`' {
			if end := strings.IndexByte(src[i+1:], '`'); end > 0 {
				inner := src[i+1 : i+1+end]
				if !strings.ContainsRune(inner, '\n') {
					flushPlain()
					out = append(out, mdInline{kind: mdTextCode, text: inner})
					i += end + 2
					continue
				}
			}
		}

		// 链接 [text](url)
		if src[i] == '[' {
			if closeBracket := strings.IndexByte(src[i+1:], ']'); closeBracket > 0 {
				labelEnd := i + 1 + closeBracket
				label := src[i+1 : labelEnd]
				if !strings.ContainsRune(label, '\n') && labelEnd+1 < len(src) && src[labelEnd+1] == '(' {
					if closeParen := strings.IndexByte(src[labelEnd+2:], ')'); closeParen > 0 {
						rawURL := strings.TrimSpace(src[labelEnd+2 : labelEnd+2+closeParen])
						if !strings.ContainsAny(rawURL, " \t\n") {
							flushPlain()
							out = append(out, mdInline{
								kind: mdTextLink,
								text: label,
								url:  rawURL,
							})
							i = labelEnd + 2 + closeParen + 1
							continue
						}
					}
				}
			}
		}

		// 删除线 ~~text~~
		if strings.HasPrefix(src[i:], "~~") {
			if end := strings.Index(src[i+2:], "~~"); end > 0 {
				inner := src[i+2 : i+2+end]
				if !strings.ContainsRune(inner, '\n') {
					flushPlain()
					out = append(out, mdInline{kind: mdTextStrike, text: inner})
					i += end + 4
					continue
				}
			}
		}

		// 粗体 **text** 或 __text__
		if strings.HasPrefix(src[i:], "**") || strings.HasPrefix(src[i:], "__") {
			delim := src[i : i+2]
			if delim == "**" || i == 0 || !isASCIIWordByte(src[i-1]) {
				if end := strings.Index(src[i+2:], delim); end > 0 {
					inner := src[i+2 : i+2+end]
					after := i + 2 + end + 2
					if !strings.ContainsRune(inner, '\n') && strings.TrimSpace(inner) != "" &&
						(delim == "**" || after >= len(src) || !isASCIIWordByte(src[after])) {
						flushPlain()
						out = append(out, mdInline{kind: mdTextBold, text: inner})
						i = after
						continue
					}
				}
			}
		}

		// 斜体 *text*
		if src[i] == '*' && !strings.HasPrefix(src[i:], "**") {
			if end := strings.IndexByte(src[i+1:], '*'); end > 0 {
				inner := src[i+1 : i+1+end]
				if !strings.ContainsRune(inner, '\n') &&
					inner[0] != ' ' && inner[0] != '\t' &&
					inner[len(inner)-1] != ' ' && inner[len(inner)-1] != '\t' {
					flushPlain()
					out = append(out, mdInline{kind: mdTextItalic, text: inner})
					i += end + 2
					continue
				}
			}
		}

		// 斜体 _text_（仅在非词内边界触发，保留 local_cfg / auto_detect 等标识符）
		if src[i] == '_' && !strings.HasPrefix(src[i:], "__") && (i == 0 || !isASCIIWordByte(src[i-1])) {
			if end := findUnderscoreClose(src, i+1); end > i+1 {
				inner := src[i+1 : end]
				if inner[0] != ' ' && inner[0] != '\t' {
					flushPlain()
					out = append(out, mdInline{kind: mdTextItalic, text: inner})
					i = end + 1
					continue
				}
			}
		}

		plain.WriteByte(src[i])
		i++
	}

	flushPlain()
	return out
}

func isClickableURL(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://")
}

func (a *App) cachedMarkdownBlocks(src string) []mdBlock {
	if a.mdCache != nil {
		if blocks, ok := a.mdCache[src]; ok {
			return blocks
		}
	}
	blocks := parseMarkdownBlocks(src)
	if a.mdCache == nil || len(a.mdCache) >= 64 {
		a.mdCache = make(map[string][]mdBlock, 16)
	}
	a.mdCache[src] = blocks
	return blocks
}

func (a *App) renderMarkdownLite(key, src string) {
	p := palette()
	blocks := a.cachedMarkdownBlocks(src)

	ui.Column().Key(key).Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
		for bi, blk := range blocks {
			bKey := fmt.Sprintf("%s-b%d", key, bi)
			switch blk.kind {
			case mdHeading:
				var fontSize float32
				switch blk.level {
				case 1:
					fontSize = 17
				case 2:
					fontSize = 15.5
				case 3:
					fontSize = 14
				default:
					fontSize = 13.5
				}
				topPad := float32(0)
				if bi > 0 {
					topPad = 4
				}
				col := ui.Column().Key(bKey).Style(style.Width(style.Fill), style.Padding(topPad, 0, 2, 0), style.Gap(4))
				col.Children(func() {
					renderMarkdownInlineText(bKey+"-txt", blk.inlines, fontSize, true, style.Palette.Text)
					if blk.level <= 2 {
						ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(p.cardBorder))
					}
				})

			case mdParagraph:
				renderMarkdownInlineText(bKey, blk.inlines, 13, false, style.Palette.Text)

			case mdListItem:
				leftPad := float32(blk.level) * 16
				marker := "•"
				if blk.ordered {
					marker = blk.marker
				} else {
					switch blk.level % 3 {
					case 1:
						marker = "◦"
					case 2:
						marker = "▪"
					}
				}
				ui.Row().Key(bKey).Style(style.Width(style.Fill), style.Padding(0, 0, 0, leftPad), style.Gap(7), style.Align(style.Start)).Children(func() {
					ui.Text(marker).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
					renderMarkdownInlineText(bKey+"-txt", blk.inlines, 13, false, style.Palette.Text).Style(style.Grow(1), style.MinWidth(0))
				})

			case mdBlockquote:
				ui.Row().Key(bKey).Style(style.Width(style.Fill), style.Padding(6, 10), style.Radius(4), style.Background(style.Palette.
					Text.Alpha(0.03)), style.BorderColor(style.Palette.
					Accent.Alpha(0.55)), style.BorderWidth(0, 0, 0, 3)).Children(func() {
					renderMarkdownInlineText(bKey+"-txt", blk.inlines, 13, false, style.Palette.TextMuted).Style(style.Grow(1), style.MinWidth(0))
				})

			case mdCodeBlock:
				ui.Column().Key(bKey).Style(style.Width(style.Fill), style.Padding(8, 10), style.Gap(4), style.Radius(6), style.Background(style.Palette.
					Text.Alpha(0.05)), style.BorderWidth(1), style.BorderColor(p.cardBorder)).Children(func() {
					if blk.lang != "" {
						ui.Text(blk.lang).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
					}
					ui.Text(blk.raw).Style(style.Font("Consolas, Cascadia Mono, monospace"), style.FontSize(12), style.TextColor(style.Palette.
						Text), style.Width(style.Fill)).Selectable()
				})

			case mdRule:
				ui.Box().Key(bKey).Style(style.Height(1), style.Width(style.Fill), style.Background(p.cardBorder))

			case mdTable:
				ui.Column().Key(bKey).Style(style.Width(style.Fill), style.Radius(6), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Overflow(style.Clip)).Children(func() {
					ui.Row().Style(style.Width(style.Fill), style.Padding(6, 10), style.Gap(8), style.Background(style.Palette.Text.Alpha(0.05))).Children(func() {
						for ci, cell := range blk.headers {
							renderMarkdownInlineText(fmt.Sprintf("%s-h%d", bKey, ci), cell, 12.5, true, style.Palette.Text).
								Style(style.Grow(1), style.MinWidth(0))
						}
					})
					for ri, row := range blk.rows {
						ui.Row().Style(style.Width(style.Fill), style.Padding(6, 10), style.Gap(8), style.BorderColor(p.cardBorder), style.BorderWidth(1, 0, 0, 0)).Children(func() {
							for ci, cell := range row {
								renderMarkdownInlineText(fmt.Sprintf("%s-r%d-c%d", bKey, ri, ci), cell, 12.5, false, style.Palette.Text).
									Style(style.Grow(1), style.MinWidth(0))
							}
						})
					}
				})
			}
		}
	})
}

func inlineToSpan(tok mdInline, fontSize float32) ui.Span {
	switch tok.kind {
	case mdTextBold:
		return ui.Span{Text: tok.text, Style: style.FontWeight(600)}
	case mdTextItalic:
		return ui.Span{Text: tok.text, Style: style.Italic(true)}
	case mdTextStrike:
		return ui.Span{Text: tok.text, Style: style.Strikethrough(true)}
	case mdTextCode:
		codeSize := fontSize - 0.5
		if codeSize < 11 {
			codeSize = 11
		}
		return ui.Span{
			Text: tok.text,
			Style: style.Of(style.Font("Consolas, Cascadia Mono, monospace"), style.FontSize(codeSize), style.Background(style.Palette.
				Text.Alpha(0.08)), style.Radius(4), style.Padding(1, 4)),
		}
	default:
		return ui.Span{Text: tok.text}
	}
}

func renderMarkdownInlineText(key string, tokens []mdInline, fontSize float32, defaultBold bool, textColor style.Color) ui.Element {
	boldAttr := style.Attr{}
	if defaultBold {
		boldAttr = style.FontWeight(style.Bold)
	}
	if len(tokens) == 0 {
		return ui.Text("").Key(key).Style(style.FontSize(fontSize), style.TextColor(textColor), style.Width(style.Fill), boldAttr)
	}

	hasClickableLink := false
	for _, tok := range tokens {
		if tok.kind == mdTextLink && isClickableURL(tok.url) {
			hasClickableLink = true
			break
		}
	}

	if !hasClickableLink {
		spans := make([]ui.Span, 0, len(tokens))
		for _, tok := range tokens {
			if tok.kind == mdTextLink {
				spans = append(spans, ui.Span{Text: tok.text, Style: style.Underline(true)})
				continue
			}
			spans = append(spans, inlineToSpan(tok, fontSize))
		}
		return ui.Spans(spans).Key(key).Style(style.FontSize(fontSize), style.TextColor(textColor), style.Width(style.Fill), boldAttr).Selectable()
	}

	return ui.RichText(func() {
		var run []ui.Span
		flushRun := func() {
			if len(run) == 0 {
				return
			}
			ui.Spans(run)
			run = nil
		}
		for _, tok := range tokens {
			if tok.kind == mdTextLink && isClickableURL(tok.url) {
				flushRun()
				ui.Link(tok.text, tok.url)
				continue
			}
			if tok.kind == mdTextLink {
				run = append(run, ui.Span{Text: tok.text, Style: style.Underline(true)})
				continue
			}
			run = append(run, inlineToSpan(tok, fontSize))
		}
		flushRun()
	}).Key(key).Style(style.FontSize(fontSize), style.TextColor(textColor), style.Width(style.Fill), boldAttr).Selectable()
}
