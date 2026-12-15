package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"carrydock/internal/catalog"
	"carrydock/internal/i18n"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const catalogRenderLimit = 120

func (a *App) catalogUpdateCount() int {
	n := 0
	for _, it := range a.catalogItems {
		if it.UpdateAvailable {
			n++
		}
	}
	return n
}

func (a *App) hasEnabledCatalogSources() bool {
	for _, src := range a.catalogSources {
		if src.Enabled {
			return true
		}
	}
	return false
}

func (a *App) reloadCatalog() {
	if a.catalogSvc == nil {
		return
	}
	a.catalogLoading = true
	a.bumpCatalog()

	a.runAsync(func() {
		sources, srcErr := a.catalogSvc.ListSources()
		managed, _ := a.softwareSvc.LoadManagedSoftware()
		items, itemErr := a.catalogSvc.ListCatalogItems(managed)
		a.update(func() {
			a.catalogLoading = false
			if srcErr == nil {
				a.catalogSources = sources
			}
			if itemErr == nil {
				a.catalogItems = items
			}
			a.bumpCatalog()
		})
	})
}

func (a *App) syncCatalogSource(sourceID string) {
	if a.catalogSvc == nil || a.catalogSyncing {
		return
	}
	a.catalogSyncing = true
	a.bumpCatalog()
	tr := a.tr()

	a.runAsync(func() {
		cached, err := a.catalogSvc.SyncSource(context.Background(), sourceID)
		sources, _ := a.catalogSvc.ListSources()
		managed, _ := a.softwareSvc.LoadManagedSoftware()
		items, _ := a.catalogSvc.ListCatalogItems(managed)
		a.update(func() {
			a.catalogSyncing = false
			a.catalogSources = sources
			a.catalogItems = items
			a.bumpCatalog()
			if err != nil {
				a.logAndToastError(tr.Error, err)
				return
			}
			a.toast(tr.Success, i18n.Fmt(tr.CatalogSourceSyncDoneFmt, cached.SourceName, len(cached.Packages)))
		})
	})
}

func (a *App) syncAllCatalogSources() {
	if a.catalogSvc == nil || a.catalogSyncing {
		return
	}
	a.catalogSyncing = true
	a.bumpCatalog()
	tr := a.tr()

	a.runAsync(func() {
		errs := a.catalogSvc.SyncAllEnabled(context.Background())
		sources, _ := a.catalogSvc.ListSources()
		managed, _ := a.softwareSvc.LoadManagedSoftware()
		items, _ := a.catalogSvc.ListCatalogItems(managed)
		a.update(func() {
			a.catalogSyncing = false
			a.catalogSources = sources
			a.catalogItems = items
			a.bumpCatalog()
			if len(errs) > 0 {
				var firstErr error
				for _, e := range errs {
					firstErr = e
					break
				}
				a.logAndToastError(tr.Error, firstErr)
				return
			}
			a.toast(tr.Success, i18n.Fmt(tr.CatalogSourceSyncDoneFmt, tr.CatalogTitle, len(items)))
		})
	})
}

func (a *App) toggleCatalogSource(sourceID string, enabled bool, autoSync bool) {
	if a.catalogSvc == nil {
		return
	}
	a.runAsync(func() {
		_, err := a.catalogSvc.SetSourceEnabled(sourceID, enabled)
		sources, _ := a.catalogSvc.ListSources()
		managed, _ := a.softwareSvc.LoadManagedSoftware()
		items, _ := a.catalogSvc.ListCatalogItems(managed)
		a.update(func() {
			if err != nil {
				a.logAndToastError(a.tr().Error, err)
				return
			}
			a.catalogSources = sources
			a.catalogItems = items
			a.bumpCatalog()
			if enabled && autoSync {
				a.syncCatalogSource(sourceID)
			}
		})
	})
}

