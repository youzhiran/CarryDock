package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"carrydock/internal/archive"
	"carrydock/internal/model"
	"carrydock/internal/software"
	"carrydock/internal/winutil"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) reloadArchives() {
	a.archiveLoading = true
	a.archiveNotConfigured = false
	a.bumpArchive()

	a.runAsync(func() {
		items, err := a.softwareSvc.ListArchivesForManager(true)
		if errors.Is(err, software.ErrInstallPathNotConfigured) {
			a.update(func() {
				a.archiveLoading = false
				a.archiveNotConfigured = true
				a.archives = nil
				a.backups = nil
				a.linkedPaths = make(map[string]bool)
				a.linkedSoftware = make(map[string]model.Software)
				a.bumpArchive()
			})
			return
		}
		if err != nil {
			a.update(func() {
				a.archiveLoading = false
				a.logAndToastError(a.tr().Error, err)
				a.bumpArchive()
			})
			return
		}

		managed, _ := a.softwareSvc.LoadManagedSoftware()
		linked := make(map[string]bool)
		linkedSw := make(map[string]model.Software)
		for _, m := range managed {
			if m.ArchivePath != "" {
				k := normalizePathKey(m.ArchivePath)
				linked[k] = true
				linkedSw[k] = m
			}
			if m.BackupPath != "" {
				k := normalizePathKey(m.BackupPath)
				linked[k] = true
				linkedSw[k] = m
			}
		}

		allowedExts := a.settingsSvc.GetExecutableExtensions()
		var archives, backups []model.Software
		for _, it := range items {
			it.ExecutablePath = resolveArchiveExePath(it, linkedSw, managed, allowedExts, true)
			if it.IsBackupArchive {
				backups = append(backups, it)
			} else {
				archives = append(archives, it)
			}
		}
		sort.Slice(archives, func(i, j int) bool {
			return strings.ToLower(archives[i].Name) < strings.ToLower(archives[j].Name)
		})
		sort.Slice(backups, func(i, j int) bool {
			return strings.ToLower(backups[i].Name) > strings.ToLower(backups[j].Name)
		})

		a.update(func() {
			a.archiveLoading = false
			a.archives = archives
			a.backups = backups
			a.linkedPaths = linked
			a.linkedSoftware = linkedSw
			a.bumpArchive()
		})
	})
}

func normalizePathKey(p string) string {
	clean := filepath.Clean(strings.TrimSpace(p))
	if abs, err := filepath.Abs(clean); err == nil {
		clean = abs
	}
	return strings.ToLower(clean)
}

func (a *App) isArchiveLinked(archivePath string) bool {
	k := normalizePathKey(archivePath)
	if a.linkedPaths[k] {
		return true
	}
	_, ok := a.linkedSoftware[k]
	return ok
}

func isExecutableArchiveFile(filePath string, allowedExts []string) bool {
	if filePath == "" || archive.DetectFormat(filePath) != archive.FormatUnknown {
		return false
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(filePath)), ".")
	return ext != "" && (slices.Contains(allowedExts, ext) || ext == "exe" || ext == "ico" || ext == "lnk")
}

// resolveArchiveExePath 为归档或备份条目解析用于提取软件图标的可执行文件路径。
func resolveArchiveExePath(
	item model.Software,
	linkedSw map[string]model.Software,
	managed []model.Software,
	allowedExts []string,
	checkDisk bool,
) string {
	existsOK := func(p string) bool {
		if p == "" {
			return false
		}
		if !checkDisk {
			return true
		}
		info, err := os.Stat(p)
		return err == nil && !info.IsDir()
	}

	// 1. 直接关联的已托管软件主程序
	if sw, ok := linkedSw[normalizePathKey(item.ArchivePath)]; ok && existsOK(sw.ExecutablePath) {
		return sw.ExecutablePath
	}

	// 2. 独立可执行文件归档本身（如单文件 .exe）
	if isExecutableArchiveFile(item.ArchivePath, allowedExts) && existsOK(item.ArchivePath) {
		return item.ArchivePath
	}

	// 3. 按名称匹配已托管软件（使未关联的历史时间戳备份或同名归档也能显示对应软件图标）
	if item.IsBackupArchive {
		lowerName := strings.ToLower(item.Name)
		bestLen := 0
		bestExe := ""
		for _, m := range managed {
			if !existsOK(m.ExecutablePath) {
				continue
			}
			var prefixes []string
			if san := software.SanitizeSoftwareName(m.Name); san != "" {
				prefixes = append(prefixes, strings.ToLower(san)+"-")
			}
			if m.InstallPath != "" {
				if baseSan := software.SanitizeSoftwareName(filepath.Base(m.InstallPath)); baseSan != "" {
					prefixes = append(prefixes, strings.ToLower(baseSan)+"-")
				}
			}
			for _, prefix := range prefixes {
				if strings.HasPrefix(lowerName, prefix) && len(prefix) > bestLen {
					bestLen = len(prefix)
					bestExe = m.ExecutablePath
				}
			}
		}
		return bestExe
	}

	stem := strings.ToLower(archive.StripArchiveExtension(item.ArchivePath))
	if stem != "" {
		for _, m := range managed {
			if !existsOK(m.ExecutablePath) {
				continue
			}
			if strings.ToLower(software.SanitizeSoftwareName(m.Name)) == stem {
				return m.ExecutablePath
			}
			if m.InstallPath != "" && strings.ToLower(filepath.Base(m.InstallPath)) == stem {
				return m.ExecutablePath
			}
		}
	}
	return ""
}

