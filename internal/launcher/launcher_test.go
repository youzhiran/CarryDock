package launcher

import (
	"encoding/json"
	"os"
	"testing"

	"carrydock/internal/model"
)

func testManagedList() []model.Software {
	return []model.Software{
		{ID: "sw-1", Name: "Alpha", ExecutablePath: `C:\Apps\Alpha\alpha.exe`, Status: model.StatusManaged},
		{ID: "sw-2", Name: "Beta", ExecutablePath: `C:\Apps\Beta\beta.exe`, Status: model.StatusManaged},
		{ID: "sw-3", Name: "Gamma", ExecutablePath: `C:\Apps\Gamma\gamma.exe`, Status: model.StatusManaged},
		{ID: "sw-4", Name: "Delta", ExecutablePath: `C:\Apps\Delta\delta.exe`, Status: model.StatusManaged},
	}
}

func assertNoOverlap(t *testing.T, tiles []TileConfig, cols int) {
	t.Helper()
	rows := GroupGridRows(tiles)
	grid := make([][]string, rows)
	for r := range grid {
		grid[r] = make([]string, cols)
	}
	for _, tl := range tiles {
		w, h := TileSpan(tl.Size)
		if tl.X < 0 || tl.Y < 0 || tl.X+w > cols {
			t.Fatalf("tile %s out of bounds: x=%d y=%d w=%d h=%d cols=%d", tl.EffectiveID(), tl.X, tl.Y, w, h, cols)
		}
		for dy := 0; dy < h; dy++ {
			for dx := 0; dx < w; dx++ {
				if prev := grid[tl.Y+dy][tl.X+dx]; prev != "" {
					t.Fatalf("overlap at (%d,%d) between %s and %s", tl.X+dx, tl.Y+dy, prev, tl.EffectiveID())
				}
				grid[tl.Y+dy][tl.X+dx] = tl.EffectiveID()
			}
		}
	}
}

func TestTileSizesAndPixelRects(t *testing.T) {
	cases := []struct {
		size   TileSize
		cw, rh int
		pw, ph float32
	}{
		{TileSizeSmall, 1, 1, 48, 48},
		{TileSizeMedium, 2, 2, 100, 100},
		{TileSizeWide, 4, 2, 204, 100},
		{TileSizeLarge, 4, 4, 204, 204},
	}
	for _, tc := range cases {
		cw, rh := TileSpan(tc.size)
		if cw != tc.cw || rh != tc.rh {
			t.Fatalf("TileSpan(%s) = (%d,%d), want (%d,%d)", tc.size, cw, rh, tc.cw, tc.rh)
		}
		_, _, pw, ph := TilePixelRect(0, 0, cw, rh, TileUnit, TileGap)
		if pw != tc.pw || ph != tc.ph {
			t.Fatalf("TilePixelRect(%s) = (%.0f,%.0f), want (%.0f,%.0f)", tc.size, pw, ph, tc.pw, tc.ph)
		}
	}
}

func TestServiceLoadSaveRoundTripAndLegacyMigration(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir)

	empty, err := svc.Load()
	if err != nil {
		t.Fatalf("Load missing file failed: %v", err)
	}
	if empty.Version != layoutVersion || empty.GridCols != DefaultGridCols || len(empty.Groups) != 0 {
		t.Fatalf("unexpected empty layout: %+v", empty)
	}

	// 写入旧版格式 JSON 验证迁移
	legacyRaw := `{
  "version": 1,
  "groups": [
    {
      "id": "grp-tools",
      "name": "常用工具",
      "tiles": [
        {"softwareId": "sw-1", "size": "large", "color": "#0078d7", "customLabel": "终端"},
        {"softwareId": "sw-2", "size": "small", "color": "accent"}
      ]
    }
  ],
  "hiddenIds": ["sw-4"]
}`
	if err := os.WriteFile(svc.FilePath(), []byte(legacyRaw), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := svc.Load()
	if err != nil {
		t.Fatalf("Load legacy failed: %v", err)
	}
	rec := Reconcile(loaded, testManagedList())
	if rec.Groups[0].Title != "常用工具" {
		t.Fatalf("expected migrated Title='常用工具', got %q", rec.Groups[0].Title)
	}
	if rec.Groups[0].Tiles[0].Name != "终端" || rec.Groups[0].Tiles[0].BgColor != "#0078d7" || rec.Groups[0].Tiles[0].Size != TileSizeLarge {
		t.Fatalf("unexpected migrated tile[0]: %+v", rec.Groups[0].Tiles[0])
	}
	if rec.Groups[0].Tiles[0].Target != "alpha.exe" || !rec.Groups[0].Tiles[0].HasPos {
		t.Fatalf("expected Target and HasPos set after Reconcile: %+v", rec.Groups[0].Tiles[0])
	}
	assertNoOverlap(t, rec.Groups[0].Tiles, DefaultGridCols)

	// 保存后再读取，验证 JSON schema 字段纯净
	if err := svc.Save(rec); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	rawSaved, err := os.ReadFile(svc.FilePath())
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(rawSaved, &decoded); err != nil {
		t.Fatal(err)
	}
	groups := decoded["groups"].([]any)
	g0 := groups[0].(map[string]any)
	if _, hasLegacy := g0["name"]; hasLegacy {
		t.Fatalf("expected legacy 'name' key stripped from saved JSON")
	}
	if g0["title"] != "常用工具" {
		t.Fatalf("expected 'title' in saved JSON, got %v", g0["title"])
	}
}

