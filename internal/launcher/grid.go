package launcher

import (
	"math"
	"sort"
)

const (
	// DefaultGridCols 为 Windows 10 开始菜单分组的标准基础列数（6 列）。
	DefaultGridCols = 6
	// TileUnit 为 1x1 基准单元格边长（48px）。
	TileUnit = float32(48)
	// TileGap 为磁贴之间的标准间距（4px）。
	TileGap = float32(4)
)

// PlacedTile 表示完成二维网格装箱排布后的单个磁贴位置与跨度（用于搜索结果自动装箱）。
type PlacedTile struct {
	Tile    TileConfig
	Col     int
	Row     int
	ColSpan int
	RowSpan int
}

// Direction 表示键盘空间导航方向。
type Direction uint8

const (
	DirUp Direction = iota
	DirDown
	DirLeft
	DirRight
)

// NavItem 表示用于空间键盘导航的已布局磁贴边界矩形（坐标相对启动器面板内容区）。
type NavItem struct {
	TileID     string
	X, Y, W, H float32
}

// TileSpan 返回给定磁贴尺寸所占的 (列跨度, 行跨度)。
// 小(1x1) / 中(2x2) / 宽(4x2) / 大(4x4)。
func TileSpan(size TileSize) (cols, rows int) {
	switch NormalizeTileSize(size) {
	case TileSizeSmall:
		return 1, 1
	case TileSizeWide:
		return 4, 2
	case TileSizeLarge:
		return 4, 4
	default:
		return 2, 2
	}
}

type occupancyGrid struct {
	cols int
	rows [][]bool
}

func newOccupancyGrid(cols int) *occupancyGrid {
	return &occupancyGrid{cols: cols}
}

func (g *occupancyGrid) ensure(needRows int) {
	for len(g.rows) < needRows {
		g.rows = append(g.rows, make([]bool, g.cols))
	}
}

func (g *occupancyGrid) canPlace(x, y, w, h int) bool {
	if x < 0 || y < 0 || x+w > g.cols {
		return false
	}
	g.ensure(y + h)
	for dy := 0; dy < h; dy++ {
		for dx := 0; dx < w; dx++ {
			if g.rows[y+dy][x+dx] {
				return false
			}
		}
	}
	return true
}

func (g *occupancyGrid) mark(x, y, w, h int) {
	g.ensure(y + h)
	for dy := 0; dy < h; dy++ {
		for dx := 0; dx < w; dx++ {
			g.rows[y+dy][x+dx] = true
		}
	}
}

func clampPos(x, y, w, cols int) (int, int) {
	if w > cols {
		w = cols
	}
	if x < 0 {
		x = 0
	}
	if x+w > cols {
		x = cols - w
	}
	if y < 0 {
		y = 0
	}
	return x, y
}

// findReflowSlot 在占用网格中寻找放置 (w, h) 磁贴的最佳避让位置：
// 优先原位 (prefX, prefY)；其次在同一行向右侧避让；再向下逐行寻找距离 prefX 最近的空位。
func (g *occupancyGrid) findReflowSlot(prefX, prefY, w, h int) (int, int) {
	prefX, prefY = clampPos(prefX, prefY, w, g.cols)
	if g.canPlace(prefX, prefY, w, h) {
		return prefX, prefY
	}
	// 同行优先向右避让
	for x := prefX + 1; x <= g.cols-w; x++ {
		if g.canPlace(x, prefY, w, h) {
			return x, prefY
		}
	}
	// 向下逐行查找最靠近 prefX 的可用空位
	for y := prefY + 1; ; y++ {
		bestX := -1
		bestDist := g.cols + 1
		for x := 0; x <= g.cols-w; x++ {
			if g.canPlace(x, y, w, h) {
				dist := x - prefX
				if dist < 0 {
					dist = -dist
				}
				if dist < bestDist {
					bestDist = dist
					bestX = x
				}
			}
		}
		if bestX >= 0 {
			return bestX, y
		}
	}
}

func (g *occupancyGrid) findFirstFit(w, h int) (int, int) {
	if w > g.cols {
		w = g.cols
	}
	for y := 0; ; y++ {
		for x := 0; x <= g.cols-w; x++ {
			if g.canPlace(x, y, w, h) {
				return x, y
			}
		}
	}
}