func (a *App) archiveIconExePath(item model.Software, isBackup bool) string {
	if item.ExecutablePath != "" {
		return item.ExecutablePath
	}
	item.IsBackupArchive = isBackup
	return resolveArchiveExePath(item, a.linkedSoftware, a.managed, a.settingsSvc.GetExecutableExtensions(), false)
}

func (a *App) filteredArchives(items []model.Software, search string, filter archiveFilterMode) []model.Software {
	q := strings.ToLower(strings.TrimSpace(search))
	if filter == "" {
		filter = archiveFilterAll
	}
	out := make([]model.Software, 0, len(items))
	for _, it := range items {
		isLinked := a.isArchiveLinked(it.ArchivePath)
		switch filter {
		case archiveFilterLinked:
			if !isLinked {
				continue
			}
		case archiveFilterUnlinked:
			if isLinked {
				continue
			}
		}
		if q != "" &&
			!strings.Contains(strings.ToLower(it.Name), q) &&
			!strings.Contains(strings.ToLower(it.ArchivePath), q) {
			continue
		}
		out = append(out, it)
	}
	return out
}

func (a *App) countLinkedArchives(items []model.Software) (linked, unlinked int) {
	for _, it := range items {
		if a.isArchiveLinked(it.ArchivePath) {
			linked++
		} else {
			unlinked++
		}
	}
	return linked, unlinked
}

func (a *App) archiveView() {
	a.archiveCollectionView(false)
}

func (a *App) backupView() {
	a.archiveCollectionView(true)
}