func (a *App) openCatalogImportPicker() {
	tr := a.tr()
	a.runAsync(func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.win,
			Title:  tr.CatalogImportFile,
			Filters: []mygo.FileFilter{
				{
					Name:       "Software Catalog / Manifest (*.cdpkg.json, *.json, *.sps, *.zip)",
					Extensions: []string{"json", "sps", "zip"},
				},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.update(func() {
			a.handleCatalogFilePath(paths[0])
		})
	})
}

// handleCatalogFilePath 识别单个本地清单或软件库包并拉起对应弹窗；若非软件库文件返回 false。
func (a *App) handleCatalogFilePath(filePath string) bool {
	det := catalog.DetectLocalFile(filePath)
	if det.Kind == catalog.DetectedNone {
		return false
	}
	if det.Err != nil {
		a.showInfo(a.tr().Error, det.Err.Error())
		return true
	}
	if det.IsPackage() && det.Package != nil {
		a.openCatalogPackageDetail("", det.SourceKind, *det.Package, nil)
		return true
	}
	if det.IsCatalogSource() {
		cp := det
		a.catalogDropDetected = &cp
		a.catalogDropSourceModalOpen.Set(true)
		a.bumpModal()
		return true
	}
	return false
}

func (a *App) filteredCatalogItems(query string) []catalog.CatalogListItem {
	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]catalog.CatalogListItem, 0, len(a.catalogItems))
	for _, it := range a.catalogItems {
		if a.catalogSourceFilter != "" && it.SourceID != a.catalogSourceFilter {
			continue
		}
		switch a.catalogFilter {
		case catalogFilterInstalled:
			if it.Installed == nil {
				continue
			}
		case catalogFilterUpdates:
			if !it.UpdateAvailable {
				continue
			}
		case catalogFilterPortable:
			if it.Entry.CompatStatus != "" && it.Entry.CompatStatus != catalog.CompatStatusFull {
				continue
			}
		}
		if q != "" {
			matched := strings.Contains(strings.ToLower(it.Entry.Name), q) ||
				strings.Contains(strings.ToLower(it.Entry.ID), q) ||
				strings.Contains(strings.ToLower(it.Entry.Summary), q)
			if !matched {
				for _, tag := range it.Entry.Tags {
					if strings.Contains(strings.ToLower(tag), q) {
						matched = true
						break
					}
				}
			}
			if !matched {
				for _, cat := range it.Entry.Categories {
					if strings.Contains(strings.ToLower(cat), q) {
						matched = true
						break
					}
				}
			}
			if !matched {
				continue
			}
		}
		out = append(out, it)
	}
	return out
}