// ResolveGroupLayout 解析并校准分组内所有磁贴的显式 (X, Y) 坐标：
// 1. 先按 (Y, X) 顺序落位所有已有坐标的磁贴，自动避让任何列越界或重叠；
// 2. 再为新追加的磁贴（HasPos=false）寻找首个可用的二维空位；
// 3. 垂直收紧完全空闲的空行，使分组保持紧凑。
func ResolveGroupLayout(tiles []TileConfig, cols int) []TileConfig {
	cols = NormalizeGridCols(cols)
	if len(tiles) == 0 {
		return nil
	}

	type indexedTile struct {
		idx  int
		tile TileConfig
	}
	var positioned []indexedTile
	var unpositioned []indexedTile
	for i, t := range tiles {
		cp := cloneTile(t)
		cp.Size = NormalizeTileSize(cp.Size)
		if cp.HasPos {
			positioned = append(positioned, indexedTile{idx: i, tile: cp})
		} else {
			unpositioned = append(unpositioned, indexedTile{idx: i, tile: cp})
		}
	}

	sort.SliceStable(positioned, func(i, j int) bool {
		if positioned[i].tile.Y != positioned[j].tile.Y {
			return positioned[i].tile.Y < positioned[j].tile.Y
		}
		if positioned[i].tile.X != positioned[j].tile.X {
			return positioned[i].tile.X < positioned[j].tile.X
		}
		return positioned[i].idx < positioned[j].idx
	})

	occ := newOccupancyGrid(cols)
	out := make([]TileConfig, 0, len(tiles))
	for _, it := range positioned {
		t := it.tile
		w, h := TileSpan(t.Size)
		nx, ny := occ.findReflowSlot(t.X, t.Y, w, h)
		occ.mark(nx, ny, w, h)
		t.X = nx
		t.Y = ny
		t.HasPos = true
		out = append(out, t)
	}

	for _, it := range unpositioned {
		t := it.tile
		w, h := TileSpan(t.Size)
		nx, ny := occ.findFirstFit(w, h)
		occ.mark(nx, ny, w, h)
		t.X = nx
		t.Y = ny
		t.HasPos = true
		out = append(out, t)
	}

	return CompactGroupVertical(out, cols)
}

// PlaceAndReflow 将 pinnedID 对应的磁贴锁定在 (targetX, targetY)（经网格边界裁剪），
// 其余磁贴按原位置优先、碰撞自动向右/向下避让的原则重排，确保零重叠。
// 返回重排后的磁贴列表与 pinnedID 最终落定的 (placedX, placedY)。
func PlaceAndReflow(tiles []TileConfig, pinnedID string, targetX, targetY, cols int) ([]TileConfig, int, int) {
	cols = NormalizeGridCols(cols)
	if len(tiles) == 0 {
		return nil, 0, 0
	}

	pinnedIdx := -1
	for i, t := range tiles {
		if t.matchesID(pinnedID) {
			pinnedIdx = i
			break
		}
	}
	if pinnedIdx < 0 {
		return ResolveGroupLayout(tiles, cols), 0, 0
	}

	pinned := cloneTile(tiles[pinnedIdx])
	pinned.Size = NormalizeTileSize(pinned.Size)
	pw, ph := TileSpan(pinned.Size)
	px, py := clampPos(targetX, targetY, pw, cols)
	pinned.X = px
	pinned.Y = py
	pinned.HasPos = true

	occ := newOccupancyGrid(cols)
	occ.mark(px, py, pw, ph)

	type indexedTile struct {
		idx  int
		tile TileConfig
	}
	others := make([]indexedTile, 0, len(tiles)-1)
	for i, t := range tiles {
		if i == pinnedIdx {
			continue
		}
		cp := cloneTile(t)
		cp.Size = NormalizeTileSize(cp.Size)
		others = append(others, indexedTile{idx: i, tile: cp})
	}
	sort.SliceStable(others, func(i, j int) bool {
		if others[i].tile.Y != others[j].tile.Y {
			return others[i].tile.Y < others[j].tile.Y
		}
		if others[i].tile.X != others[j].tile.X {
			return others[i].tile.X < others[j].tile.X
		}
		return others[i].idx < others[j].idx
	})

	out := make([]TileConfig, 0, len(tiles))
	out = append(out, pinned)
	for _, it := range others {
		t := it.tile
		w, h := TileSpan(t.Size)
		nx, ny := occ.findReflowSlot(t.X, t.Y, w, h)
		occ.mark(nx, ny, w, h)
		t.X = nx
		t.Y = ny
		t.HasPos = true
		out = append(out, t)
	}

	sortTilesReadingOrder(out)
	return out, px, py
}

