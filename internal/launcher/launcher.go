package launcher

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"carrydock/internal/logger"
	"carrydock/internal/model"
	"carrydock/internal/settings"
	"carrydock/internal/winutil"
)

// TileSize 定义磁贴占用的网格尺寸规格。
type TileSize string

const (
	TileSizeSmall  TileSize = "small"  // 1x1 单位格
	TileSizeMedium TileSize = "medium" // 2x2 单位格
	TileSizeWide   TileSize = "wide"   // 4x2 单位格
	TileSizeLarge  TileSize = "large"  // 4x4 单位格
)

const (
	// DefaultGroupID 为默认分组的稳定标识符。
	DefaultGroupID = "default"
	// ColorAccent 表示磁贴使用淡雅主题强调色。
	ColorAccent = "accent"

	layoutVersion = 2
	fileName      = "launcher.json"
	lockFileName  = "launcher.lock"
)

// PresetTileColors 提供柔和低饱和度的 Windows 10 磁贴预设配色（小写 #rrggbb）。
var PresetTileColors = []string{
	"#dbeafe",
	"#e0f2fe",
	"#ccfbf1",
	"#dcfce7",
	"#fef3c7",
	"#ffedd5",
	"#fee2e2",
	"#fce7f3",
	"#ede9fe",
	"#e2e8f0",
}

// TileConfig 描述单个磁贴、快捷启动预设磁贴或磁贴文件夹在分组网格中的完整配置与显式坐标。
type TileConfig struct {
	ID         string       `json:"id"`
	SoftwareID string       `json:"softwareId,omitempty"`
	PresetID   string       `json:"presetId,omitempty"`
	Name       string       `json:"name,omitempty"`
	Size       TileSize     `json:"size,omitempty"` // small | medium | wide | large
	X          int          `json:"x"`
	Y          int          `json:"y"`
	HasPos     bool         `json:"hasPos,omitempty"`
	BgColor    string       `json:"bgColor,omitempty"`
	Target     string       `json:"target,omitempty"`
	Children   []TileConfig `json:"children,omitempty"`

	// 兼容旧版 launcher.json 字段，Reconcile 后自动迁移并清空。
	LegacyColor       string `json:"color,omitempty"`
	LegacyCustomLabel string `json:"customLabel,omitempty"`
}

// IsFolder 判断当前磁贴是否为合并后的磁贴文件夹。
func (t TileConfig) IsFolder() bool {
	return len(t.Children) > 0
}

// IsPreset 判断当前磁贴是否为软件快捷启动方式（LaunchPreset）磁贴。
func (t TileConfig) IsPreset() bool {
	return strings.TrimSpace(t.PresetID) != ""
}

// EffectiveID 返回磁贴稳定唯一标识符。
func (t TileConfig) EffectiveID() string {
	if id := strings.TrimSpace(t.ID); id != "" {
		return id
	}
	swID := strings.TrimSpace(t.SoftwareID)
	presetID := strings.TrimSpace(t.PresetID)
	if presetID != "" && swID != "" {
		return "preset_" + swID + "_" + presetID
	}
	if swID != "" {
		return "tile_" + swID
	}
	return ""
}

func (t TileConfig) matchesID(id string) bool {
	if id == "" {
		return false
	}
	if t.EffectiveID() == id {
		return true
	}
	// 仅非文件夹、非快捷启动预设的基础软件磁贴可按裸 SoftwareID 匹配
	if !t.IsFolder() && !t.IsPreset() && t.SoftwareID != "" && t.SoftwareID == id {
		return true
	}
	return false
}

// TileGroup 描述启动器中的一个磁贴分组。
type TileGroup struct {
	ID        string       `json:"id"`
	Title     string       `json:"title"`
	Collapsed bool         `json:"collapsed,omitempty"`
	Tiles     []TileConfig `json:"tiles"`

	// 兼容旧版 name 字段，Reconcile 后自动迁移到 Title 并清空。
	LegacyName string `json:"name,omitempty"`
}

// Layout 描述完整的启动器网格列数、分组、磁贴排列与隐藏项列表。
type Layout struct {
	Version   int         `json:"version"`
	GridCols  int         `json:"gridCols,omitempty"` // 6 或 8
	Groups    []TileGroup `json:"groups"`
	HiddenIDs []string    `json:"hiddenIds,omitempty"`
}

// Service 负责持久化读写位于数据目录下的 launcher.json。
type Service struct {
	mu       sync.Mutex
	filePath string
	lockPath string
}

// NewService 在指定数据目录下创建启动器布局存储服务。
func NewService(dataDir string) *Service {
	cleanDir := filepath.Clean(strings.TrimSpace(dataDir))
	if abs, err := filepath.Abs(cleanDir); err == nil {
		cleanDir = abs
	}
	return &Service{
		filePath: filepath.Join(cleanDir, fileName),
		lockPath: filepath.Join(cleanDir, lockFileName),
	}
}

// FilePath 返回 launcher.json 的绝对路径。
func (s *Service) FilePath() string {
	return s.filePath
}

// Load 从磁盘读取启动器布局；文件缺失时返回空布局而不报错。
func (s *Service) Load() (Layout, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	raw, err := os.ReadFile(s.filePath)
	if os.IsNotExist(err) || len(raw) == 0 {
		return Layout{Version: layoutVersion, GridCols: DefaultGridCols}, nil
	}
	if err != nil {
		return Layout{Version: layoutVersion, GridCols: DefaultGridCols}, err
	}

	var layout Layout
	if err := json.Unmarshal(raw, &layout); err != nil {
		logger.Error("解析启动器布局失败 (%s): %v", s.filePath, err)
		return Layout{Version: layoutVersion, GridCols: DefaultGridCols}, nil
	}
	if layout.Version <= 0 {
		layout.Version = layoutVersion
	}
	layout.GridCols = NormalizeGridCols(layout.GridCols)
	return layout, nil
}

// Save 在文件锁与原子写入保护下将启动器布局保存到磁盘。
func (s *Service) Save(layout Layout) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if layout.Version <= 0 {
		layout.Version = layoutVersion
	}
	layout.GridCols = NormalizeGridCols(layout.GridCols)

	return winutil.WithFileLock(s.lockPath, func() error {
		if err := os.MkdirAll(filepath.Dir(s.filePath), 0o755); err != nil {
			return err
		}
		encoded, err := json.MarshalIndent(layout, "", "  ")
		if err != nil {
			return err
		}
		tmpPath := fmt.Sprintf("%s.tmp.%d", s.filePath, os.Getpid())
		if err := os.WriteFile(tmpPath, encoded, 0o644); err != nil {
			return err
		}
		if err := os.Rename(tmpPath, s.filePath); err != nil {
			_ = os.Remove(tmpPath)
			if writeErr := os.WriteFile(s.filePath, encoded, 0o644); writeErr != nil {
				return writeErr
			}
		}
		return nil
	})
}

// NormalizeTileSize 规范化磁贴尺寸值，未知值回退为中等尺寸（2x2）。
func NormalizeTileSize(s TileSize) TileSize {
	switch TileSize(strings.ToLower(strings.TrimSpace(string(s)))) {
	case TileSizeSmall:
		return TileSizeSmall
	case TileSizeWide:
		return TileSizeWide
	case TileSizeLarge:
		return TileSizeLarge
	default:
		return TileSizeMedium
	}
}