func (a *App) archiveCollectionView(isBackup bool) {
	p := palette()
	tr := a.tr()

	getItems := func() []model.Software {
		if isBackup {
			return a.backups
		}
		return a.archives
	}
	searchSig := a.archiveSearch
	filter := &a.archiveFilter
	focusSeq := a.archiveFocusFindSeq
	scrollState := a.archiveScrollState
	keyPrefix := "arch"
	title := tr.ArchiveTitle
	searchPlaceholder := tr.ArchiveSearchPlaceholder
	emptyIcon := iconArchive
	emptyTitle := tr.ArchiveNoArchiveFiles
	emptyHint := tr.ArchiveNoArchiveHint
	if isBackup {
		searchSig = a.backupSearch
		filter = &a.backupFilter
		focusSeq = a.backupFocusFindSeq
		scrollState = a.backupScrollState
		keyPrefix = "bak"
		title = tr.BackupTitle
		searchPlaceholder = tr.BackupSearchPlaceholder
		emptyIcon = iconRestore
		emptyTitle = tr.ArchiveNoBackupFiles
		emptyHint = tr.BackupNoBackupHint
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20, 24), s.Gap(14)).Children(func() {
		// 顶部标题与操作栏
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text(title).Style(s.FontSize(22), s.FontWeight(s.Bold), s.SingleLine(true))
			ui.Show(func() bool {
				_ = a.archiveRev.Get()
				return len(getItems()) > 0
			}, func() {
				ui.Badge(func() string {
					_ = a.archiveRev.Get()
					return fmt.Sprintf("%d", len(getItems()))
				}).Style(s.Background(p.subtleBg), s.TextColor(s.Palette.Text))
			})
			ui.Spacer()

			iconButton(keyPrefix+"-refresh", iconRefresh, tr.Refresh, false, false, nil).OnClick(func() {
				a.reloadArchives()
			})
			if !isBackup {
				ui.Button(tr.ArchiveOpenArchiveDir).Key("arch-open-dir").OnClick(func() {
					if root, err := a.softwareSvc.ResolveArchiveDirectoryPath(); err == nil {
						a.openDirectoryAsync(root)
					} else {
						a.showInfo(tr.HomeInstallDirNotConfig, tr.HomeInstallDirNotConfigMsg)
					}
				})
			} else {
				ui.Button(tr.ArchiveOpenBackupDir).Key("bak-open-dir").OnClick(func() {
					if dir, err := a.softwareSvc.ResolveBackupDirectoryPath(); err == nil {
						a.openDirectoryAsync(dir)
					} else {
						a.showInfo(tr.HomeInstallDirNotConfig, tr.HomeInstallDirNotConfigMsg)
					}
				})
				ui.PrimaryButton("").Key("bak-create-backup").Children(func() {
					ui.Icon(iconPlus).Style(s.FontSize(14))
					ui.Text(tr.ArchiveCreateBackup).Style(s.SingleLine(true))
				}).OnClick(func() {
					a.openCreateBackupModal()
				})
			}
		})

		// 搜索与筛选栏（搜索框独立挂载，输入不失焦）
		ui.Show(func() bool {
			_ = a.archiveRev.Get()
			return !a.archiveLoading && !a.archiveNotConfigured && len(getItems()) > 0
		}, func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
				var sfEl ui.Element
				ui.SearchField(searchSig).
					Placeholder(searchPlaceholder).Key(keyPrefix + "-search").
					Label(searchPlaceholder).Style(s.Width(240)).Ref(&sfEl)
				ui.Watch(focusSeq.Get, func(v, _ uint64) {
					if v > 0 {
						sfEl.Focus()
					}
				})

				ui.Spacer()
				ui.Dynamic(func() {
					_ = a.archiveRev.Get()
					items := getItems()
					curFilter := *filter
					if curFilter == "" {
						curFilter = archiveFilterAll
					}
					linkedCount, unlinkedCount := a.countLinkedArchives(items)
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						filterChip(keyPrefix+"-filter-all", tr.FilterAll, len(items), curFilter == archiveFilterAll).OnClick(func() {
							*filter = archiveFilterAll
							a.bumpArchive()
						})
						filterChip(keyPrefix+"-filter-linked", tr.FilterLinked, linkedCount, curFilter == archiveFilterLinked).OnClick(func() {
							*filter = archiveFilterLinked
							a.bumpArchive()
						})
						filterChip(keyPrefix+"-filter-unlinked", tr.FilterUnlinked, unlinkedCount, curFilter == archiveFilterUnlinked).OnClick(func() {
							*filter = archiveFilterUnlinked
							a.bumpArchive()
						})
					})
				})
			})
		})

		// 主内容区
		ui.Dynamic(func() {
			_ = a.archiveRev.Get()
			q := searchSig.Get()
			items := getItems()
			curFilter := *filter
			if curFilter == "" {
				curFilter = archiveFilterAll
			}

			switch {
			case a.archiveLoading:
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
					ui.Spinner().Style(s.Width(28), s.Height(28))
					ui.Text(tr.Loading).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
				})

			case a.archiveNotConfigured:
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(24)).Children(func() {
					ui.Column().Style(
						s.MaxWidth(440), s.Padding(32, 36), s.Gap(12), s.Radius(14),
						s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.cardBorder),
						s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 12, Spread: 0, Color: p.shadow}),
						s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						ui.Box().Style(s.Width(60), s.Height(60), s.Radius(16), s.Background(p.accentTint), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Icon(emptyIcon).Style(s.FontSize(28), s.TextColor(s.Palette.Accent))
						})
						ui.Text(tr.HomeConfigureInstallFirst).Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextAlign(s.Center))
						ui.Row().Style(s.Padding(4, 0, 0, 0)).Children(func() {
							ui.PrimaryButton(tr.HomeGoToSettings).OnClick(func() {
								a.requestNavigate(pageSettings)
							})
						})
					})
				})

			case len(items) == 0:
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(24)).Children(func() {
					ui.Column().Style(
						s.MaxWidth(440), s.Padding(32, 36), s.Gap(12), s.Radius(14),
						s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.cardBorder),
						s.Shadow(s.BoxShadow{X: 0, Y: 2, Blur: 12, Spread: 0, Color: p.shadow}),
						s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						ui.Box().Style(s.Width(60), s.Height(60), s.Radius(16), s.Background(p.subtleBg), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Icon(emptyIcon).Style(s.FontSize(28), s.TextColor(s.Palette.TextMuted))
						})
						ui.Text(emptyTitle).Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextAlign(s.Center))
						if emptyHint != "" {
							ui.Text(emptyHint).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
						}
						if isBackup {
							ui.Row().Style(s.Padding(4, 0, 0, 0)).Children(func() {
								ui.PrimaryButton(tr.ArchiveCreateBackup).Key("bak-empty-create").OnClick(func() {
									a.openCreateBackupModal()
								})
							})
						}
					})
				})

			default:
				filtered := a.filteredArchives(items, q, curFilter)
				hasFilter := strings.TrimSpace(q) != "" || curFilter != archiveFilterAll

				if hasFilter && len(filtered) == 0 {
					emptySearchView(tr.NoMatchingResults, tr.NoMatchingResultsHint, tr.ClearFilter, func() {
						searchSig.Set("")
						*filter = archiveFilterAll
						a.bumpArchive()
					})
					return
				}

				ui.ScrollView().Key(keyPrefix + "-scroll").TrackScroll(scrollState).Style(s.Grow(1)).Children(func() {
					ui.Column().Style(s.Gap(8), s.Padding(2, 4, 16, 0)).Children(func() {
						for i := range filtered {
							a.archiveFileRow(filtered[i], isBackup)
						}
					})
				})
			}
		})
	})
}

