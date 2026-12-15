package version

import (
	"testing"
	"time"
)

func TestResolveBuildTime(t *testing.T) {
	vcsT := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	exeT := time.Date(2026, 11, 20, 18, 30, 45, 0, time.Local)

	// 1. 编译期注入了合法构建时间时直接返回注入值
	if got := resolveBuildTime("2026-11-20 17:45:27", nil, nil); got != "2026-11-20 17:45:27" {
		t.Fatalf("injected build time mismatch: got %q", got)
	}

	// 2. 默认 "dev" 且工作区干净时回退到 VCS 提交时间
	gotClean := resolveBuildTime("dev",
		func() (time.Time, bool, bool) { return vcsT, false, true },
		func() (time.Time, bool) { return exeT, true },
	)
	wantClean := vcsT.In(time.Local).Format(buildTimeLayout)
	if gotClean != wantClean {
		t.Fatalf("clean VCS fallback mismatch: got %q, want %q", gotClean, wantClean)
	}

	// 3. 空值且工作区存在未提交修改时优先使用可执行文件修改时间
	gotDirty := resolveBuildTime("",
		func() (time.Time, bool, bool) { return vcsT, true, true },
		func() (time.Time, bool) { return exeT, true },
	)
	wantDirty := exeT.In(time.Local).Format(buildTimeLayout)
	if gotDirty != wantDirty {
		t.Fatalf("dirty workspace exe fallback mismatch: got %q, want %q", gotDirty, wantDirty)
	}

	// 4. 脏工作区但无法读取 exe 时间时仍回退 VCS 时间
	gotVCSBackup := resolveBuildTime("DEV",
		func() (time.Time, bool, bool) { return vcsT, true, true },
		func() (time.Time, bool) { return time.Time{}, false },
	)
	if gotVCSBackup != wantClean {
		t.Fatalf("VCS secondary fallback mismatch: got %q, want %q", gotVCSBackup, wantClean)
	}

	// 5. 全部不可用时兜底返回 "dev"
	gotNone := resolveBuildTime("dev",
		func() (time.Time, bool, bool) { return time.Time{}, false, false },
		func() (time.Time, bool) { return time.Time{}, false },
	)
	if gotNone != "dev" {
		t.Fatalf("final fallback mismatch: got %q, want %q", gotNone, "dev")
	}
}

func TestChangelogExtraction(t *testing.T) {
	sample := `# Changelog

## [Unreleased]

<!--
### 新增
- placeholder
-->

## [0.9.3+108] - 2026-11-25

### 新增
- **功能 A**

## [0.9.2+107] - 2026-11-23

- 功能 B
`

	// 1. 精确匹配并忽略 HTML 注释
	ver, date, body, ok := ExtractVersionChangelog(sample, "v0.9.3+108")
	if !ok || ver != "0.9.3+108" || date != "2026-11-25" || body != "### 新增\n- **功能 A**" {
		t.Fatalf("exact match failed: ok=%v ver=%q date=%q body=%q", ok, ver, date, body)
	}

	// 2. SemVer 主版本号回退匹配
	ver, date, body, ok = ExtractVersionChangelog(sample, "0.9.2+999")
	if !ok || ver != "0.9.2+107" || date != "2026-11-23" || body != "- 功能 B" {
		t.Fatalf("semver fallback failed: ok=%v ver=%q date=%q body=%q", ok, ver, date, body)
	}

	// 3. 未收录版本返回 false，同时 ExtractLatestRecordedChangelog 跳过空 Unreleased 返回最近版本
	if _, _, _, ok := ExtractVersionChangelog(sample, "0.9.4+109"); ok {
		t.Fatalf("expected missing version to return ok=false")
	}
	latestVer, latestDate, latestBody, ok := ExtractLatestRecordedChangelog(sample)
	if !ok || latestVer != "0.9.3+108" || latestDate != "2026-11-25" || latestBody == "" {
		t.Fatalf("ExtractLatestRecordedChangelog mismatch: ok=%v ver=%q date=%q body=%q", ok, latestVer, latestDate, latestBody)
	}

	// 4. 非空 Unreleased 优先返回
	withUnreleased := "## [Unreleased]\n\n- 开发中特性\n\n" + sample[len("# Changelog\n\n"):]
	uVer, _, uBody, ok := ExtractLatestRecordedChangelog(withUnreleased)
	if !ok || uVer != "Unreleased" || uBody != "- 开发中特性" {
		t.Fatalf("expected non-empty Unreleased first, got ok=%v ver=%q body=%q", ok, uVer, uBody)
	}

	// 5. ParseEmbeddedChangelogs 按顺序返回全部非空已发布版本（跳过 Unreleased）
	all := ParseEmbeddedChangelogs(withUnreleased)
	if len(all) != 2 {
		t.Fatalf("expected 2 published changelog entries, got %d: %+v", len(all), all)
	}
	if all[0].Version != "0.9.3+108" || all[0].Date != "2026-11-25" || all[1].Version != "0.9.2+107" || all[1].Date != "2026-11-23" {
		t.Fatalf("unexpected ParseEmbeddedChangelogs result: %+v", all)
	}
}