// NormalizeTileColor 规范化磁贴背景色配置：""（默认柔和浅灰/深灰）、"accent"（淡主题色）或 #rrggbb。
func NormalizeTileColor(c string) string {
	trimmed := strings.ToLower(strings.TrimSpace(c))
	switch trimmed {
	case "", "neutral":
		return ""
	case ColorAccent:
		return ColorAccent
	default:
		return settings.NormalizeThemeColor(trimmed)
	}
}

// NormalizeGridCols 将网格列数规范化为 6 列或 8 列。
func NormalizeGridCols(cols int) int {
	if cols == 8 {
		return 8
	}
	return DefaultGridCols
}

func cloneTile(t TileConfig) TileConfig {
	cp := t
	if len(t.Children) > 0 {
		cp.Children = make([]TileConfig, len(t.Children))
		for i, ch := range t.Children {
			cp.Children[i] = cloneTile(ch)
		}
	}
	return cp
}

// cloneLayout 深拷贝布局结构，确保所有纯函数变更不产生切片别名污染。
func cloneLayout(layout Layout) Layout {
	out := Layout{
		Version:   layout.Version,
		GridCols:  NormalizeGridCols(layout.GridCols),
		Groups:    make([]TileGroup, len(layout.Groups)),
		HiddenIDs: slices.Clone(layout.HiddenIDs),
	}
	if out.Version <= 0 {
		out.Version = layoutVersion
	}
	for i, g := range layout.Groups {
		tiles := make([]TileConfig, len(g.Tiles))
		for ti, t := range g.Tiles {
			tiles[ti] = cloneTile(t)
		}
		out.Groups[i] = TileGroup{
			ID:        g.ID,
			Title:     g.Title,
			Collapsed: g.Collapsed,
			Tiles:     tiles,
		}
	}
	return out
}

// Reconcile 将持久化布局与当前已托管软件列表对齐：
// 1. 兼容迁移旧版字段（LegacyName -> Title, LegacyColor -> BgColor, LegacyCustomLabel -> Name）；
// 2. 分别校验基础软件磁贴与快捷启动预设磁贴，清理已卸载软件/已删除预设/重复项；
// 3. 排除 HiddenIDs 中的基础软件（独立固定的快捷启动方式不受 HiddenIDs 屏蔽）；
// 4. 确保至少存在一个分组（优先保留 DefaultGroupID）；
// 5. 解析并确保每个分组内的所有磁贴具有互不重叠的显式 (X, Y) 坐标，新软件追加到可用空位。
func Reconcile(layout Layout, managed []model.Software) Layout {
	managedByID := make(map[string]model.Software, len(managed))
	presetLookup := make(map[string]map[string]model.LaunchPreset, len(managed))
	for _, sw := range managed {
		if sw.ID == "" {
			continue
		}
		managedByID[sw.ID] = sw
		if len(sw.LaunchPresets) > 0 {
			pm := make(map[string]model.LaunchPreset, len(sw.LaunchPresets))
			for _, pr := range sw.LaunchPresets {
				if pr.ID != "" {
					pm[pr.ID] = pr
				}
			}
			presetLookup[sw.ID] = pm
		}
	}

	hiddenSet := make(map[string]struct{}, len(layout.HiddenIDs))
	var hiddenIDs []string
	for _, id := range layout.HiddenIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, exists := managedByID[id]; !exists {
			continue
		}
		if _, dup := hiddenSet[id]; dup {
			continue
		}
		hiddenSet[id] = struct{}{}
		hiddenIDs = append(hiddenIDs, id)
	}

	cols := NormalizeGridCols(layout.GridCols)
	out := Layout{
		Version:   layoutVersion,
		GridCols:  cols,
		HiddenIDs: hiddenIDs,
	}

	seenSoftware := make(map[string]struct{}, len(managed))
	seenPresets := make(map[string]struct{})
	seenGroups := make(map[string]struct{}, len(layout.Groups))
	defaultIdx := -1

	sanitizeSingle := func(raw TileConfig) (TileConfig, bool) {
		swID := strings.TrimSpace(raw.SoftwareID)
		sw, exists := managedByID[swID]
		if swID == "" || !exists {
			return TileConfig{}, false
		}

		presetID := strings.TrimSpace(raw.PresetID)
		var targetExe string
		if presetID != "" {
			pm := presetLookup[swID]
			pr, hasPreset := pm[presetID]
			if !hasPreset {
				return TileConfig{}, false
			}
			pKey := swID + "\x00" + presetID
			if _, dup := seenPresets[pKey]; dup {
				return TileConfig{}, false
			}
			seenPresets[pKey] = struct{}{}
			if strings.TrimSpace(pr.ExecutablePath) != "" {
				targetExe = filepath.Base(pr.ExecutablePath)
			} else {
				targetExe = filepath.Base(sw.ExecutablePath)
			}
		} else {
			if _, hidden := hiddenSet[swID]; hidden {
				return TileConfig{}, false
			}
			if _, dup := seenSoftware[swID]; dup {
				return TileConfig{}, false
			}
			seenSoftware[swID] = struct{}{}
			targetExe = filepath.Base(sw.ExecutablePath)
		}

		colSpec := raw.BgColor
		if colSpec == "" && raw.LegacyColor != "" {
			colSpec = raw.LegacyColor
		}
		label := strings.TrimSpace(raw.Name)
		if label == "" && raw.LegacyCustomLabel != "" {
			label = strings.TrimSpace(raw.LegacyCustomLabel)
		}
		id := strings.TrimSpace(raw.ID)
		if id == "" {
			if presetID != "" {
				id = "preset_" + swID + "_" + presetID
			} else {
				id = "tile_" + swID
			}
		}
		return TileConfig{
			ID:         id,
			SoftwareID: swID,
			PresetID:   presetID,
			Name:       label,
			Size:       NormalizeTileSize(raw.Size),
			X:          raw.X,
			Y:          raw.Y,
			HasPos:     raw.HasPos,
			BgColor:    NormalizeTileColor(colSpec),
			Target:     targetExe,
		}, true
	}

	for _, g := range layout.Groups {
		gid := strings.TrimSpace(g.ID)
		if gid == "" {
			gid = newGroupID()
		}
		if _, dup := seenGroups[gid]; dup {
			continue
		}
		seenGroups[gid] = struct{}{}

		title := strings.TrimSpace(g.Title)
		if title == "" && g.LegacyName != "" {
			title = strings.TrimSpace(g.LegacyName)
		}
		group := TileGroup{
			ID:        gid,
			Title:     title,
			Collapsed: g.Collapsed,
		}
		if gid == DefaultGroupID && defaultIdx < 0 {
			defaultIdx = len(out.Groups)
		}

		for _, t := range g.Tiles {
			if len(t.Children) > 0 {
				var validChildren []TileConfig
				for _, ch := range t.Children {
					if sc, ok := sanitizeSingle(ch); ok {
						sc.Size = TileSizeSmall
						validChildren = append(validChildren, sc)
					}
				}
				if len(validChildren) == 0 {
					continue
				}
				if len(validChildren) == 1 {
					// 文件夹仅剩 1 个应用时自动解包回普通磁贴并继承位置
					single := validChildren[0]
					single.X = t.X
					single.Y = t.Y
					single.HasPos = t.HasPos
					if t.Size != "" {
						single.Size = NormalizeTileSize(t.Size)
					}
					group.Tiles = append(group.Tiles, single)
					continue
				}
				folderID := strings.TrimSpace(t.ID)
				if folderID == "" {
					folderID = newFolderID()
				}
				colSpec := t.BgColor
				if colSpec == "" && t.LegacyColor != "" {
					colSpec = t.LegacyColor
				}
				fSize := NormalizeTileSize(t.Size)
				if fSize == TileSizeSmall {
					fSize = TileSizeMedium
				}
				group.Tiles = append(group.Tiles, TileConfig{
					ID:       folderID,
					Name:     strings.TrimSpace(t.Name),
					Size:     fSize,
					X:        t.X,
					Y:        t.Y,
					HasPos:   t.HasPos,
					BgColor:  NormalizeTileColor(colSpec),
					Children: validChildren,
				})
				continue
			}

			if st, ok := sanitizeSingle(t); ok {
				group.Tiles = append(group.Tiles, st)
			}
		}

		out.Groups = append(out.Groups, group)
	}

	if len(out.Groups) == 0 {
		out.Groups = []TileGroup{{
			ID:    DefaultGroupID,
			Title: "",
		}}
		defaultIdx = 0
	} else if defaultIdx < 0 {
		defaultIdx = 0
	}

	// 将尚未分配到任何分组的可见托管软件追加到默认分组，待 ResolveGroupLayout 自动放置到首个空位
	for _, sw := range managed {
		if sw.ID == "" {
			continue
		}
		if _, hidden := hiddenSet[sw.ID]; hidden {
			continue
		}
		if _, seen := seenSoftware[sw.ID]; seen {
			continue
		}
		seenSoftware[sw.ID] = struct{}{}
		out.Groups[defaultIdx].Tiles = append(out.Groups[defaultIdx].Tiles, TileConfig{
			ID:         "tile_" + sw.ID,
			SoftwareID: sw.ID,
			Size:       TileSizeMedium,
			HasPos:     false,
			Target:     filepath.Base(sw.ExecutablePath),
		})
	}

	for i := range out.Groups {
		out.Groups[i].Tiles = ResolveGroupLayout(out.Groups[i].Tiles, cols)
	}

	return out
}

