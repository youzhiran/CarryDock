package launcher

import (
	"testing"

	"carrydock/internal/model"
)

func TestFilterTilesPinyinInitials(t *testing.T) {
	managed := []model.Software{
		{
			ID:             "sw-wx",
			Name:           "微信",
			ExecutablePath: `C:\Apps\WeChat\WeChat.exe`,
		},
		{
			ID:             "sw-music",
			Name:           "网易云音乐",
			ExecutablePath: `C:\Apps\CloudMusic\cloudmusic.exe`,
			LaunchPresets: []model.LaunchPreset{
				{ID: "p-dev", Name: "开发模式", Args: "--dev"},
			},
		},
		{
			ID:             "sw-tb",
			Name:           "图吧工具箱",
			ExecutablePath: `C:\Apps\TB\tb.exe`,
		},
		{
			ID:             "sw-bili",
			Name:           "BiliApp",
			ExecutablePath: `C:\Apps\Bili\bili.exe`,
		},
	}
	byID := make(map[string]model.Software, len(managed))
	for _, sw := range managed {
		byID[sw.ID] = sw
	}

	l := Reconcile(Layout{GridCols: 6}, managed)
	// 给 sw-bili 设置中文磁贴别名，并将 sw-tb 与 sw-wx 合并进文件夹以验证文件夹内子项匹配
	l = SetTileCustomLabel(l, "sw-bili", "哔哩哔哩")
	l = MergeTilesIntoFolder(l, []string{"sw-tb", "sw-wx"}, "常用工具", 6)
	l = PinPresetTile(l, "sw-music", "p-dev", DefaultGroupID, 6)

	displayFn := func(sw model.Software) string {
		if sw.ID == "sw-wx" {
			return "腾讯微信桌面端"
		}
		return sw.Name
	}

	// 1. 多音字拼音首字母匹配（网易云音乐 -> wyyyy；同时其快捷启动预设的 SoftwareID 也是 sw-music）
	got := FilterTiles(l, byID, "wyyyy", displayFn)
	if len(got) != 2 {
		t.Fatalf("expected 2 tiles (base + preset) for query 'wyyyy', got %+v", got)
	}

	// 2. 文件夹内的软件按拼音首字母匹配
	got = FilterTiles(l, byID, "tbgjx", displayFn)
	if len(got) != 1 || got[0].SoftwareID != "sw-tb" {
		t.Fatalf("expected sw-tb inside folder for query 'tbgjx', got %+v", got)
	}

	// 3. 自定义别名（非 GB2312 一级字“哔哩哔哩”）匹配
	got = FilterTiles(l, byID, "BLBL", displayFn)
	if len(got) != 1 || got[0].SoftwareID != "sw-bili" {
		t.Fatalf("expected sw-bili by alias 'blbl', got %+v", got)
	}

	// 4. displayNameFn 返回的中文说明按拼音首字母匹配
	got = FilterTiles(l, byID, "txwxzmd", displayFn)
	if len(got) != 1 || got[0].SoftwareID != "sw-wx" {
		t.Fatalf("expected sw-wx by display name 'txwxzmd', got %+v", got)
	}

	// 5. 快捷启动预设名称按拼音首字母匹配（开发模式 -> kfms）
	got = FilterTiles(l, byID, "kfms", displayFn)
	if len(got) != 1 || got[0].EffectiveID() != "preset_sw-music_p-dev" {
		t.Fatalf("expected preset_sw-music_p-dev for query 'kfms', got %+v", got)
	}
}