func TestPreviewMoveAndAutoReflow(t *testing.T) {
	managed := testManagedList()
	l := Reconcile(Layout{GridCols: 6}, managed)
	// 初始 4 个 medium(2x2) 在 6 列中排布为:
	// sw-1:(0,0), sw-2:(2,0), sw-3:(4,0), sw-4:(0,2)
	assertNoOverlap(t, l.Groups[0].Tiles, 6)

	// 将 sw-4 拖拽到 (2, 0) 占用 sw-2 的位置 -> sw-2 应平滑避让且无重叠
	preview, px, py := PreviewMoveTile(l, "tile_sw-4", DefaultGroupID, 2, 0, 6)
	if px != 2 || py != 0 {
		t.Fatalf("expected pinned placeholder at (2,0), got (%d,%d)", px, py)
	}
	assertNoOverlap(t, preview.Groups[0].Tiles, 6)

	t4 := FindTile(preview, "sw-4")
	if t4 == nil || t4.X != 2 || t4.Y != 0 {
		t.Fatalf("expected sw-4 placed at (2,0), got %+v", t4)
	}

	// 将 sw-1 放大为 large(4x4) 并验证自动避让重排无重叠
	l = MoveTileToCoords(l, "tile_sw-4", DefaultGroupID, 2, 0, 6)
	l = SetTileSize(l, "tile_sw-1", TileSizeLarge, 6)
	assertNoOverlap(t, l.Groups[0].Tiles, 6)
	t1 := FindTile(l, "sw-1")
	if t1 == nil || t1.Size != TileSizeLarge {
		t.Fatalf("expected sw-1 large, got %+v", t1)
	}
}

func TestFolderMergeUnpackAndSearch(t *testing.T) {
	managed := testManagedList()
	l := Reconcile(Layout{GridCols: 6}, managed)

	// 合并 sw-2 到 sw-1 形成文件夹
	l = MergeIntoFolder(l, "tile_sw-2", "tile_sw-1", 6)
	assertNoOverlap(t, l.Groups[0].Tiles, 6)
	if len(l.Groups[0].Tiles) != 3 {
		t.Fatalf("expected 3 top-level tiles after merging 2 of 4, got %d", len(l.Groups[0].Tiles))
	}
	var folder TileConfig
	for _, tl := range l.Groups[0].Tiles {
		if tl.IsFolder() {
			folder = tl
			break
		}
	}
	if !folder.IsFolder() || len(folder.Children) != 2 {
		t.Fatalf("expected folder with 2 children, got %+v", folder)
	}
	if CountVisibleTiles(l) != 4 {
		t.Fatalf("expected total visible apps = 4 including folder children, got %d", CountVisibleTiles(l))
	}

	// 关键词搜索能够匹配文件夹内的应用
	byID := map[string]model.Software{}
	for _, sw := range managed {
		byID[sw.ID] = sw
	}
	matches := FilterTiles(l, byID, "beta", nil)
	if len(matches) != 1 || matches[0].SoftwareID != "sw-2" {
		t.Fatalf("expected FilterTiles to find sw-2 inside folder, got %+v", matches)
	}

	// 移出其中一个子项后，文件夹仅剩 1 项应自动解包还原
	l = UnpackTileFromFolder(l, folder.ID, "sw-2", 6)
	assertNoOverlap(t, l.Groups[0].Tiles, 6)
	if len(l.Groups[0].Tiles) != 4 {
		t.Fatalf("expected folder auto-unwrapped back to 4 tiles, got %d", len(l.Groups[0].Tiles))
	}
	for _, tl := range l.Groups[0].Tiles {
		if tl.IsFolder() {
			t.Fatalf("did not expect folder remaining with 1 child: %+v", tl)
		}
	}
}