// SetGridCols 切换启动器网格列数（6 或 8）并重新避让排布全部分组。
func SetGridCols(layout Layout, cols int) Layout {
	out := cloneLayout(layout)
	norm := NormalizeGridCols(cols)
	out.GridCols = norm
	for i := range out.Groups {
		out.Groups[i].Tiles = ResolveGroupLayout(out.Groups[i].Tiles, norm)
	}
	return out
}

// CreateGroup 新增一个分组并返回更新后的布局及新建分组对象。
func CreateGroup(layout Layout, title string) (Layout, TileGroup) {
	out := cloneLayout(layout)
	group := TileGroup{
		ID:    newGroupID(),
		Title: strings.TrimSpace(title),
	}
	out.Groups = append(out.Groups, group)
	return out, group
}

// RenameGroup 修改指定分组标题；默认分组允许清空以显示本地化名称，其他分组忽略空串。
func RenameGroup(layout Layout, groupID, newTitle string) Layout {
	out := cloneLayout(layout)
	trimmed := strings.TrimSpace(newTitle)
	for i := range out.Groups {
		if out.Groups[i].ID == groupID {
			if trimmed == "" && groupID != DefaultGroupID {
				return out
			}
			out.Groups[i].Title = trimmed
			break
		}
	}
	return out
}

// DeleteGroup 删除指定分组，并将其中的磁贴安全迁移到默认分组或剩余首个分组；若仅剩 1 个分组则忽略。
func DeleteGroup(layout Layout, groupID string, cols int) Layout {
	out := cloneLayout(layout)
	cols = NormalizeGridCols(cols)
	if len(out.Groups) <= 1 {
		return out
	}

	delIdx := -1
	for i, g := range out.Groups {
		if g.ID == groupID {
			delIdx = i
			break
		}
	}
	if delIdx < 0 {
		return out
	}

	orphans := out.Groups[delIdx].Tiles
	for i := range orphans {
		orphans[i].HasPos = false
	}
	remaining := make([]TileGroup, 0, len(out.Groups)-1)
	remaining = append(remaining, out.Groups[:delIdx]...)
	remaining = append(remaining, out.Groups[delIdx+1:]...)

	targetIdx := 0
	for i, g := range remaining {
		if g.ID == DefaultGroupID {
			targetIdx = i
			break
		}
	}
	remaining[targetIdx].Tiles = append(remaining[targetIdx].Tiles, orphans...)
	remaining[targetIdx].Tiles = ResolveGroupLayout(remaining[targetIdx].Tiles, cols)
	out.Groups = remaining
	return out
}

// ToggleGroupCollapse 切换指定分组的折叠状态。
func ToggleGroupCollapse(layout Layout, groupID string) Layout {
	out := cloneLayout(layout)
	for i := range out.Groups {
		if out.Groups[i].ID == groupID {
			out.Groups[i].Collapsed = !out.Groups[i].Collapsed
			break
		}
	}
	return out
}

// MoveGroup 按偏移量（-1 上移 / +1 下移）调整分组排序。
func MoveGroup(layout Layout, groupID string, delta int) Layout {
	out := cloneLayout(layout)
	if delta == 0 || len(out.Groups) < 2 {
		return out
	}
	idx := -1
	for i, g := range out.Groups {
		if g.ID == groupID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return out
	}
	next := idx + delta
	if next < 0 || next >= len(out.Groups) {
		return out
	}
	out.Groups[idx], out.Groups[next] = out.Groups[next], out.Groups[idx]
	return out
}

// ReorderGroupBefore 将源分组拖拽移动到目标分组之前（若目标在源之后则放到目标位置后顺延）。
func ReorderGroupBefore(layout Layout, sourceGroupID, targetGroupID string) Layout {
	if sourceGroupID == "" || sourceGroupID == targetGroupID {
		return cloneLayout(layout)
	}
	out := cloneLayout(layout)
	srcIdx, dstIdx := -1, -1
	for i, g := range out.Groups {
		if g.ID == sourceGroupID {
			srcIdx = i
		}
		if g.ID == targetGroupID {
			dstIdx = i
		}
	}
	if srcIdx < 0 || dstIdx < 0 {
		return out
	}
	moving := out.Groups[srcIdx]
	without := make([]TileGroup, 0, len(out.Groups)-1)
	without = append(without, out.Groups[:srcIdx]...)
	without = append(without, out.Groups[srcIdx+1:]...)

	insertIdx := dstIdx
	if srcIdx < dstIdx {
		insertIdx--
	}
	if insertIdx < 0 {
		insertIdx = 0
	}
	if insertIdx > len(without) {
		insertIdx = len(without)
	}
	reordered := make([]TileGroup, 0, len(out.Groups))
	reordered = append(reordered, without[:insertIdx]...)
	reordered = append(reordered, moving)
	reordered = append(reordered, without[insertIdx:]...)
	out.Groups = reordered
	return out
}

// SetTileSize 更新指定磁贴（或文件夹）的尺寸规格，并自动避让邻近磁贴防止重叠。
func SetTileSize(layout Layout, tileID string, size TileSize, cols int) Layout {
	out := cloneLayout(layout)
	cols = NormalizeGridCols(cols)
	norm := NormalizeTileSize(size)
	for gi := range out.Groups {
		for ti := range out.Groups[gi].Tiles {
			t := &out.Groups[gi].Tiles[ti]
			if t.matchesID(tileID) {
				if t.IsFolder() && norm == TileSizeSmall {
					norm = TileSizeMedium
				}
				t.Size = norm
				w, _ := TileSpan(norm)
				if t.X+w > cols {
					t.X = max(0, cols-w)
				}
				pinnedID := t.EffectiveID()
				reflowed, _, _ := PlaceAndReflow(out.Groups[gi].Tiles, pinnedID, t.X, t.Y, cols)
				out.Groups[gi].Tiles = CompactGroupVertical(reflowed, cols)
				return out
			}
		}
	}
	return out
}