func (a *App) archiveFileRow(item model.Software, isBackup bool) {
	p := palette()
	tr := a.tr()
	isLinked := a.isArchiveLinked(item.ArchivePath)

	row := ui.Row().Key("arch-row-"+item.ArchivePath).Group().Style(
		s.Padding(12, 16), s.Radius(11),
		s.Background(p.card), s.BorderWidth(1), s.BorderColor(p.cardBorder),
		s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 4, Spread: 0, Color: p.shadow}),
		s.Gap(14), s.Align(s.Center),
		s.Hover(s.Background(p.cardHover), s.BorderColor(p.borderStrong)),
	)
	row.Children(func() {
		left := ui.Row().Key("arch-reveal-"+item.ArchivePath).
			Style(s.Grow(1), s.MinWidth(0), s.Gap(12), s.Align(s.Center), s.Cursor(s.CursorPointer)).
			Tooltip(tr.ArchiveRevealInExplorer).
			OnClick(func() {
				a.revealInExplorerAsync(item.ArchivePath, false)
			})
		left.Children(func() {
			a.renderArchiveItemIcon(item, isBackup)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Row().Style(s.Gap(8), s.MinWidth(0), s.Align(s.Center)).Children(func() {
					ui.Text(item.Name).Style(s.FontSize(14), s.FontWeight(s.Bold), s.SingleLine(true), s.MinWidth(0))
					if isLinked {
						pillBadge(tr.ArchiveLinked, p.successTint, s.Palette.Success)
					} else {
						pillBadge(tr.FilterUnlinked, p.subtleBg, s.Palette.TextMuted)
					}
				})
				ui.Text(item.ArchivePath).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0)).TruncateMiddle()
			})
		})

		// 右侧操作：还原 / 手动关联 / 删除
		ui.Row().Style(s.Gap(6), s.NoShrink(true), s.Align(s.Center)).Children(func() {
			iconButton("arch-restore-"+item.ArchivePath, iconRefresh, tr.ArchiveRestore, false, false, nil).OnClick(func() {
				a.runAddFile(item.ArchivePath, true)
			})
			var linkColor *s.Color
			if isLinked {
				green := s.Palette.Success
				linkColor = &green
			}
			iconButton("arch-link-"+item.ArchivePath, iconLink, tr.ArchiveManualLink, false, false, linkColor).OnClick(func() {
				a.openManualLinkModal(item, isBackup)
			})
			iconButton("arch-del-"+item.ArchivePath, iconTrash, tr.Delete, false, true, nil).OnClick(func() {
				a.deleteTarget = item
				a.deleteIsArchiveMgr = true
				a.deleteIsBackup = isBackup
				a.deleteModalOpen.Set(true)
				a.bumpModal()
			})
		})
	})
}