func TestGroupReorderAndDeleteMigration(t *testing.T) {
	managed := testManagedList()
	l := Reconcile(Layout{GridCols: 6}, managed)
	l, g2 := CreateGroup(l, "工具")
	l, g3 := CreateGroup(l, "开发")
	l = MoveTileToGroup(l, "sw-2", g2.ID, 6)
	l = MoveTileToGroup(l, "sw-3", g3.ID, 6)

	// 拖拽分组排序：将 g3 拖到 DefaultGroupID 前面
	l = ReorderGroupBefore(l, g3.ID, DefaultGroupID)
	if l.Groups[0].ID != g3.ID {
		t.Fatalf("expected g3 first after ReorderGroupBefore, got %+v", l.Groups)
	}

	// 删除 g2 时磁贴迁移到默认分组并自动避让无重叠
	l = DeleteGroup(l, g2.ID, 6)
	if len(l.Groups) != 2 || CountVisibleTiles(l) != 4 {
		t.Fatalf("expected 2 groups and 4 preserved tiles, got groups=%d visible=%d", len(l.Groups), CountVisibleTiles(l))
	}
	for _, g := range l.Groups {
		assertNoOverlap(t, g.Tiles, 6)
	}
}

func TestPresetTilesPinUnpinReconcileAndSearch(t *testing.T) {
	managed := testManagedList()
	managed[0].LaunchPresets = []model.LaunchPreset{
		{ID: "p-dev", Name: "开发模式", Args: "--dev --port 8080", ExecutablePath: `C:\Apps\Alpha\alpha-dev.exe`},
		{ID: "p-safe", Name: "安全模式", Args: "--safe"},
	}

	l := Reconcile(Layout{GridCols: 6}, managed)
	l = PinPresetTile(l, "sw-1", "p-dev", DefaultGroupID, 6)
	l = PinPresetTile(l, "sw-1", "p-safe", DefaultGroupID, 6)
	// 重复固定应为幂等
	l = PinPresetTile(l, "sw-1", "p-dev", DefaultGroupID, 6)

	if !IsPresetPinned(l, "sw-1", "p-dev") || !IsPresetPinned(l, "sw-1", "p-safe") {
		t.Fatalf("expected both presets pinned")
	}
	// 原应用磁贴 + 2 个快捷启动磁贴 + 另外 3 个应用 = 6 个可见磁贴
	if CountVisibleTiles(l) != 6 {
		t.Fatalf("expected 6 visible tiles (4 base + 2 preset), got %d", CountVisibleTiles(l))
	}
	assertNoOverlap(t, l.Groups[0].Tiles, 6)

	// Reconcile 应同步目标可执行文件名并保留基础磁贴和预设磁贴共存
	rec := Reconcile(l, managed)
	pt := FindTile(rec, "preset_sw-1_p-dev")
	if pt == nil || pt.Target != "alpha-dev.exe" || !pt.IsPreset() {
		t.Fatalf("unexpected reconciled preset tile: %+v", pt)
	}

	// FilterTiles 应支持按快捷启动名称与参数搜索
	byID := map[string]model.Software{}
	for _, sw := range managed {
		byID[sw.ID] = sw
	}
	matches := FilterTiles(rec, byID, "8080", nil)
	if len(matches) != 1 || matches[0].EffectiveID() != "preset_sw-1_p-dev" {
		t.Fatalf("expected FilterTiles to match preset args, got %+v", matches)
	}

	// HideTile 移除快捷启动磁贴时不得将主软件拉入 HiddenIDs
	rec = HideTile(rec, "preset_sw-1_p-safe", 6)
	if IsHidden(rec, "sw-1") || IsPresetPinned(rec, "sw-1", "p-safe") {
		t.Fatalf("expected preset unpinned without hiding sw-1: hidden=%v pinned=%v", rec.HiddenIDs, IsPresetPinned(rec, "sw-1", "p-safe"))
	}

	// 原软件删除该预设后，Reconcile 自动清理失效预设磁贴
	managed[0].LaunchPresets = nil
	pruned := Reconcile(rec, managed)
	if IsPresetPinned(pruned, "sw-1", "p-dev") {
		t.Fatalf("expected stale preset tile pruned when preset deleted")
	}
}