// SetTileColor 更新指定磁贴（或文件夹）的背景色配置。
func SetTileColor(layout Layout, tileID, color string) Layout {
	out := cloneLayout(layout)
	norm := NormalizeTileColor(color)
	for gi := range out.Groups {
		for ti := range out.Groups[gi].Tiles {
			if out.Groups[gi].Tiles[ti].matchesID(tileID) {
				out.Groups[gi].Tiles[ti].BgColor = norm
				return out
			}
		}
	}
	return out
}

// SetTileCustomLabel 更新指定磁贴（或文件夹）的自定义显示名称（为空表示使用默认名称）。
func SetTileCustomLabel(layout Layout, tileID, label string) Layout {
	out := cloneLayout(layout)
	trimmed := strings.TrimSpace(label)
	for gi := range out.Groups {
		for ti := range out.Groups[gi].Tiles {
			if out.Groups[gi].Tiles[ti].matchesID(tileID) {
				out.Groups[gi].Tiles[ti].Name = trimmed
				return out
			}
		}
	}
	return out
}

// PreviewMoveTile 计算将指定磁贴拖拽至目标分组 (targetX, targetY) 时的实时避让预览布局，
// 并返回吸附对齐后的真实坐标 (placedX, placedY) 供占位预览框绘制。
func PreviewMoveTile(layout Layout, tileID, targetGroupID string, targetX, targetY, cols int) (Layout, int, int) {
	out := cloneLayout(layout)
	cols = NormalizeGridCols(cols)

	targetGroupIdx := -1
	for i, g := range out.Groups {
		if g.ID == targetGroupID {
			targetGroupIdx = i
			break
		}
	}
	if targetGroupIdx < 0 {
		return out, 0, 0
	}

	var moving *TileConfig
	sourceGroupIdx := -1
	for gi := range out.Groups {
		for ti, t := range out.Groups[gi].Tiles {
			if t.matchesID(tileID) {
				cp := cloneTile(t)
				moving = &cp
				sourceGroupIdx = gi
				out.Groups[gi].Tiles = append(out.Groups[gi].Tiles[:ti], out.Groups[gi].Tiles[ti+1:]...)
				break
			}
		}
		if moving != nil {
			break
		}
	}
	if moving == nil {
		return out, 0, 0
	}

	if sourceGroupIdx >= 0 && sourceGroupIdx != targetGroupIdx {
		out.Groups[sourceGroupIdx].Tiles = CompactGroupVertical(out.Groups[sourceGroupIdx].Tiles, cols)
	}

	maxOtherRow := GroupGridRows(out.Groups[targetGroupIdx].Tiles)
	if targetY < 0 {
		targetY = 0
	}
	if targetY > maxOtherRow {
		targetY = maxOtherRow
	}

	moving.HasPos = true
	pinnedID := moving.EffectiveID()
	out.Groups[targetGroupIdx].Tiles = append(out.Groups[targetGroupIdx].Tiles, *moving)
	reflowed, placedX, placedY := PlaceAndReflow(out.Groups[targetGroupIdx].Tiles, pinnedID, targetX, targetY, cols)
	out.Groups[targetGroupIdx].Tiles = reflowed
	return out, placedX, placedY
}

// MoveTileToCoords 将指定磁贴移动到目标分组的 (targetX, targetY) 网格坐标并自动避让重排后收紧空行。
func MoveTileToCoords(layout Layout, tileID, targetGroupID string, targetX, targetY, cols int) Layout {
	cols = NormalizeGridCols(cols)
	preview, _, _ := PreviewMoveTile(layout, tileID, targetGroupID, targetX, targetY, cols)
	for i := range preview.Groups {
		if preview.Groups[i].ID == targetGroupID {
			preview.Groups[i].Tiles = CompactGroupVertical(preview.Groups[i].Tiles, cols)
			break
		}
	}
	return preview
}

// MoveTileToGroup 将指定磁贴移动到目标分组的首个可用空位。
func MoveTileToGroup(layout Layout, tileID, targetGroupID string, cols int) Layout {
	out := cloneLayout(layout)
	cols = NormalizeGridCols(cols)

	targetGroupIdx := -1
	for i, g := range out.Groups {
		if g.ID == targetGroupID {
			targetGroupIdx = i
			break
		}
	}
	if targetGroupIdx < 0 {
		return out
	}

	var moving *TileConfig
	srcIdx := -1
	for gi := range out.Groups {
		for ti, t := range out.Groups[gi].Tiles {
			if t.matchesID(tileID) {
				cp := cloneTile(t)
				moving = &cp
				srcIdx = gi
				out.Groups[gi].Tiles = append(out.Groups[gi].Tiles[:ti], out.Groups[gi].Tiles[ti+1:]...)
				break
			}
		}
		if moving != nil {
			break
		}
	}
	if moving == nil {
		return out
	}
	if srcIdx >= 0 {
		out.Groups[srcIdx].Tiles = CompactGroupVertical(out.Groups[srcIdx].Tiles, cols)
	}

	moving.HasPos = false
	out.Groups[targetGroupIdx].Tiles = append(out.Groups[targetGroupIdx].Tiles, *moving)
	out.Groups[targetGroupIdx].Tiles = ResolveGroupLayout(out.Groups[targetGroupIdx].Tiles, cols)
	return out
}

// MergeIntoFolder 将源非文件夹磁贴拖入目标磁贴中心合并为一个磁贴文件夹（目标已是文件夹时追加到其中）。
func MergeIntoFolder(layout Layout, sourceTileID, targetTileID string, cols int) Layout {
	if sourceTileID == "" || targetTileID == "" || sourceTileID == targetTileID {
		return cloneLayout(layout)
	}
	out := cloneLayout(layout)
	cols = NormalizeGridCols(cols)

	var srcCopy *TileConfig
	srcGroupIdx := -1
	for gi := range out.Groups {
		for ti, t := range out.Groups[gi].Tiles {
			if t.matchesID(sourceTileID) {
				if t.IsFolder() {
					return out
				}
				cp := cloneTile(t)
				srcCopy = &cp
				srcGroupIdx = gi
				out.Groups[gi].Tiles = append(out.Groups[gi].Tiles[:ti], out.Groups[gi].Tiles[ti+1:]...)
				break
			}
		}
		if srcCopy != nil {
			break
		}
	}
	if srcCopy == nil {
		return out
	}

	dstGroupIdx, dstTileIdx := -1, -1
	for gi := range out.Groups {
		for ti, t := range out.Groups[gi].Tiles {
			if t.matchesID(targetTileID) {
				dstGroupIdx = gi
				dstTileIdx = ti
				break
			}
		}
		if dstGroupIdx >= 0 {
			break
		}
	}
	if dstGroupIdx < 0 {
		return cloneLayout(layout)
	}

	srcCopy.Size = TileSizeSmall
	target := &out.Groups[dstGroupIdx].Tiles[dstTileIdx]
	if target.IsFolder() {
		target.Children = append(target.Children, *srcCopy)
	} else {
		firstChild := cloneTile(*target)
		firstChild.Size = TileSizeSmall
		folderSize := NormalizeTileSize(target.Size)
		if folderSize == TileSizeSmall {
			folderSize = TileSizeMedium
		}
		*target = TileConfig{
			ID:       newFolderID(),
			Name:     "",
			Size:     folderSize,
			X:        target.X,
			Y:        target.Y,
			HasPos:   true,
			BgColor:  target.BgColor,
			Children: []TileConfig{firstChild, *srcCopy},
		}
		w, _ := TileSpan(target.Size)
		if target.X+w > cols {
			target.X = max(0, cols-w)
		}
		reflowed, _, _ := PlaceAndReflow(out.Groups[dstGroupIdx].Tiles, target.ID, target.X, target.Y, cols)
		out.Groups[dstGroupIdx].Tiles = reflowed
	}

	if srcGroupIdx >= 0 {
		out.Groups[srcGroupIdx].Tiles = CompactGroupVertical(out.Groups[srcGroupIdx].Tiles, cols)
	}
	if dstGroupIdx != srcGroupIdx {
		out.Groups[dstGroupIdx].Tiles = CompactGroupVertical(out.Groups[dstGroupIdx].Tiles, cols)
	}
	return out
}