func (a *App) catalogView() {
	p := palette()
	tr := a.tr()

	ui.Column().Key("page-catalog").
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16, 20), s.Gap(12)).
		OnFileDrop(func(files []string) {
			if len(files) > 0 && a.handleCatalogFilePath(files[0]) {
				return
			}
			a.handleDroppedPaths(files)
		}).
		Children(func() {
			// 顶部标题与操作栏
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(tr.CatalogTitle).Style(s.FontSize(20), s.FontWeight(s.Bold))
					ui.Text(tr.CatalogSubtitle).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
				ui.Button(tr.CatalogImportFile).Key("cat-import-btn").OnClick(func() {
					a.openCatalogImportPicker()
				})
				ui.Button(tr.CatalogManageSources).Key("cat-sources-btn").OnClick(func() {
					a.catalogSourcesModalOpen.Set(true)
					a.bumpModal()
				})
				ui.Dynamic(func() {
					_ = a.catalogRev.Get()
					label := tr.CatalogSyncBtn
					if a.catalogSyncing {
						label = tr.CatalogSyncing
					}
					ui.PrimaryButton(label).Key("cat-sync-btn").
						Disabled(a.catalogSyncing || !a.hasEnabledCatalogSources()).
						OnClick(func() {
							a.syncAllCatalogSources()
						})
				})
			})

			// 搜索与筛选栏
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				var sfEl ui.Element
				ui.SearchField(a.catalogSearch).
					Placeholder(tr.CatalogSearchPlaceholder).
					Key("cat-search").
					Label(tr.CatalogSearchPlaceholder).
					Style(s.Grow(1)).Ref(&sfEl)
				ui.Watch(a.catalogFocusSearchSeq.Get, func(v, _ uint64) {
					if v > 0 {
						sfEl.Focus()
					}
				})
			})

			// 源筛选 + 状态筛选胶囊
			ui.Dynamic(func() {
				_ = a.catalogRev.Get()
				var installedCnt, updatesCnt, portableCnt int
				for _, it := range a.catalogItems {
					if a.catalogSourceFilter != "" && it.SourceID != a.catalogSourceFilter {
						continue
					}
					if it.Installed != nil {
						installedCnt++
					}
					if it.UpdateAvailable {
						updatesCnt++
					}
					if it.Entry.CompatStatus == "" || it.Entry.CompatStatus == catalog.CompatStatusFull {
						portableCnt++
					}
				}
				allCnt := 0
				for _, it := range a.catalogItems {
					if a.catalogSourceFilter == "" || it.SourceID == a.catalogSourceFilter {
						allCnt++
					}
				}

				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					filterChip("cat-filter-all", tr.CatalogFilterAll, allCnt, a.catalogFilter == catalogFilterAll).OnClick(func() {
						a.catalogFilter = catalogFilterAll
						a.bumpCatalog()
					})
					filterChip("cat-filter-installed", tr.CatalogFilterInstalled, installedCnt, a.catalogFilter == catalogFilterInstalled).OnClick(func() {
						a.catalogFilter = catalogFilterInstalled
						a.bumpCatalog()
					})
					filterChip("cat-filter-updates", tr.CatalogFilterUpdates, updatesCnt, a.catalogFilter == catalogFilterUpdates).OnClick(func() {
						a.catalogFilter = catalogFilterUpdates
						a.bumpCatalog()
					})
					filterChip("cat-filter-portable", tr.CatalogFilterPortable, portableCnt, a.catalogFilter == catalogFilterPortable).OnClick(func() {
						a.catalogFilter = catalogFilterPortable
						a.bumpCatalog()
					})

					// 源切换下拉（有多个启用源时显示）
					var enabledSources []catalog.SourceConfig
					for _, src := range a.catalogSources {
						if src.Enabled {
							enabledSources = append(enabledSources, src)
						}
					}
					if len(enabledSources) > 1 {
						ui.Spacer()
						labels := make([]string, 0, len(enabledSources)+1)
						ids := make([]string, 0, len(enabledSources)+1)
						labels = append(labels, tr.CatalogSourceAll)
						ids = append(ids, "")
						curLabel := tr.CatalogSourceAll
						for _, src := range enabledSources {
							labels = append(labels, src.Name)
							ids = append(ids, src.ID)
							if src.ID == a.catalogSourceFilter {
								curLabel = src.Name
							}
						}
						selSig := ui.NewSignal(curLabel)
						ui.Select(selSig, labels).Key("cat-source-sel").Style(s.Width(180)).OnChange(func() {
							chosen := selSig.Peek()
							if idx := slices.Index(labels, chosen); idx >= 0 {
								a.catalogSourceFilter = ids[idx]
								a.bumpCatalog()
							}
						})
					}
				})
			})

			// 主列表区
			ui.ScrollView().Key("cat-scroll").TrackScroll(a.catalogScrollState).
				Style(s.Grow(1), s.MinHeight(0)).
				Children(func() {
					ui.Dynamic(func() {
						_ = a.catalogRev.Get()
						query := a.catalogSearch.Get()

						if !a.hasEnabledCatalogSources() && len(a.catalogItems) == 0 {
							ui.Column().Style(
								s.Width(s.Fill), s.Padding(36, 24), s.Gap(12),
								s.Align(s.Center), s.Justify(s.Center),
								s.Background(p.card), s.Radius(12),
								s.BorderWidth(1), s.BorderColor(p.cardBorder),
							).Children(func() {
								ui.Icon(iconPackage).Style(s.FontSize(36), s.TextColor(s.Palette.Accent))
								ui.Text(tr.CatalogEmptyTitle).Style(s.FontSize(16), s.FontWeight(s.Bold))
								ui.Text(tr.CatalogEmptyDesc).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
								ui.Row().Style(s.Gap(10), s.Padding(6, 0, 0, 0)).Children(func() {
									ui.PrimaryButton(tr.CatalogEnableScoopMain).Key("cat-empty-enable-scoop").OnClick(func() {
										a.toggleCatalogSource(catalog.PresetScoopMainID, true, true)
									})
									ui.Button(tr.CatalogManageSources).Key("cat-empty-sources").OnClick(func() {
										a.catalogSourcesModalOpen.Set(true)
										a.bumpModal()
									})
									ui.Button(tr.CatalogImportFile).Key("cat-empty-import").OnClick(func() {
										a.openCatalogImportPicker()
									})
								})
							})
							return
						}

						items := a.filteredCatalogItems(query)
						if len(items) == 0 {
							ui.Column().Style(
								s.Width(s.Fill), s.Padding(32, 20), s.Gap(8),
								s.Align(s.Center), s.Justify(s.Center),
							).Children(func() {
								ui.Text(tr.CatalogNoMatch).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
							})
							return
						}

						total := len(items)
						if len(items) > catalogRenderLimit {
							items = items[:catalogRenderLimit]
						}

						ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(0, 0, 12, 0)).Children(func() {
							for _, item := range items {
								it := item
								a.catalogItemRowView(it)
							}
							if total > catalogRenderLimit {
								ui.Text(fmt.Sprintf("已显示前 %d / %d 条结果，请输入更精确的关键词缩小范围", catalogRenderLimit, total)).
									Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Padding(6, 4))
							}
						})
					})
				})
		})
}