// CompactGroupVertical 消除分组网格中整行空闲的水平空带并允许无遮挡磁贴向上吸附，同时维持左右排版结构。
func CompactGroupVertical(tiles []TileConfig, cols int) []TileConfig {
	cols = NormalizeGridCols(cols)
	if len(tiles) == 0 {
		return nil
	}
	out := make([]TileConfig, len(tiles))
	for i, t := range tiles {
		out[i] = cloneTile(t)
	}
	sortTilesReadingOrder(out)

	occ := newOccupancyGrid(cols)
	for i := range out {
		w, h := TileSpan(out[i].Size)
		x, _ := clampPos(out[i].X, out[i].Y, w, cols)
		y := out[i].Y
		if y < 0 {
			y = 0
		}
		// 仅当上方一整格位置完全空闲且无碰撞时向上收拢
		for y > 0 && occ.canPlace(x, y-1, w, h) {
			y--
		}
		if !occ.canPlace(x, y, w, h) {
			x, y = occ.findReflowSlot(x, y, w, h)
		}
		occ.mark(x, y, w, h)
		out[i].X = x
		out[i].Y = y
		out[i].HasPos = true
	}
	sortTilesReadingOrder(out)
	return out
}

func sortTilesReadingOrder(tiles []TileConfig) {
	sort.SliceStable(tiles, func(i, j int) bool {
		if tiles[i].Y != tiles[j].Y {
			return tiles[i].Y < tiles[j].Y
		}
		return tiles[i].X < tiles[j].X
	})
}

// GroupGridRows 返回分组所有磁贴占据的总网格行数。
func GroupGridRows(tiles []TileConfig) int {
	maxRow := 0
	for _, t := range tiles {
		_, h := TileSpan(t.Size)
		if t.Y+h > maxRow {
			maxRow = t.Y + h
		}
	}
	return maxRow
}

// PackTiles 使用行优先首适应二维占用网格对磁贴切片进行紧凑装箱排布（主要用于搜索结果视图）。
func PackTiles(tiles []TileConfig, cols int) ([]PlacedTile, int) {
	cols = NormalizeGridCols(cols)
	if len(tiles) == 0 {
		return nil, 0
	}
	occ := newOccupancyGrid(cols)
	placed := make([]PlacedTile, 0, len(tiles))
	maxRow := 0
	for _, t := range tiles {
		w, h := TileSpan(t.Size)
		if w > cols {
			w = cols
		}
		x, y := occ.findFirstFit(w, h)
		occ.mark(x, y, w, h)
		placed = append(placed, PlacedTile{
			Tile:    t,
			Col:     x,
			Row:     y,
			ColSpan: w,
			RowSpan: h,
		})
		if y+h > maxRow {
			maxRow = y + h
		}
	}
	return placed, maxRow
}

// TilePixelRect 根据网格坐标与跨度计算像素级定位与尺寸。
func TilePixelRect(col, row, colSpan, rowSpan int, unit, gap float32) (x, y, w, h float32) {
	x = float32(col) * (unit + gap)
	y = float32(row) * (unit + gap)
	w = float32(colSpan)*unit + float32(colSpan-1)*gap
	h = float32(rowSpan)*unit + float32(rowSpan-1)*gap
	return x, y, w, h
}

// TileRect 计算 PlacedTile 在面板中的像素坐标与宽高。
func TileRect(pt PlacedTile, unit, gap float32) (x, y, w, h float32) {
	return TilePixelRect(pt.Col, pt.Row, pt.ColSpan, pt.RowSpan, unit, gap)
}