// UnpackTileFromFolder 将文件夹中的指定子磁贴移出回所属分组的普通磁贴；文件夹仅剩 1 项时自动解包。
func UnpackTileFromFolder(layout Layout, folderID, childTileOrSwID string, cols int) Layout {
	out := cloneLayout(layout)
	cols = NormalizeGridCols(cols)

	for gi := range out.Groups {
		for ti := range out.Groups[gi].Tiles {
			folder := &out.Groups[gi].Tiles[ti]
			if !folder.matchesID(folderID) || !folder.IsFolder() {
				continue
			}
			var extracted *TileConfig
			var remaining []TileConfig
			for _, ch := range folder.Children {
				if extracted == nil && ch.matchesID(childTileOrSwID) {
					cp := cloneTile(ch)
					cp.Size = TileSizeMedium
					cp.HasPos = false
					extracted = &cp
					continue
				}
				remaining = append(remaining, ch)
			}
			if extracted == nil {
				return out
			}
			if len(remaining) == 1 {
				last := remaining[0]
				last.Size = folder.Size
				last.X = folder.X
				last.Y = folder.Y
				last.HasPos = true
				out.Groups[gi].Tiles[ti] = last
			} else if len(remaining) == 0 {
				out.Groups[gi].Tiles = append(out.Groups[gi].Tiles[:ti], out.Groups[gi].Tiles[ti+1:]...)
			} else {
				folder.Children = remaining
			}
			out.Groups[gi].Tiles = append(out.Groups[gi].Tiles, *extracted)
			out.Groups[gi].Tiles = ResolveGroupLayout(out.Groups[gi].Tiles, cols)
			return out
		}
	}
	return out
}

