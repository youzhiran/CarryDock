package version

import (
	"regexp"
	"strings"
	"sync"
)

var (
	embeddedChangelogMu sync.RWMutex
	embeddedChangelog   string
)

// SetEmbeddedChangelog 注入编译期嵌入的 CHANGELOG.md 内容。
func SetEmbeddedChangelog(md string) {
	embeddedChangelogMu.Lock()
	embeddedChangelog = md
	embeddedChangelogMu.Unlock()
}

// EmbeddedChangelog 返回内置的 CHANGELOG.md 原文。
func EmbeddedChangelog() string {
	embeddedChangelogMu.RLock()
	md := embeddedChangelog
	embeddedChangelogMu.RUnlock()
	return md
}

// ChangelogEntry 表示内置 CHANGELOG.md 中的单条已发布版本记录。
type ChangelogEntry struct {
	Version string
	Date    string
	Body    string
}

type changelogSection struct {
	version string
	date    string
	body    string
}

var (
	changelogSectionRe = regexp.MustCompile(`^##\s+\[([^\]]+)\](?:\s*-\s*(\S+))?\s*$`)
	htmlCommentRe      = regexp.MustCompile(`(?s)<!--.*?-->`)
)

func parseChangelogSections(changelogMD string) []changelogSection {
	normalized := strings.ReplaceAll(changelogMD, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")

	var sections []changelogSection
	var cur *changelogSection
	var buf []string

	flush := func() {
		if cur == nil {
			return
		}
		cur.body = cleanChangelogBody(strings.Join(buf, "\n"))
		sections = append(sections, *cur)
		cur = nil
		buf = nil
	}

	for _, line := range lines {
		if m := changelogSectionRe.FindStringSubmatch(strings.TrimSpace(line)); len(m) >= 2 {
			flush()
			date := ""
			if len(m) >= 3 {
				date = strings.TrimSpace(m[2])
			}
			cur = &changelogSection{
				version: strings.TrimSpace(m[1]),
				date:    date,
			}
			continue
		}
		if cur != nil {
			buf = append(buf, line)
		}
	}
	flush()
	return sections
}

func cleanChangelogBody(raw string) string {
	cleaned := htmlCommentRe.ReplaceAllString(raw, "")
	return strings.TrimSpace(cleaned)
}

func normalizeVerToken(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	return strings.ToLower(v)
}

func semverBase(v string) string {
	norm := normalizeVerToken(v)
	if idx := strings.IndexAny(norm, "+-"); idx >= 0 {
		return norm[:idx]
	}
	return norm
}

// ExtractVersionChangelog 从 Keep-a-Changelog 格式文档中提取指定版本对应的正文与日期。
// 优先精确匹配完整版本（如 0.9.3+108），未命中时回退匹配主版本号（如 0.9.3）。
func ExtractVersionChangelog(changelogMD, targetVer string) (matchedVer, date, body string, ok bool) {
	sections := parseChangelogSections(changelogMD)
	wantExact := normalizeVerToken(targetVer)
	if wantExact == "" {
		return "", "", "", false
	}

	for _, s := range sections {
		if strings.EqualFold(s.version, "Unreleased") || s.body == "" {
			continue
		}
		if normalizeVerToken(s.version) == wantExact {
			return s.version, s.date, s.body, true
		}
	}

	wantBase := semverBase(targetVer)
	if wantBase != "" {
		for _, s := range sections {
			if strings.EqualFold(s.version, "Unreleased") || s.body == "" {
				continue
			}
			if semverBase(s.version) == wantBase {
				return s.version, s.date, s.body, true
			}
		}
	}
	return "", "", "", false
}

// ParseEmbeddedChangelogs 提取内置 CHANGELOG.md 中所有非空已发布版本记录（按文档顺序，跳过 Unreleased）。
func ParseEmbeddedChangelogs(changelogMD string) []ChangelogEntry {
	sections := parseChangelogSections(changelogMD)
	out := make([]ChangelogEntry, 0, len(sections))
	for _, s := range sections {
		if strings.EqualFold(s.version, "Unreleased") || s.body == "" {
			continue
		}
		out = append(out, ChangelogEntry{
			Version: s.version,
			Date:    s.date,
			Body:    s.body,
		})
	}
	return out
}

// ExtractLatestRecordedChangelog 提取内置更新日志中最近一条非空版本记录（优先取有内容的 Unreleased）。
func ExtractLatestRecordedChangelog(changelogMD string) (matchedVer, date, body string, ok bool) {
	sections := parseChangelogSections(changelogMD)
	for _, s := range sections {
		if strings.EqualFold(s.version, "Unreleased") && s.body != "" {
			return s.version, s.date, s.body, true
		}
	}
	for _, s := range sections {
		if !strings.EqualFold(s.version, "Unreleased") && s.body != "" {
			return s.version, s.date, s.body, true
		}
	}
	cleaned := cleanChangelogBody(strings.ReplaceAll(changelogMD, "\r\n", "\n"))
	if cleaned != "" {
		return "", "", cleaned, true
	}
	return "", "", "", false
}