// GridPixelSize 计算指定行列数与单位格尺寸对应容器的总宽高。
func GridPixelSize(cols, rows int, unit, gap float32) (w, h float32) {
	if cols > 0 {
		w = float32(cols)*unit + float32(cols-1)*gap
	}
	if rows > 0 {
		h = float32(rows)*unit + float32(rows-1)*gap
	}
	return w, h
}

// NavigateSpatial 在多尺寸磁贴及跨分组布局中按方向寻找下一个最贴合的选中磁贴 ID。
func NavigateSpatial(items []NavItem, currentID string, dir Direction) string {
	if len(items) == 0 {
		return ""
	}
	curIdx := -1
	for i, it := range items {
		if it.TileID == currentID {
			curIdx = i
			break
		}
	}
	if curIdx < 0 {
		return items[0].TileID
	}

	cur := items[curIdx]
	curCX := cur.X + cur.W/2
	curCY := cur.Y + cur.H/2

	switch dir {
	case DirLeft, DirRight:
		bestIdx := -1
		bestScore := float64(math.MaxFloat64)
		for i, cand := range items {
			if i == curIdx {
				continue
			}
			candCX := cand.X + cand.W/2
			candCY := cand.Y + cand.H/2
			if dir == DirLeft && candCX >= curCX-1 {
				continue
			}
			if dir == DirRight && candCX <= curCX+1 {
				continue
			}
			overlapY := min(cur.Y+cur.H, cand.Y+cand.H) - max(cur.Y, cand.Y)
			if overlapY <= 0 {
				continue
			}
			dx := math.Abs(float64(candCX - curCX))
			dy := math.Abs(float64(candCY - curCY))
			score := dx + dy*0.35
			if score < bestScore {
				bestScore = score
				bestIdx = i
			}
		}
		if bestIdx >= 0 {
			return items[bestIdx].TileID
		}
		if dir == DirLeft {
			if curIdx > 0 {
				return items[curIdx-1].TileID
			}
			return items[0].TileID
		}
		if curIdx+1 < len(items) {
			return items[curIdx+1].TileID
		}
		return items[len(items)-1].TileID

	case DirUp, DirDown:
		bestIdx := -1
		bestScore := float64(math.MaxFloat64)
		for i, cand := range items {
			if i == curIdx {
				continue
			}
			candCX := cand.X + cand.W/2
			candCY := cand.Y + cand.H/2
			if dir == DirUp && candCY >= curCY-1 {
				continue
			}
			if dir == DirDown && candCY <= curCY+1 {
				continue
			}
			dy := math.Abs(float64(candCY - curCY))
			dx := math.Abs(float64(candCX - curCX))
			score := dy + dx*1.8
			if score < bestScore {
				bestScore = score
				bestIdx = i
			}
		}
		if bestIdx >= 0 {
			return items[bestIdx].TileID
		}
		return currentID
	}

	return currentID
}

// ComputeGroupColumns 根据面板可用宽度、单组网格宽度与列间距计算可并排展示的分组列数（至少为 1）。
func ComputeGroupColumns(availW, gridW, colGap float32) int {
	if gridW <= 0 || availW <= 0 {
		return 1
	}
	cols := int((availW + colGap) / (gridW + colGap))
	if cols < 1 {
		return 1
	}
	return cols
}

// DistributeGroupsToColumns 按瀑布流（最短列优先）将分组索引分配到多列，
// 使同列内较短分组下方自动由后续分组补齐，避免被邻列较高分组拖出大块空白。
func DistributeGroupsToColumns(groups []TileGroup, numCols int, estimateHeight func(TileGroup) float32) [][]int {
	if len(groups) == 0 {
		return nil
	}
	if numCols < 1 {
		numCols = 1
	}
	if numCols > len(groups) {
		numCols = len(groups)
	}
	columns := make([][]int, numCols)
	colHeights := make([]float32, numCols)
	for i, g := range groups {
		bestCol := 0
		for c := 1; c < numCols; c++ {
			if colHeights[c] < colHeights[bestCol] {
				bestCol = c
			}
		}
		columns[bestCol] = append(columns[bestCol], i)
		h := float32(120)
		if estimateHeight != nil {
			h = estimateHeight(g)
		}
		colHeights[bestCol] += h + 20
	}
	return columns
}