// PinPresetTile 将指定软件的快捷启动方式作为独立磁贴固定到目标分组（默认放入 DefaultGroupID）。
func PinPresetTile(layout Layout, softwareID, presetID, targetGroupID string, cols int) Layout {
	if strings.TrimSpace(softwareID) == "" || strings.TrimSpace(presetID) == "" {
		return cloneLayout(layout)
	}
	if IsPresetPinned(layout, softwareID, presetID) {
		return cloneLayout(layout)
	}
	out := cloneLayout(layout)
	cols = NormalizeGridCols(cols)
	if len(out.Groups) == 0 {
		out.Groups = []TileGroup{{ID: DefaultGroupID}}
	}
	targetIdx := -1
	for i, g := range out.Groups {
		if g.ID == targetGroupID {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		targetIdx = 0
		for i, g := range out.Groups {
			if g.ID == DefaultGroupID {
				targetIdx = i
				break
			}
		}
	}
	out.Groups[targetIdx].Tiles = append(out.Groups[targetIdx].Tiles, TileConfig{
		ID:         "preset_" + softwareID + "_" + presetID,
		SoftwareID: softwareID,
		PresetID:   presetID,
		Size:       TileSizeMedium,
		HasPos:     false,
	})
	out.Groups[targetIdx].Tiles = ResolveGroupLayout(out.Groups[targetIdx].Tiles, cols)
	return out
}

// UnpinPresetTile 从启动器（含磁贴文件夹内）取消固定指定快捷启动方式磁贴。
func UnpinPresetTile(layout Layout, softwareID, presetID string, cols int) Layout {
	out := cloneLayout(layout)
	cols = NormalizeGridCols(cols)

	for gi := range out.Groups {
		changed := false
		kept := make([]TileConfig, 0, len(out.Groups[gi].Tiles))
		for _, t := range out.Groups[gi].Tiles {
			if t.IsFolder() {
				var rem []TileConfig
				for _, ch := range t.Children {
					if ch.SoftwareID == softwareID && ch.PresetID == presetID {
						changed = true
						continue
					}
					rem = append(rem, ch)
				}
				if len(rem) == 0 {
					continue
				}
				if len(rem) == 1 {
					last := rem[0]
					last.Size = t.Size
					last.X = t.X
					last.Y = t.Y
					last.HasPos = true
					kept = append(kept, last)
					continue
				}
				t.Children = rem
				kept = append(kept, t)
				continue
			}
			if t.SoftwareID == softwareID && t.PresetID == presetID {
				changed = true
				continue
			}
			kept = append(kept, t)
		}
		if changed {
			out.Groups[gi].Tiles = CompactGroupVertical(kept, cols)
		}
	}
	return out
}

// IsPresetPinned 判断给定快捷启动方式当前是否已作为独立磁贴固定在启动器中。
func IsPresetPinned(layout Layout, softwareID, presetID string) bool {
	if softwareID == "" || presetID == "" {
		return false
	}
	for _, g := range layout.Groups {
		for _, t := range g.Tiles {
			if t.SoftwareID == softwareID && t.PresetID == presetID {
				return true
			}
			for _, ch := range t.Children {
				if ch.SoftwareID == softwareID && ch.PresetID == presetID {
					return true
				}
			}
		}
	}
	return false
}

// HideTile 从分组中取消固定指定磁贴（若为快捷启动磁贴则仅移除不屏蔽主软件；若为普通磁贴或文件夹则将其非预设软件加入 HiddenIDs）。
func HideTile(layout Layout, tileID string, cols int) Layout {
	if strings.TrimSpace(tileID) == "" {
		return cloneLayout(layout)
	}
	out := cloneLayout(layout)
	cols = NormalizeGridCols(cols)

	for gi := range out.Groups {
		filtered := out.Groups[gi].Tiles[:0]
		changed := false
		for _, t := range out.Groups[gi].Tiles {
			if t.matchesID(tileID) {
				changed = true
				if t.IsFolder() {
					for _, ch := range t.Children {
						if !ch.IsPreset() && ch.SoftwareID != "" && !slices.Contains(out.HiddenIDs, ch.SoftwareID) {
							out.HiddenIDs = append(out.HiddenIDs, ch.SoftwareID)
						}
					}
				} else if !t.IsPreset() && t.SoftwareID != "" && !slices.Contains(out.HiddenIDs, t.SoftwareID) {
					out.HiddenIDs = append(out.HiddenIDs, t.SoftwareID)
				}
				continue
			}
			filtered = append(filtered, t)
		}
		out.Groups[gi].Tiles = filtered
		if changed {
			out.Groups[gi].Tiles = CompactGroupVertical(out.Groups[gi].Tiles, cols)
		}
	}
	return out
}

// UnhideTile 将指定软件从 HiddenIDs 恢复到目标分组（缺省或不存在时放入默认分组）。
func UnhideTile(layout Layout, softwareID, targetGroupID string, cols int) Layout {
	out := cloneLayout(layout)
	cols = NormalizeGridCols(cols)
	out.HiddenIDs = slices.DeleteFunc(out.HiddenIDs, func(id string) bool {
		return id == softwareID
	})
	if FindTile(out, softwareID) != nil {
		return out
	}
	if len(out.Groups) == 0 {
		out.Groups = []TileGroup{{ID: DefaultGroupID}}
	}
	targetIdx := -1
	for i, g := range out.Groups {
		if g.ID == targetGroupID {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		targetIdx = 0
		for i, g := range out.Groups {
			if g.ID == DefaultGroupID {
				targetIdx = i
				break
			}
		}
	}
	out.Groups[targetIdx].Tiles = append(out.Groups[targetIdx].Tiles, TileConfig{
		ID:         "tile_" + softwareID,
		SoftwareID: softwareID,
		Size:       TileSizeMedium,
		HasPos:     false,
	})
	out.Groups[targetIdx].Tiles = ResolveGroupLayout(out.Groups[targetIdx].Tiles, cols)
	return out
}

// UnhideAll 恢复所有被隐藏的软件磁贴到默认分组。
func UnhideAll(layout Layout, cols int) Layout {
	out := cloneLayout(layout)
	hidden := slices.Clone(out.HiddenIDs)
	out.HiddenIDs = nil
	for _, id := range hidden {
		out = UnhideTile(out, id, DefaultGroupID, cols)
	}
	return out
}

// IsHidden 判断给定软件 ID 当前是否处于启动器隐藏列表中。
func IsHidden(layout Layout, softwareID string) bool {
	return slices.Contains(layout.HiddenIDs, softwareID)
}

// FindTile 查找指定 ID（磁贴 ID 或基础软件 ID）对应的顶层或文件夹内磁贴配置。
func FindTile(layout Layout, tileOrSwID string) *TileConfig {
	t, _ := FindTileByID(layout, tileOrSwID)
	return t
}

// FindTileByID 查找指定 ID 对应的磁贴及其所在分组 ID（也会匹配文件夹内部子磁贴）。
func FindTileByID(layout Layout, tileOrSwID string) (*TileConfig, string) {
	for gi := range layout.Groups {
		for ti := range layout.Groups[gi].Tiles {
			t := layout.Groups[gi].Tiles[ti]
			if t.matchesID(tileOrSwID) {
				cp := cloneTile(t)
				return &cp, layout.Groups[gi].ID
			}
			for _, ch := range t.Children {
				if ch.matchesID(tileOrSwID) {
					cp := cloneTile(ch)
					return &cp, layout.Groups[gi].ID
				}
			}
		}
	}
	return nil, ""
}

// FindTileGroupID 返回给定磁贴或软件当前所在的分组 ID；未找到返回空字符串。
func FindTileGroupID(layout Layout, tileOrSwID string) string {
	_, gid := FindTileByID(layout, tileOrSwID)
	return gid
}

// CountVisibleTiles 返回当前所有分组中可见磁贴的总数（包含文件夹内子项）。
func CountVisibleTiles(layout Layout) int {
	total := 0
	for _, g := range layout.Groups {
		for _, t := range g.Tiles {
			if t.IsFolder() {
				total += len(t.Children)
			} else {
				total++
			}
		}
	}
	return total
}

// FilterTiles 在所有分组与文件夹中按关键词筛选匹配的磁贴（支持基础应用和快捷启动预设）。
func FilterTiles(layout Layout, managedByID map[string]model.Software, query string, displayNameFn func(model.Software) string) []TileConfig {
	q := strings.ToLower(strings.TrimSpace(query))
	var out []TileConfig
	matchSingle := func(t TileConfig) {
		sw, ok := managedByID[t.SoftwareID]
		if !ok {
			return
		}
		if q == "" {
			out = append(out, t)
			return
		}
		disp := sw.Name
		if displayNameFn != nil {
			disp = displayNameFn(sw)
		}
		exeBase := filepath.Base(sw.ExecutablePath)
		if strings.Contains(strings.ToLower(t.Name), q) ||
			strings.Contains(strings.ToLower(disp), q) ||
			strings.Contains(strings.ToLower(sw.Name), q) ||
			strings.Contains(strings.ToLower(exeBase), q) ||
			strings.Contains(strings.ToLower(t.Target), q) {
			out = append(out, t)
			return
		}
		if t.IsPreset() {
			for _, pr := range sw.LaunchPresets {
				if pr.ID == t.PresetID {
					if strings.Contains(strings.ToLower(pr.Name), q) ||
						strings.Contains(strings.ToLower(pr.Args), q) {
						out = append(out, t)
					}
					break
				}
			}
		}
	}

	for _, g := range layout.Groups {
		for _, t := range g.Tiles {
			if t.IsFolder() {
				for _, ch := range t.Children {
					matchSingle(ch)
				}
				continue
			}
			matchSingle(t)
		}
	}
	return out
}

func newGroupID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err == nil {
		return "grp_" + hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("grp_%d", os.Getpid())
}

func newFolderID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err == nil {
		return "fld_" + hex.EncodeToString(b[:])
	}
	return fmt.Sprintf("fld_%d", os.Getpid())
}

// BatchPlacementMode 定义批量导入软件在启动器中的放置策略。
type BatchPlacementMode string

const (
	// PlacementNewGroup 按源目录名称新建（或复用同名）分组并放入其中。
	PlacementNewGroup BatchPlacementMode = "new_group"
	// PlacementDefaultGroup 放入默认分组。
	PlacementDefaultGroup BatchPlacementMode = "default_group"
	// PlacementHidden 暂不显示在启动器（加入 HiddenIDs）。
	PlacementHidden BatchPlacementMode = "hidden"
)

// PlaceSoftwareBatch 按指定策略批量排布一组软件的基础磁贴，并保持布局与隐藏列表幂等一致。
func PlaceSoftwareBatch(layout Layout, softwareIDs []string, mode BatchPlacementMode, groupTitle string, cols int) Layout {
	out := cloneLayout(layout)
	cols = NormalizeGridCols(cols)

	seenInput := make(map[string]struct{}, len(softwareIDs))
	ids := make([]string, 0, len(softwareIDs))
	for _, raw := range softwareIDs {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, dup := seenInput[id]; dup {
			continue
		}
		seenInput[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return out
	}

	removeFromGroup := func(g *TileGroup, targets map[string]struct{}) bool {
		changed := false
		kept := make([]TileConfig, 0, len(g.Tiles))
		for _, t := range g.Tiles {
			if t.IsFolder() {
				var rem []TileConfig
				for _, ch := range t.Children {
					if !ch.IsPreset() {
						if _, hit := targets[ch.SoftwareID]; hit {
							changed = true
							continue
						}
					}
					rem = append(rem, ch)
				}
				if len(rem) == 0 {
					continue
				}
				if len(rem) == 1 {
					last := rem[0]
					last.Size = t.Size
					last.X = t.X
					last.Y = t.Y
					last.HasPos = true
					kept = append(kept, last)
					continue
				}
				t.Children = rem
				kept = append(kept, t)
				continue
			}
			if !t.IsPreset() {
				if _, hit := targets[t.SoftwareID]; hit {
					changed = true
					continue
				}
			}
			kept = append(kept, t)
		}
		if changed {
			g.Tiles = CompactGroupVertical(kept, cols)
		}
		return changed
	}

	collectGroupBaseIDs := func(g TileGroup) map[string]struct{} {
		present := make(map[string]struct{})
		for _, t := range g.Tiles {
			if t.IsFolder() {
				for _, ch := range t.Children {
					if !ch.IsPreset() && ch.SoftwareID != "" {
						present[ch.SoftwareID] = struct{}{}
					}
				}
				continue
			}
			if !t.IsPreset() && t.SoftwareID != "" {
				present[t.SoftwareID] = struct{}{}
			}
		}
		return present
	}

	switch mode {
	case PlacementHidden:
		for gi := range out.Groups {
			removeFromGroup(&out.Groups[gi], seenInput)
		}
		for _, id := range ids {
			if !slices.Contains(out.HiddenIDs, id) {
				out.HiddenIDs = append(out.HiddenIDs, id)
			}
		}
		return out

	case PlacementNewGroup:
		trimmedTitle := strings.TrimSpace(groupTitle)
		if trimmedTitle != "" {
			out.HiddenIDs = slices.DeleteFunc(out.HiddenIDs, func(id string) bool {
				_, hit := seenInput[id]
				return hit
			})

			targetIdx := -1
			for i, g := range out.Groups {
				if strings.EqualFold(strings.TrimSpace(g.Title), trimmedTitle) {
					targetIdx = i
					break
				}
			}
			for gi := range out.Groups {
				if gi == targetIdx {
					continue
				}
				removeFromGroup(&out.Groups[gi], seenInput)
			}
			if targetIdx < 0 {
				out.Groups = append(out.Groups, TileGroup{
					ID:    newGroupID(),
					Title: trimmedTitle,
				})
				targetIdx = len(out.Groups) - 1
			}
			present := collectGroupBaseIDs(out.Groups[targetIdx])
			for _, id := range ids {
				if _, ok := present[id]; ok {
					continue
				}
				out.Groups[targetIdx].Tiles = append(out.Groups[targetIdx].Tiles, TileConfig{
					ID:         "tile_" + id,
					SoftwareID: id,
					Size:       TileSizeMedium,
					HasPos:     false,
				})
			}
			out.Groups[targetIdx].Tiles = ResolveGroupLayout(out.Groups[targetIdx].Tiles, cols)
			return out
		}
		fallthrough

	default: // PlacementDefaultGroup
		out.HiddenIDs = slices.DeleteFunc(out.HiddenIDs, func(id string) bool {
			_, hit := seenInput[id]
			return hit
		})
		if len(out.Groups) == 0 {
			out.Groups = []TileGroup{{ID: DefaultGroupID}}
		}
		presentAll := make(map[string]struct{})
		defaultIdx := -1
		for gi, g := range out.Groups {
			if g.ID == DefaultGroupID && defaultIdx < 0 {
				defaultIdx = gi
			}
			for id := range collectGroupBaseIDs(g) {
				presentAll[id] = struct{}{}
			}
		}
		if defaultIdx < 0 {
			defaultIdx = 0
		}
		for _, id := range ids {
			if _, ok := presentAll[id]; ok {
				continue
			}
			out.Groups[defaultIdx].Tiles = append(out.Groups[defaultIdx].Tiles, TileConfig{
				ID:         "tile_" + id,
				SoftwareID: id,
				Size:       TileSizeMedium,
				HasPos:     false,
			})
		}
		out.Groups[defaultIdx].Tiles = ResolveGroupLayout(out.Groups[defaultIdx].Tiles, cols)
		return out
	}
}

func normalizeIDList(ids []string) ([]string, map[string]struct{}) {
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, seen
}

func matchAnyTileID(t TileConfig, idSet map[string]struct{}) bool {
	for id := range idSet {
		if t.matchesID(id) {
			return true
		}
	}
	return false
}

// PlaceSoftwareInGroup 将指定软件批量移入指定 ID 的分组（同时取消隐藏；找不到目标组时回退默认分组）。
func PlaceSoftwareInGroup(layout Layout, softwareIDs []string, targetGroupID string, cols int) Layout {
	out := cloneLayout(layout)
	cols = NormalizeGridCols(cols)
	ids, idSet := normalizeIDList(softwareIDs)
	if len(ids) == 0 {
		return out
	}
	out.HiddenIDs = slices.DeleteFunc(out.HiddenIDs, func(id string) bool {
		_, hit := idSet[id]
		return hit
	})
	if len(out.Groups) == 0 {
		out.Groups = []TileGroup{{ID: DefaultGroupID}}
	}

	targetIdx := -1
	defaultIdx := -1
	for i, g := range out.Groups {
		if g.ID == targetGroupID {
			targetIdx = i
		}
		if g.ID == DefaultGroupID && defaultIdx < 0 {
			defaultIdx = i
		}
	}
	if targetIdx < 0 {
		if defaultIdx >= 0 {
			targetIdx = defaultIdx
		} else {
			targetIdx = 0
		}
	}

	// 从其他分组移除这些软件的基础磁贴
	for gi := range out.Groups {
		if gi == targetIdx {
			continue
		}
		changed := false
		kept := make([]TileConfig, 0, len(out.Groups[gi].Tiles))
		for _, t := range out.Groups[gi].Tiles {
			if t.IsFolder() {
				var rem []TileConfig
				for _, ch := range t.Children {
					if !ch.IsPreset() {
						if _, hit := idSet[ch.SoftwareID]; hit {
							changed = true
							continue
						}
					}
					rem = append(rem, ch)
				}
				if len(rem) == 0 {
					continue
				}
				if len(rem) == 1 {
					last := rem[0]
					last.Size = t.Size
					last.X = t.X
					last.Y = t.Y
					last.HasPos = true
					kept = append(kept, last)
					continue
				}
				t.Children = rem
				kept = append(kept, t)
				continue
			}
			if !t.IsPreset() {
				if _, hit := idSet[t.SoftwareID]; hit {
					changed = true
					continue
				}
			}
			kept = append(kept, t)
		}
		if changed {
			out.Groups[gi].Tiles = CompactGroupVertical(kept, cols)
		}
	}

	present := make(map[string]struct{})
	for _, t := range out.Groups[targetIdx].Tiles {
		if t.IsFolder() {
			for _, ch := range t.Children {
				if !ch.IsPreset() && ch.SoftwareID != "" {
					present[ch.SoftwareID] = struct{}{}
				}
			}
			continue
		}
		if !t.IsPreset() && t.SoftwareID != "" {
			present[t.SoftwareID] = struct{}{}
		}
	}
	for _, id := range ids {
		if _, ok := present[id]; ok {
			continue
		}
		out.Groups[targetIdx].Tiles = append(out.Groups[targetIdx].Tiles, TileConfig{
			ID:         "tile_" + id,
			SoftwareID: id,
			Size:       TileSizeMedium,
			HasPos:     false,
		})
	}
	out.Groups[targetIdx].Tiles = ResolveGroupLayout(out.Groups[targetIdx].Tiles, cols)
	return out
}

// MoveTilesToGroup 批量将指定顶层磁贴（含文件夹与快捷预设磁贴）移至目标分组。
func MoveTilesToGroup(layout Layout, tileIDs []string, targetGroupID string, cols int) Layout {
	out := cloneLayout(layout)
	cols = NormalizeGridCols(cols)
	ids, idSet := normalizeIDList(tileIDs)
	if len(ids) == 0 {
		return out
	}

	targetIdx := -1
	for i, g := range out.Groups {
		if g.ID == targetGroupID {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		return out
	}

	var moving []TileConfig
	for gi := range out.Groups {
		if gi == targetIdx {
			continue
		}
		changed := false
		kept := make([]TileConfig, 0, len(out.Groups[gi].Tiles))
		for _, t := range out.Groups[gi].Tiles {
			if matchAnyTileID(t, idSet) {
				cp := cloneTile(t)
				cp.HasPos = false
				moving = append(moving, cp)
				changed = true
				continue
			}
			kept = append(kept, t)
		}
		if changed {
			out.Groups[gi].Tiles = CompactGroupVertical(kept, cols)
		}
	}
	if len(moving) > 0 {
		out.Groups[targetIdx].Tiles = append(out.Groups[targetIdx].Tiles, moving...)
		out.Groups[targetIdx].Tiles = ResolveGroupLayout(out.Groups[targetIdx].Tiles, cols)
	}
	return out
}

// MoveTilesToNewGroup 查找同名分组或创建新分组，并将选中顶层磁贴全部移入。
func MoveTilesToNewGroup(layout Layout, tileIDs []string, groupTitle string, cols int) (Layout, TileGroup) {
	trimmed := strings.TrimSpace(groupTitle)
	if trimmed == "" {
		return cloneLayout(layout), TileGroup{}
	}
	out := cloneLayout(layout)
	targetIdx := -1
	for i, g := range out.Groups {
		if strings.EqualFold(strings.TrimSpace(g.Title), trimmed) {
			targetIdx = i
			break
		}
	}
	if targetIdx < 0 {
		out, grp := CreateGroup(out, trimmed)
		out = MoveTilesToGroup(out, tileIDs, grp.ID, cols)
		for _, g := range out.Groups {
			if g.ID == grp.ID {
				return out, g
			}
		}
		return out, grp
	}
	targetID := out.Groups[targetIdx].ID
	out = MoveTilesToGroup(out, tileIDs, targetID, cols)
	return out, out.Groups[targetIdx]
}

// SetTilesSize 批量调整指定顶层磁贴尺寸，并在所属分组内重新避让与收紧布局。
func SetTilesSize(layout Layout, tileIDs []string, size TileSize, cols int) Layout {
	out := cloneLayout(layout)
	cols = NormalizeGridCols(cols)
	norm := NormalizeTileSize(size)
	ids, idSet := normalizeIDList(tileIDs)
	if len(ids) == 0 {
		return out
	}

	for gi := range out.Groups {
		changed := false
		for ti := range out.Groups[gi].Tiles {
			t := &out.Groups[gi].Tiles[ti]
			if !matchAnyTileID(*t, idSet) {
				continue
			}
			targetSize := norm
			if t.IsFolder() && targetSize == TileSizeSmall {
				targetSize = TileSizeMedium
			}
			t.Size = targetSize
			t.HasPos = false
			changed = true
		}
		if changed {
			out.Groups[gi].Tiles = CompactGroupVertical(ResolveGroupLayout(out.Groups[gi].Tiles, cols), cols)
		}
	}
	return out
}

// SetTilesColor 批量更新指定顶层磁贴（含文件夹）的背景色。
func SetTilesColor(layout Layout, tileIDs []string, color string) Layout {
	out := cloneLayout(layout)
	norm := NormalizeTileColor(color)
	ids, idSet := normalizeIDList(tileIDs)
	if len(ids) == 0 {
		return out
	}
	for gi := range out.Groups {
		for ti := range out.Groups[gi].Tiles {
			if matchAnyTileID(out.Groups[gi].Tiles[ti], idSet) {
				out.Groups[gi].Tiles[ti].BgColor = norm
			}
		}
	}
	return out
}

// HideTiles 批量取消固定/隐藏指定顶层磁贴。
func HideTiles(layout Layout, tileIDs []string, cols int) Layout {
	out := cloneLayout(layout)
	cols = NormalizeGridCols(cols)
	ids, idSet := normalizeIDList(tileIDs)
	if len(ids) == 0 {
		return out
	}
	for gi := range out.Groups {
		changed := false
		kept := make([]TileConfig, 0, len(out.Groups[gi].Tiles))
		for _, t := range out.Groups[gi].Tiles {
			if matchAnyTileID(t, idSet) {
				changed = true
				if t.IsFolder() {
					for _, ch := range t.Children {
						if !ch.IsPreset() && ch.SoftwareID != "" && !slices.Contains(out.HiddenIDs, ch.SoftwareID) {
							out.HiddenIDs = append(out.HiddenIDs, ch.SoftwareID)
						}
					}
				} else if !t.IsPreset() && t.SoftwareID != "" && !slices.Contains(out.HiddenIDs, t.SoftwareID) {
					out.HiddenIDs = append(out.HiddenIDs, t.SoftwareID)
				}
				continue
			}
			kept = append(kept, t)
		}
		if changed {
			out.Groups[gi].Tiles = CompactGroupVertical(kept, cols)
		}
	}
	return out
}

// MergeTilesIntoFolder 将至少 2 个非文件夹顶层磁贴批量合并为一个新磁贴文件夹。
func MergeTilesIntoFolder(layout Layout, tileIDs []string, folderName string, cols int) Layout {
	out := cloneLayout(layout)
	cols = NormalizeGridCols(cols)
	ids, idSet := normalizeIDList(tileIDs)
	if len(ids) < 2 {
		return out
	}

	type hitPos struct {
		gi int
		ti int
	}
	var hits []hitPos
	for gi := range out.Groups {
		for ti, t := range out.Groups[gi].Tiles {
			if !t.IsFolder() && matchAnyTileID(t, idSet) {
				hits = append(hits, hitPos{gi: gi, ti: ti})
			}
		}
	}
	if len(hits) < 2 {
		return out
	}

	anchorPos := hits[0]
	anchor := out.Groups[anchorPos.gi].Tiles[anchorPos.ti]
	folderSize := NormalizeTileSize(anchor.Size)
	if folderSize == TileSizeSmall {
		folderSize = TileSizeMedium
	}

	children := make([]TileConfig, 0, len(hits))
	removeByGroup := make(map[int]map[int]bool)
	for idx, h := range hits {
		cp := cloneTile(out.Groups[h.gi].Tiles[h.ti])
		cp.Size = TileSizeSmall
		children = append(children, cp)
		if idx > 0 {
			if removeByGroup[h.gi] == nil {
				removeByGroup[h.gi] = make(map[int]bool)
			}
			removeByGroup[h.gi][h.ti] = true
		}
	}

	folderTile := TileConfig{
		ID:       newFolderID(),
		Name:     strings.TrimSpace(folderName),
		Size:     folderSize,
		X:        anchor.X,
		Y:        anchor.Y,
		HasPos:   true,
		BgColor:  anchor.BgColor,
		Children: children,
	}
	w, _ := TileSpan(folderTile.Size)
	if folderTile.X+w > cols {
		folderTile.X = max(0, cols-w)
	}
	out.Groups[anchorPos.gi].Tiles[anchorPos.ti] = folderTile

	for gi, idxMap := range removeByGroup {
		kept := make([]TileConfig, 0, len(out.Groups[gi].Tiles))
		for ti, t := range out.Groups[gi].Tiles {
			if idxMap[ti] {
				continue
			}
			kept = append(kept, t)
		}
		out.Groups[gi].Tiles = CompactGroupVertical(kept, cols)
	}

	reflowed, _, _ := PlaceAndReflow(out.Groups[anchorPos.gi].Tiles, folderTile.ID, folderTile.X, folderTile.Y, cols)
	out.Groups[anchorPos.gi].Tiles = CompactGroupVertical(reflowed, cols)
	return out
}