func (a *App) catalogItemRowView(it catalog.CatalogListItem) {
	p := palette()
	tr := a.tr()

	row := ui.ButtonBase().Key("cat-row-"+it.SourceID+"-"+it.Entry.ID).
		Style(
			s.Width(s.Fill), s.Padding(12, 14), s.Radius(10),
			s.Background(p.card),
			s.BorderWidth(1), s.BorderColor(p.cardBorder),
			s.Hover(s.Background(p.cardHover)),
			s.Cursor(s.CursorPointer),
		).
		OnClick(func() {
			a.openCatalogItemDetail(it)
		})

	row.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Text(it.Entry.Name).Style(s.FontSize(14), s.FontWeight(s.Bold), s.SingleLine(true))
					if it.Entry.Version != "" {
						versionPillBadge("v"+it.Entry.Version, it.Entry.Version)
					}
					pillBadge(it.SourceName, p.subtleBg, s.Palette.TextMuted)
					switch it.Entry.CompatStatus {
					case catalog.CompatStatusPartial:
						pillBadge(tr.CatalogBadgePartial, p.warningTint, s.Palette.Warning)
					case catalog.CompatStatusUnsupported:
						pillBadge(tr.CatalogBadgeUnsupported, p.dangerTint, s.Palette.Danger)
					}
					if it.UpdateAvailable {
						pillBadge(i18n.Fmt(tr.CatalogBadgeUpdateFmt, it.InstalledVersion, it.Entry.Version), p.accentTint, s.Palette.Accent)
					} else if it.Installed != nil && it.MissingVersionMeta {
						pillBadgeWithTip(tr.CatalogBadgeInstalledNoVersion, p.warningTint, s.Palette.Warning, tr.CatalogVersionUntrackedHint)
					} else if it.Installed != nil {
						pillBadge(tr.CatalogBadgeInstalled, p.successTint, s.Palette.Success)
					}
				})
				summary := strings.TrimSpace(it.Entry.Summary)
				if summary == "" {
					summary = it.Entry.ID
				}
				ui.Text(summary).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			})
			ui.Icon(iconDownload).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
		})
	})
}