func TestDistributeGroupsToColumns(t *testing.T) {
	if got := ComputeGroupColumns(680, 308, 24); got != 2 {
		t.Fatalf("expected 2 group columns for 680px width, got %d", got)
	}
	if got := ComputeGroupColumns(360, 308, 24); got != 1 {
		t.Fatalf("expected 1 group column for 360px width, got %d", got)
	}

	// 组 0 (1行), 组 1 (2行), 组 2 (1行) -> 在 2 列瀑布流中，组 2 应自动补齐到较短的第 0 列（组 0 下方）
	groups := []TileGroup{
		{ID: "g0", Tiles: []TileConfig{{ID: "t0", Size: TileSizeMedium, X: 0, Y: 0, HasPos: true}}},
		{ID: "g1", Tiles: []TileConfig{
			{ID: "t1", Size: TileSizeMedium, X: 0, Y: 0, HasPos: true},
			{ID: "t2", Size: TileSizeMedium, X: 0, Y: 2, HasPos: true},
		}},
		{ID: "g2", Tiles: []TileConfig{{ID: "t3", Size: TileSizeMedium, X: 0, Y: 0, HasPos: true}}},
	}
	est := func(g TileGroup) float32 {
		rows := GroupGridRows(g.Tiles)
		_, h := GridPixelSize(6, rows, TileUnit, TileGap)
		return 36 + h
	}
	cols := DistributeGroupsToColumns(groups, 2, est)
	if len(cols) != 2 {
		t.Fatalf("expected 2 columns, got %d", len(cols))
	}
	if len(cols[0]) != 2 || cols[0][0] != 0 || cols[0][1] != 2 || len(cols[1]) != 1 || cols[1][0] != 1 {
		t.Fatalf("expected col0=[0,2] col1=[1], got %+v", cols)
	}

	// 若第 0 列更高（3行），第 1 列更短（1行），则第 3 个分组应补齐到第 1 列
	groups2 := []TileGroup{
		{ID: "g0", Tiles: []TileConfig{{ID: "t0", Size: TileSizeMedium, X: 0, Y: 4, HasPos: true}}},
		{ID: "g1", Tiles: []TileConfig{{ID: "t1", Size: TileSizeMedium, X: 0, Y: 0, HasPos: true}}},
		{ID: "g2", Tiles: []TileConfig{{ID: "t2", Size: TileSizeMedium, X: 0, Y: 0, HasPos: true}}},
	}
	cols2 := DistributeGroupsToColumns(groups2, 2, est)
	if len(cols2[0]) != 1 || cols2[0][0] != 0 || len(cols2[1]) != 2 || cols2[1][0] != 1 || cols2[1][1] != 2 {
		t.Fatalf("expected col0=[0] col1=[1,2], got %+v", cols2)
	}

	// 窄屏 1 列时全部归入第 0 列
	cols1 := DistributeGroupsToColumns(groups, 1, est)
	if len(cols1) != 1 || len(cols1[0]) != 3 {
		t.Fatalf("expected single column with 3 groups, got %+v", cols1)
	}
}

func TestPlaceSoftwareBatch(t *testing.T) {
	base := Layout{
		Version:  2,
		GridCols: 6,
		Groups: []TileGroup{
			{ID: DefaultGroupID, Tiles: []TileConfig{{ID: "tile_a", SoftwareID: "a", Size: TileSizeMedium}}},
		},
		HiddenIDs: []string{"ext1"},
	}

	// 1. 新建分组模式（同时把已隐藏的 ext1 恢复并放入新分组）
	l1 := PlaceSoftwareBatch(base, []string{"ext1", "ext2", "ext1"}, PlacementNewGroup, "图吧工具箱", 6)
	if IsHidden(l1, "ext1") {
		t.Fatalf("expected ext1 removed from HiddenIDs")
	}
	if len(l1.Groups) != 2 || l1.Groups[1].Title != "图吧工具箱" || len(l1.Groups[1].Tiles) != 2 {
		t.Fatalf("expected new group '图吧工具箱' with 2 tiles, got %+v", l1.Groups)
	}

	// 2. 同名分组幂等复用
	l2 := PlaceSoftwareBatch(l1, []string{"ext2", "ext3"}, PlacementNewGroup, "图吧工具箱", 6)
	if len(l2.Groups) != 2 || len(l2.Groups[1].Tiles) != 3 {
		t.Fatalf("expected existing group reused with 3 unique tiles, got %+v", l2.Groups)
	}

	// 3. 放入默认分组
	l3 := PlaceSoftwareBatch(base, []string{"ext1", "ext4"}, PlacementDefaultGroup, "", 6)
	if IsHidden(l3, "ext1") {
		t.Fatalf("expected ext1 unhidden in PlacementDefaultGroup")
	}
	if len(l3.Groups[0].Tiles) != 3 {
		t.Fatalf("expected 3 tiles in default group, got %d", len(l3.Groups[0].Tiles))
	}

	// 4. 暂不显示在启动器（加入 HiddenIDs 并从原分组移除）
	l4 := PlaceSoftwareBatch(l2, []string{"ext1", "ext3"}, PlacementHidden, "", 6)
	if !IsHidden(l4, "ext1") || !IsHidden(l4, "ext3") {
		t.Fatalf("expected ext1 and ext3 hidden, HiddenIDs=%v", l4.HiddenIDs)
	}
	if len(l4.Groups[1].Tiles) != 1 || l4.Groups[1].Tiles[0].SoftwareID != "ext2" {
		t.Fatalf("expected only ext2 remaining in group, got %+v", l4.Groups[1].Tiles)
	}
}