// renderArchiveItemIcon 渲染归档/备份条目图标，并在右下角叠加归档或备份小角标。
func (a *App) renderArchiveItemIcon(item model.Software, isBackup bool) {
	p := palette()

	ui.Box().Style(s.Width(44), s.Height(44), s.NoShrink(true)).Children(func() {
		ui.Box().Style(s.Width(40), s.Height(40), s.Radius(10), s.Background(p.subtleBg), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			exePath := a.archiveIconExePath(item, isBackup)
			if exePath != "" {
				ui.Dynamic(func() {
					_ = a.metaRev.Get()
					meta := a.ensureExeMeta(exePath)
					switch {
					case meta != nil && meta.loading:
						ui.Spinner().Style(s.Width(16), s.Height(16))
					case meta != nil && meta.icon != nil:
						ui.Image(meta.icon).Fit(ui.Contain).Style(s.Width(28), s.Height(28), s.NoShrink(true))
					default:
						ui.Icon(iconAppDefault).Style(s.FontSize(22), s.TextColor(s.Palette.TextMuted))
					}
				})
			} else {
				ui.Icon(iconAppDefault).Style(s.FontSize(22), s.TextColor(s.Palette.TextMuted))
			}
		})

		// 右下角不透明小角标 + 卡片底色描边隔离，避免下方软件图标透色
		badgeIcon := iconArchive
		badgeBg := s.LightDark(s.Hex("#64748b"), s.Hex("#4b5563"))
		if isBackup {
			badgeIcon = iconRestore
			badgeBg = s.Palette.Accent
		}
		badgeFg := s.Hex("#ffffff")

		ui.Box().Style(
			s.Width(18), s.Height(18), s.Radius(99), s.Position(s.Absolute), s.Bottom(0), s.Right(0),
			s.Background(badgeBg), s.BorderWidth(1.5), s.BorderColor(p.card),
			s.GroupHover(s.BorderColor(p.cardHover)),
			s.Shadow(s.BoxShadow{X: 0, Y: 1, Blur: 2, Spread: 0, Color: p.shadow}),
			s.Align(s.Center), s.Justify(s.Center),
		).PassThrough(true).Children(func() {
			ui.Icon(badgeIcon).Style(s.FontSize(10), s.TextColor(badgeFg))
		})
	})
}

func (a *App) openManualLinkModal(item model.Software, isBackup bool) {
	tr := a.tr()
	allManaged, err := a.softwareSvc.LoadManagedSoftware()
	if err != nil {
		a.showInfo(tr.Error, err.Error())
		return
	}
	managed := make([]model.Software, 0, len(allManaged))
	for _, m := range allManaged {
		if !m.IsExternal {
			managed = append(managed, m)
		}
	}
	if len(managed) == 0 {
		a.showInfo(tr.ArchiveNoAvailableSw, tr.ArchiveNoAvailableSwHint)
		return
	}
	a.linkTarget = item
	a.linkIsBackup = isBackup
	a.linkCurrentlyLinked = false
	a.linkManaged = managed
	a.linkNameToID = make(map[string]string, len(managed))
	selected := ""

	for i, m := range managed {
		label := fmt.Sprintf("%s (%s)", m.Name, filepath.Base(m.InstallPath))
		if _, dup := a.linkNameToID[label]; dup {
			label = fmt.Sprintf("%s #%d", label, i+1)
		}
		a.linkNameToID[label] = m.ID
		if winutil.SamePath(m.ArchivePath, item.ArchivePath) || winutil.SamePath(m.BackupPath, item.ArchivePath) {
			selected = label
			a.linkCurrentlyLinked = true
		}
		if selected == "" && i == 0 {
			selected = label
		}
	}
	a.linkSelectedName.Set(selected)
	a.linkModalOpen.Set(true)
	a.bumpModal()
}

func (a *App) openCreateBackupModal() {
	tr := a.tr()
	allManaged, err := a.softwareSvc.LoadManagedSoftware()
	if err != nil {
		a.showInfo(tr.Error, err.Error())
		return
	}
	managed := make([]model.Software, 0, len(allManaged))
	for _, m := range allManaged {
		if !m.IsExternal {
			managed = append(managed, m)
		}
	}
	if len(managed) == 0 {
		a.showInfo(tr.ArchiveNoAvailableSw, tr.ArchiveNoAvailableSwHint)
		return
	}
	a.backupManaged = managed
	a.backupNameToID = make(map[string]string, len(managed))
	selected := ""
	for i, m := range managed {
		label := fmt.Sprintf("%s (%s)", m.Name, filepath.Base(m.InstallPath))
		if _, dup := a.backupNameToID[label]; dup {
			label = fmt.Sprintf("%s #%d", label, i+1)
		}
		a.backupNameToID[label] = m.ID
		if i == 0 {
			selected = label
		}
	}
	a.backupSelectedName.Set(selected)
	a.backupModalOpen.Set(true)
	a.bumpModal()
}