func TestLauncherBatchOperations(t *testing.T) {
	base := Layout{
		Version:  2,
		GridCols: 6,
		Groups: []TileGroup{
			{
				ID: DefaultGroupID,
				Tiles: []TileConfig{
					{ID: "tile_a", SoftwareID: "a", Size: TileSizeMedium, X: 0, Y: 0, HasPos: true},
					{ID: "tile_b", SoftwareID: "b", Size: TileSizeMedium, X: 2, Y: 0, HasPos: true},
					{ID: "tile_c", SoftwareID: "c", Size: TileSizeMedium, X: 4, Y: 0, HasPos: true},
				},
			},
			{ID: "g2", Title: "Tools"},
		},
		HiddenIDs: []string{"d"},
	}

	// 1. PlaceSoftwareInGroup（含已隐藏项 d 与已有项 a）
	l1 := PlaceSoftwareInGroup(base, []string{"a", "d"}, "g2", 6)
	if IsHidden(l1, "d") {
		t.Fatalf("expected d unhidden by PlaceSoftwareInGroup")
	}
	if len(l1.Groups[1].Tiles) != 2 || len(l1.Groups[0].Tiles) != 2 {
		t.Fatalf("expected g2=2 tiles and default=2 tiles, got g0=%d g1=%d", len(l1.Groups[0].Tiles), len(l1.Groups[1].Tiles))
	}

	// 2. 批量改尺寸与配色
	l2 := SetTilesSize(l1, []string{"tile_a", "tile_d"}, TileSizeSmall, 6)
	if FindTile(l2, "tile_a").Size != TileSizeSmall || FindTile(l2, "tile_d").Size != TileSizeSmall {
		t.Fatalf("expected tile_a and tile_d resized to small")
	}
	l2 = SetTilesColor(l2, []string{"tile_a", "tile_d"}, "#DBEAFE")
	if FindTile(l2, "tile_a").BgColor != "#dbeafe" || FindTile(l2, "tile_d").BgColor != "#dbeafe" {
		t.Fatalf("expected normalized #dbeafe color")
	}

	// 3. 批量合并为文件夹（小于 2 项不合并；>=2 项合并）
	if same := MergeTilesIntoFolder(l2, []string{"tile_a"}, "One", 6); len(same.Groups[1].Tiles) != 2 {
		t.Fatalf("expected single tile merge to be no-op")
	}
	l3 := MergeTilesIntoFolder(l2, []string{"tile_a", "tile_d"}, "BatchFolder", 6)
	if len(l3.Groups[1].Tiles) != 1 || !l3.Groups[1].Tiles[0].IsFolder() || len(l3.Groups[1].Tiles[0].Children) != 2 {
		t.Fatalf("expected 1 folder tile with 2 children in g2, got %+v", l3.Groups[1].Tiles)
	}
	folderID := l3.Groups[1].Tiles[0].EffectiveID()

	// 4. 批量移动顶层磁贴（包含文件夹）到新分组
	l4, newGrp := MoveTilesToNewGroup(l3, []string{folderID, "tile_b"}, "精选集", 6)
	if newGrp.Title != "精选集" || len(newGrp.Tiles) != 2 {
		t.Fatalf("expected 精选集 with 2 tiles, got %+v", newGrp)
	}

	// 5. 批量隐藏（含文件夹内子项 a, d 与普通磁贴 b）
	l5 := HideTiles(l4, []string{folderID, "tile_b"}, 6)
	if !IsHidden(l5, "a") || !IsHidden(l5, "d") || !IsHidden(l5, "b") {
		t.Fatalf("expected a, d, b all hidden, HiddenIDs=%v", l5.HiddenIDs)
	}
}
