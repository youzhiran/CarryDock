package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"carrydock/internal/catalog"
	"carrydock/internal/i18n"
	"carrydock/internal/model"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) catalogModalsView() {
	a.catalogDetailModalView()
	a.catalogSourcesModalView()
	a.catalogDropSourceModalView()
	a.catalogBundleModalView()
}

func (a *App) cancelCatalogDetailSizeProbe() {
	if a.catalogDetailSizeCancel != nil {
		a.catalogDetailSizeCancel()
		a.catalogDetailSizeCancel = nil
	}
	a.catalogDetailSizeProbing.Set(false)
}

func (a *App) cancelCatalogDetailLoad() {
	if a.catalogDetailCancel != nil {
		a.catalogDetailCancel()
		a.catalogDetailCancel = nil
	}
	a.cancelCatalogDetailSizeProbe()
}

func (a *App) applyProbedCatalogItemSize(sourceID, pkgID string, size int64) {
	if size <= 0 || strings.TrimSpace(pkgID) == "" {
		return
	}
	changed := false
	for i := range a.catalogItems {
		it := &a.catalogItems[i]
		if !strings.EqualFold(it.Entry.ID, pkgID) {
			continue
		}
		if sourceID != "" && it.SourceID != sourceID {
			continue
		}
		if it.Size <= 0 {
			it.Size = size
			changed = true
		}
	}
	if changed {
		a.bumpCatalog()
	}
}

func (a *App) refreshCatalogDetailSize(arch string) {
	a.catalogDetailSizeReqSeq++
	reqSeq := a.catalogDetailSizeReqSeq
	a.cancelCatalogDetailSizeProbe()

	pkg := a.catalogDetailPkg
	if pkg == nil {
		a.catalogDetailSize.Set(0)
		return
	}

	targetArch := strings.TrimSpace(arch)
	if targetArch == "" {
		targetArch = strings.TrimSpace(a.catalogDetailArch.Peek())
	}
	if targetArch == "" {
		targetArch = catalog.HostArch()
	}

	resolvedArch, grp, ok := pkg.ResolveArtifact(targetArch)
	if !ok || len(grp.Files) == 0 {
		a.catalogDetailSize.Set(0)
		return
	}

	// 1. 优先检查清单是否完整声明了文件大小
	allDeclared := true
	var declaredTotal int64
	for _, f := range grp.Files {
		if f.Size <= 0 {
			allDeclared = false
			break
		}
		declaredTotal += f.Size
	}
	if allDeclared && declaredTotal > 0 {
		a.catalogDetailSize.Set(declaredTotal)
		a.applyProbedCatalogItemSize(a.catalogDetailSourceID, pkg.ID, declaredTotal)
		return
	}

	// 2. 查询本地体积缓存或已安装归档体积
	sourceID := a.catalogDetailSourceID
	if cached := a.catalogSvc.GetCachedPackageSize(sourceID, pkg.ID, pkg.Version, resolvedArch); cached > 0 {
		a.catalogDetailSize.Set(cached)
		a.applyProbedCatalogItemSize(sourceID, pkg.ID, cached)
		return
	}
	if a.catalogDetailInstalled != nil && strings.TrimSpace(a.catalogDetailInstalled.ArchivePath) != "" {
		if info, err := os.Stat(a.catalogDetailInstalled.ArchivePath); err == nil && !info.IsDir() && info.Size() > 0 {
			a.catalogDetailSize.Set(info.Size())
			a.applyProbedCatalogItemSize(sourceID, pkg.ID, info.Size())
			return
		}
	}

	a.catalogDetailSize.Set(0)
	if pkg.EffectiveCompatStatus() == catalog.CompatStatusUnsupported {
		return
	}

	// 3. 后台按需轻量探测远程 Content-Length 并回填列表与缓存
	ctx, cancel := context.WithCancel(context.Background())
	a.catalogDetailSizeCancel = cancel
	a.catalogDetailSizeProbing.Set(true)
	pkgCopy := *pkg

	a.runAsync(func() {
		sz, err := a.catalogSvc.ProbePackageSize(ctx, sourceID, pkgCopy, targetArch)
		a.update(func() {
			if reqSeq != a.catalogDetailSizeReqSeq {
				return
			}
			a.catalogDetailSizeCancel = nil
			a.catalogDetailSizeProbing.Set(false)
			if err == nil && sz > 0 {
				a.catalogDetailSize.Set(sz)
				a.applyProbedCatalogItemSize(sourceID, pkgCopy.ID, sz)
			}
		})
	})
}

func (a *App) initCatalogDetailOptions(pkg *catalog.PackageManifest) {
	a.catalogDetailCustomName.Set("")
	a.catalogDetailRetainArchive.Set(a.settingsSvc.GetRetainCatalogArchives())
	a.catalogDetailBackupBeforeUpgrade.Set(false)
	a.catalogDetailIncludePre.Set(pkg != nil && pkg.Update != nil && pkg.Update.IncludePrerelease)
	if pkg != nil {
		if resolvedArch, _, ok := pkg.ResolveArtifact(catalog.HostArch()); ok {
			a.catalogDetailArch.Set(resolvedArch)
			return
		}
	}
	a.catalogDetailArch.Set("")
}

func (a *App) openCatalogItemDetail(it catalog.CatalogListItem) {
	a.catalogDetailReqSeq++
	reqSeq := a.catalogDetailReqSeq
	a.cancelCatalogDetailLoad()

	a.catalogDetailSourceID = it.SourceID
	a.catalogDetailSourceName = it.SourceName
	a.catalogDetailInstalled = it.Installed
	a.catalogDetailPkg = nil
	a.catalogDetailChecking = false
	a.catalogDetailErr = ""
	if !a.catalogInstalling {
		a.catalogInstallStatus.Set("")
		a.catalogInstallProgress.Set(0)
	}

	if it.Entry.Package != nil {
		cp := *it.Entry.Package
		if len(cp.Categories) == 0 && len(it.Entry.Categories) > 0 {
			cp.Categories = append([]string(nil), it.Entry.Categories...)
		}
		a.catalogDetailPkg = &cp
		a.initCatalogDetailOptions(&cp)
		a.catalogDetailLoading = false
		a.catalogDetailModalOpen.Set(true)
		a.refreshCatalogDetailSize("")
		a.bumpModal()
		return
	}

	a.initCatalogDetailOptions(nil)
	a.catalogDetailSize.Set(0)
	ctx, cancel := context.WithCancel(context.Background())
	a.catalogDetailCancel = cancel
	a.catalogDetailLoading = true
	a.catalogDetailModalOpen.Set(true)
	a.bumpModal()

	a.runAsync(func() {
		pkg, err := a.catalogSvc.ResolvePackage(ctx, it.SourceID, it.Entry)
		a.update(func() {
			if reqSeq != a.catalogDetailReqSeq || errors.Is(err, context.Canceled) {
				return
			}
			a.catalogDetailCancel = nil
			a.catalogDetailLoading = false
			if err != nil {
				a.catalogDetailErr = err.Error()
			} else {
				cp := pkg
				if len(cp.Categories) == 0 && len(it.Entry.Categories) > 0 {
					cp.Categories = append([]string(nil), it.Entry.Categories...)
				}
				a.catalogDetailPkg = &cp
				a.initCatalogDetailOptions(&cp)
				a.refreshCatalogDetailSize("")
			}
			a.bumpModal()
		})
	})
}

func (a *App) openCatalogPackageDetail(sourceID, sourceName string, pkg catalog.PackageManifest, installed *model.Software) {
	a.catalogDetailReqSeq++
	a.cancelCatalogDetailLoad()

	if installed == nil {
		for i := range a.managed {
			if a.managed[i].IsExternal {
				continue
			}
			if strings.EqualFold(a.managed[i].CatalogPackageID, pkg.ID) || strings.EqualFold(a.managed[i].Name, pkg.Name) {
				cp := a.managed[i]
				installed = &cp
				break
			}
		}
	}
	a.catalogDetailSourceID = sourceID
	a.catalogDetailSourceName = sourceName
	a.catalogDetailInstalled = installed
	cp := pkg
	a.catalogDetailPkg = &cp
	a.initCatalogDetailOptions(&cp)
	a.catalogDetailLoading = false
	a.catalogDetailChecking = false
	a.catalogDetailErr = ""
	if !a.catalogInstalling {
		a.catalogInstallStatus.Set("")
		a.catalogInstallProgress.Set(0)
	}
	a.catalogDetailModalOpen.Set(true)
	a.refreshCatalogDetailSize("")
	a.bumpModal()
}

func (a *App) startCatalogInstall(allowOverride bool) {
	if a.catalogDetailPkg == nil {
		return
	}
	pkg := *a.catalogDetailPkg
	retain := a.catalogDetailRetainArchive.Peek()
	item := catalogQueueItem{
		SourceID:            a.catalogDetailSourceID,
		SourceName:          a.catalogDetailSourceName,
		Entry:               catalog.CatalogEntry{ID: pkg.ID, Name: pkg.Name, Version: pkg.Version},
		Pkg:                 &pkg,
		Installed:           a.catalogDetailInstalled,
		AllowOverride:       allowOverride,
		FromDetail:          true,
		TargetArch:          strings.TrimSpace(a.catalogDetailArch.Peek()),
		CustomName:          strings.TrimSpace(a.catalogDetailCustomName.Peek()),
		RetainArchive:       &retain,
		BackupBeforeUpgrade: allowOverride && a.catalogDetailInstalled != nil && a.catalogDetailBackupBeforeUpgrade.Peek(),
	}
	if a.enqueueCatalogItem(item) && a.catalogQueueActive != nil && a.catalogQueueActive.key() != item.key() {
		a.toast(a.tr().Success, i18n.Fmt(a.tr().CatalogQueueEnqueuedFmt, 1))
	}
}

func (a *App) bindCatalogDetailMetadata() {
	if a.catalogDetailInstalled == nil || a.catalogDetailPkg == nil {
		return
	}
	sw := *a.catalogDetailInstalled
	pkg := *a.catalogDetailPkg
	sourceID := a.catalogDetailSourceID
	ver := strings.TrimSpace(pkg.Version)
	tr := a.tr()

	a.runAsync(func() {
		err := a.softwareSvc.BindCatalogMetadata(sw.ID, sourceID, pkg.ID, ver)
		a.update(func() {
			if err != nil {
				a.logAndToastError(tr.Error, err)
				return
			}
			if a.catalogDetailInstalled != nil && a.catalogDetailInstalled.ID == sw.ID {
				cp := *a.catalogDetailInstalled
				cp.CatalogSourceID = sourceID
				cp.CatalogPackageID = pkg.ID
				cp.CatalogVersion = ver
				a.catalogDetailInstalled = &cp
			}
			verLabel := ver
			if verLabel == "" {
				verLabel = pkg.ID
			} else {
				verLabel = "v" + verLabel
			}
			a.toast(tr.Success, i18n.Fmt(tr.CatalogBindVersionDoneFmt, sw.Name, verLabel))
			a.reloadHome()
			a.reloadCatalog()
			a.bumpModal()
		})
	})
}

func (a *App) cancelCatalogInstall() {
	a.cancelCatalogQueue(false)
}

func (a *App) checkCatalogPackageUpdate() {
	if a.catalogDetailPkg == nil || a.catalogDetailChecking {
		return
	}
	pkg := *a.catalogDetailPkg
	includePre := a.catalogDetailIncludePre.Peek()
	reqSeq := a.catalogDetailReqSeq
	a.catalogDetailChecking = true
	a.bumpModal()
	tr := a.tr()

	a.runAsync(func() {
		updated, hasUpdate, err := a.catalogSvc.CheckPackageUpdateWithOptions(context.Background(), pkg, includePre)
		a.update(func() {
			a.catalogDetailChecking = false
			if reqSeq != a.catalogDetailReqSeq {
				return
			}
			if err != nil {
				a.logAndToastError(tr.Error, err)
				a.bumpModal()
				return
			}
			if !hasUpdate || updated == nil {
				a.toast(tr.Success, tr.CatalogUpToDate)
				a.bumpModal()
				return
			}
			cp := *updated
			a.catalogDetailPkg = &cp
			if cp.HasAllHashes(catalog.HostArch()) {
				a.toast(tr.Success, i18n.Fmt(tr.CatalogUpdateFoundWithHashFmt, cp.Version))
			} else {
				a.toast(tr.Success, i18n.Fmt(tr.CatalogUpdateFoundFmt, cp.Version))
			}
			a.bumpModal()
		})
	})
}

func (a *App) checkStandaloneCatalogUpdates() {
	if a.catalogSvc == nil || a.catalogStandaloneChecking {
		return
	}
	a.catalogStandaloneChecking = true
	a.bumpCatalog()
	tr := a.tr()

	a.runAsync(func() {
		managed, _ := a.softwareSvc.LoadManagedSoftware()
		hits, errs := a.catalogSvc.CheckStandalonePackageUpdates(context.Background(), managed, a.settingsSvc.GetCheckPrereleaseUpdates())
		a.update(func() {
			a.catalogStandaloneChecking = false
			a.bumpCatalog()
			if len(hits) == 0 {
				if len(errs) > 0 {
					a.logAndToastError(tr.Error, errs[0])
					return
				}
				a.toast(tr.Success, tr.CatalogStandaloneUpdatesNone)
				return
			}
			queued := 0
			for _, hit := range hits {
				pkgCopy := hit.UpdatedManifest
				swCopy := hit.Software
				if a.enqueueCatalogItem(catalogQueueItem{
					SourceID:      hit.SourceID,
					SourceName:    "GitHub Release",
					Entry:         pkgCopy.ToCatalogEntry(true),
					Pkg:           &pkgCopy,
					Installed:     &swCopy,
					AllowOverride: true,
				}) {
					queued++
				}
			}
			if queued > 0 {
				a.toast(tr.Success, i18n.Fmt(tr.CatalogStandaloneUpdatesQueuedFmt, queued))
			}
		})
	})
}

// openSoftwareInCatalog 从主页已托管软件直达软件库对应条目并打开详情（若离线未命中则自动填入搜索框定位）。
func (a *App) openSoftwareInCatalog(sw model.Software) {
	if a.catalogSvc == nil || !a.setCatalogEnabled.Peek() {
		return
	}
	a.catalogFilter = catalogFilterAll
	a.catalogCategoryFilter = ""
	a.catalogSourceFilter = ""
	a.requestNavigate(pageCatalog)

	var best *catalog.CatalogListItem
	bestScore := -1
	for i := range a.catalogItems {
		it := &a.catalogItems[i]
		score := -1
		if sw.CatalogPackageID != "" && strings.EqualFold(it.Entry.ID, sw.CatalogPackageID) {
			if sw.CatalogSourceID != "" && strings.EqualFold(it.SourceID, sw.CatalogSourceID) {
				score = 3
			} else {
				score = 2
			}
		} else if it.Installed != nil && it.Installed.ID == sw.ID {
			score = 1
		}
		if score > bestScore {
			bestScore = score
			best = it
		}
	}

	if best != nil {
		a.bumpCatalog()
		a.openCatalogItemDetail(*best)
		return
	}

	q := strings.TrimSpace(sw.CatalogPackageID)
	if q == "" {
		q = strings.TrimSpace(sw.Name)
	}
	a.catalogSearch.Set(q)
	a.catalogAppliedQuery.Set(q)
	a.bumpCatalog()
	a.reloadCatalog()
}

func (a *App) exportCatalogPackage() {
	if a.catalogDetailPkg == nil {
		return
	}
	pkg := *a.catalogDetailPkg
	tr := a.tr()
	a.runAsync(func() {
		data, err := catalog.MarshalPackageJSON(pkg)
		if err != nil {
			a.update(func() { a.logAndToastError(tr.Error, err) })
			return
		}
		savePath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       tr.CatalogExportBtn,
			DefaultPath: pkg.ID + ".cdpkg.json",
			Filters: []mygo.FileFilter{
				{Name: "CarryDock Package Manifest (*.cdpkg.json)", Extensions: []string{"json"}},
			},
		})
		if err != nil || strings.TrimSpace(savePath) == "" {
			return
		}
		if err := os.WriteFile(savePath, data, 0o644); err != nil {
			a.update(func() { a.logAndToastError(tr.Error, err) })
			return
		}
		a.update(func() {
			a.toast(tr.Success, tr.CatalogExportSaved+": "+filepath.Base(savePath))
		})
	})
}

func (a *App) catalogDetailModalView() {
	c := ui.Current()
	sizeR := c.Size()
	p := palette()
	tr := a.tr()

	ui.Watch(a.catalogDetailModalOpen.Get, func(open, prev bool) {
		if prev && !open {
			a.catalogDetailReqSeq++
			a.catalogDetailSizeReqSeq++
			a.cancelCatalogDetailLoad()
		}
	})
	ui.Watch(a.catalogDetailArch.Get, func(cur, prev string) {
		if cur != prev && a.catalogDetailModalOpen.Peek() && a.catalogDetailPkg != nil {
			a.refreshCatalogDetailSize(cur)
		}
	})

	ui.Dialog(a.catalogDetailModalOpen, func(panel ui.Element) {
		panel.Key("modal-catalog-detail").Style(style.MaxWidth(700))

		widthAttr := style.Dynamic(func() style.Attr {
			winW := sizeR.Get().Width
			if winW <= 0 {
				winW = 1020
			}
			modalW := min(max(winW-120, 360), 620)
			return style.Width(modalW)
		})
		scrollMaxHAttr := style.Dynamic(func() style.Attr {
			winH := sizeR.Get().Height
			if winH <= 0 {
				winH = 720
			}
			return style.MaxHeight(min(max(winH-260, 200), 420))
		})

		ui.Dynamic(func() {
			_ = a.modalRev.Get()
			ui.Column().Style(widthAttr, style.MinWidth(0), style.Gap(12)).Children(func() {
				if a.catalogDetailLoading {
					ui.Row().Style(style.Gap(10), style.Align(style.Center), style.Padding(12, 4)).Children(func() {
						ui.Spinner().Style(style.Width(20), style.Height(20))
						ui.Text(tr.CatalogDetailTitle + "...").Style(style.FontSize(14))
					})
					return
				}
				if a.catalogDetailErr != "" {
					ui.Text(tr.Error).Style(style.FontSize(16), style.FontWeight(style.Bold))
					ui.Text(a.catalogDetailErr).Style(style.Width(style.Fill), style.FontSize(13), style.TextColor(style.Palette.Danger)).Selectable()
					ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
						ui.Button(tr.Close).OnClick(func() { a.catalogDetailModalOpen.Set(false) })
					})
					return
				}
				pkg := a.catalogDetailPkg
				if pkg == nil {
					return
				}

				// 标题与徽章
				ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
					ui.Text(pkg.Name).Style(style.FontSize(17), style.FontWeight(style.Bold))
					if pkg.Version != "" {
						versionPillBadge("v"+pkg.Version, pkg.Version)
					}
					if pkg.License != "" {
						pillBadge(pkg.License, p.subtleBg, style.Palette.TextMuted)
					}
					if a.catalogDetailSourceName != "" {
						pillBadge(a.catalogDetailSourceName, p.subtleBg, style.Palette.TextMuted)
					}
					for i, cat := range pkg.Categories {
						if i >= 3 {
							break
						}
						if lbl := catalogCategoryDisplayName(cat, tr); lbl != "" {
							pillBadge(lbl, p.subtleBg, style.Palette.TextMuted)
						}
					}
					ui.Dynamic(func() {
						sz := a.catalogDetailSize.Get()
						probing := a.catalogDetailSizeProbing.Get()
						if sz > 0 {
							pillBadge(i18n.Fmt(tr.CatalogDetailSizeFmt, formatBytes(sz)), p.subtleBg, style.Palette.TextMuted)
						} else if probing {
							pillBadge(tr.CatalogDetailSizeProbing, p.subtleBg, style.Palette.TextMuted)
						}
					})
					if a.catalogDetailInstalled != nil && strings.TrimSpace(a.catalogDetailInstalled.CatalogVersion) == "" {
						pillBadge(tr.CatalogBadgeInstalledNoVersion, p.warningTint, style.Palette.Warning)
					}
				})

				ui.ScrollView().Key("cat-detail-scroll").Style(style.Width(style.Fill), scrollMaxHAttr).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(0, 12, 4, 0), style.Gap(10)).Children(func() {
						if desc := strings.TrimSpace(pkg.Description); desc != "" {
							ui.Text(desc).Style(style.Width(style.Fill), style.FontSize(13), style.TextColor(style.Palette.TextMuted)).Selectable()
						}
						if pkg.Homepage != "" {
							if isSafeHTTPURL(pkg.Homepage) {
								ui.Link(pkg.Homepage, pkg.Homepage).Style(style.Width(style.Fill), style.FontSize(12))
							} else {
								ui.Text(pkg.Homepage).Style(style.Width(style.Fill), style.FontSize(12), style.TextColor(style.Palette.Accent)).Selectable()
							}
						}

						// 安全校验状态徽章条（随目标架构选择实时刷新）
						ui.Dynamic(func() {
							arch := strings.TrimSpace(a.catalogDetailArch.Get())
							if arch == "" {
								arch = catalog.HostArch()
							}
							ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Wrap(true)).Children(func() {
								if pkg.HasAllHashes(arch) {
									pillBadge(tr.CatalogHashVerified, p.successTint, style.Palette.Success)
								} else {
									pillBadge(tr.CatalogHashMissing, p.warningTint, style.Palette.Warning)
								}
								if pkg.HasPlainHTTPURL(arch) {
									pillBadge(tr.CatalogPlainHTTPWarn, p.warningTint, style.Palette.Warning)
								}
								if pkg.Launch.PortableData != nil && pkg.Launch.PortableData.Enabled {
									pillBadge(tr.CatalogPortablePresetOn, p.accentTint, style.Palette.Accent)
								}
							})
						})

						// 探测到新版本更新日志时使用内置 Markdown 渲染预览
						if relNotes := strings.TrimSpace(pkg.LatestReleaseNotes); relNotes != "" {
							ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(10, 12), style.Radius(8), style.Background(p.subtleBg), style.BorderWidth(1), style.BorderColor(p.cardBorder), style.Gap(6)).Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
									ui.Text(tr.CatalogReleaseNotesTitle).Style(style.FontSize(12), style.FontWeight(style.Bold))
									ui.Spacer()
									if isSafeHTTPURL(pkg.LatestReleaseURL) {
										ui.Link("GitHub Release", pkg.LatestReleaseURL).Style(style.FontSize(11))
									}
								})
								a.renderMarkdownLite("cat-rel-notes-"+pkg.ID+"-"+pkg.Version, relNotes)
							})
						}

						// 手工拖入纳管后按名称匹配但缺少软件库版本元数据时的明确提示（支持一键轻量绑定）
						if a.catalogDetailInstalled != nil && strings.TrimSpace(a.catalogDetailInstalled.CatalogVersion) == "" {
							ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(10, 12), style.Radius(8), style.Background(p.warningTint), style.Gap(6)).Children(func() {
								ui.Text(tr.CatalogVersionUntrackedTitle).Style(style.Width(style.Fill), style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(style.Palette.Warning))
								ui.Text(tr.CatalogVersionUntrackedDesc).Style(style.Width(style.Fill), style.FontSize(11), style.TextColor(style.Palette.TextMuted))
								bindLabel := tr.CatalogBindVersionBtn
								if strings.TrimSpace(pkg.Version) != "" {
									bindLabel = i18n.Fmt(tr.CatalogBindVersionBtnFmt, strings.TrimSpace(pkg.Version))
								}
								ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
									ui.Button(bindLabel).Key("cat-detail-bind-ver").OnClick(func() {
										a.bindCatalogDetailMetadata()
									})
								})
							})
						}

						// 兼容性/跳过脚本安全警告框
						if pkg.Compat != nil && (len(pkg.Compat.Warnings) > 0 || len(pkg.Compat.SkippedScripts) > 0) {
							bg := p.warningTint
							fg := style.Palette.Warning
							if pkg.EffectiveCompatStatus() == catalog.CompatStatusUnsupported {
								bg = p.dangerTint
								fg = style.Palette.Danger
							}
							ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(10, 12), style.Radius(8), style.Background(bg), style.Gap(6)).Children(func() {
								for _, w := range pkg.Compat.Warnings {
									ui.Text(w).Style(style.Width(style.Fill), style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(fg))
								}
								if len(pkg.Compat.SkippedScripts) > 0 {
									ui.Text(tr.CatalogScriptsWarnTitle).Style(style.Width(style.Fill), style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(fg))
									ui.Text(tr.CatalogScriptsWarnDesc).Style(style.Width(style.Fill), style.FontSize(11), style.TextColor(style.Palette.TextMuted))
									for _, sc := range pkg.Compat.SkippedScripts {
										ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(8, 10), style.Radius(6), style.Background(p.card)).Children(func() {
											ui.Text(fmt.Sprintf("[%s]\n%s", sc.Phase, sc.Script)).
												Style(style.Width(style.Fill), style.FontSize(11)).
												Selectable()
										})
									}
								}
							})
						}

						// 安装选项（架构切换、自定义名称、保留归档、升级前自动备份）
						if pkg.EffectiveCompatStatus() != catalog.CompatStatusUnsupported {
							availArchs := pkg.AvailableArchitectures()
							ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(10, 12), style.Radius(8), style.Background(p.subtleBg), style.Gap(8)).Children(func() {
								ui.Text(tr.CatalogInstallOptionsTitle).Style(style.FontSize(12), style.FontWeight(style.Bold))
								if len(availArchs) > 1 {
									ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
										ui.Text(tr.CatalogArchLabel).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
										ui.Select(a.catalogDetailArch, availArchs).Key("cat-detail-arch").Style(style.Width(130))
									})
								}
								if a.catalogDetailInstalled == nil {
									ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
										ui.Text(tr.CatalogCustomNameLabel).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted), style.NoShrink(true))
										ui.TextInput(a.catalogDetailCustomName).
											Placeholder(tr.CatalogCustomNamePlaceholder).
											Key("cat-detail-custom-name").
											Style(style.Grow(1), style.MinWidth(0))
									})
								}
								ui.Checkbox(a.catalogDetailRetainArchive, tr.CatalogRetainArchiveOpt).Key("cat-detail-retain-arch")
								if a.catalogDetailInstalled != nil {
									ui.Checkbox(a.catalogDetailBackupBeforeUpgrade, tr.CatalogBackupBeforeUpgradeOpt).Key("cat-detail-backup-before")
								}
								if pkg.Update != nil && strings.TrimSpace(pkg.Update.GitHubRelease) != "" {
									ui.Checkbox(a.catalogDetailIncludePre, tr.CatalogIncludePrereleaseOpt).Key("cat-detail-include-pre")
								}
							})
						}

						// 下载构建物列表（随所选架构实时刷新）
						ui.Dynamic(func() {
							arch := strings.TrimSpace(a.catalogDetailArch.Get())
							if arch == "" {
								arch = catalog.HostArch()
							}
							if resolvedArch, grp, ok := pkg.ResolveArtifact(arch); ok {
								ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(10, 12), style.Radius(8), style.Background(p.subtleBg), style.Gap(4)).Children(func() {
									ui.Text(fmt.Sprintf("%s (%s)", tr.CatalogArtifactsTitle, resolvedArch)).Style(style.FontSize(12), style.FontWeight(style.Bold))
									for _, f := range grp.Files {
										ui.Text(f.URL).Style(style.Width(style.Fill), style.FontSize(11), style.TextColor(style.Palette.TextMuted)).Selectable()
									}
								})
							}
						})

						// 升级保留白名单
						if len(pkg.Persist) > 0 {
							ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(10, 12), style.Radius(8), style.Background(p.subtleBg), style.Gap(4)).Children(func() {
								ui.Text(tr.CatalogPersistTitle).Style(style.FontSize(12), style.FontWeight(style.Bold))
								ui.Text(strings.Join(pkg.PersistPathStrings(), "  ·  ")).
									Style(style.Width(style.Fill), style.FontSize(12), style.TextColor(style.Palette.TextMuted)).Selectable()
							})
						}

						// 首次安装初始化项
						if len(pkg.FirstInstall) > 0 {
							items := make([]string, 0, len(pkg.FirstInstall))
							for _, fi := range pkg.FirstInstall {
								items = append(items, fmt.Sprintf("%s (%s)", fi.Path, fi.Kind))
							}
							ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(10, 12), style.Radius(8), style.Background(p.subtleBg), style.Gap(4)).Children(func() {
								ui.Text(tr.CatalogFirstInstallTitle).Style(style.FontSize(12), style.FontWeight(style.Bold))
								ui.Text(strings.Join(items, "  ·  ")).
									Style(style.Width(style.Fill), style.FontSize(12), style.TextColor(style.Palette.TextMuted))
							})
						}

						if notes := strings.TrimSpace(pkg.Notes); notes != "" {
							ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(10, 12), style.Radius(8), style.Background(p.subtleBg), style.Gap(4)).Children(func() {
								ui.Text(tr.CatalogNotesTitle).Style(style.FontSize(12), style.FontWeight(style.Bold))
								ui.Text(notes).Style(style.Width(style.Fill), style.FontSize(12), style.TextColor(style.Palette.TextMuted)).Selectable()
							})
						}
					})
				})

				isActivePkg := a.catalogInstalling && a.catalogQueueActive != nil &&
					a.catalogQueueActive.key() == strings.ToLower(a.catalogDetailSourceID+"/"+pkg.ID)

				// 下载与安装进度条（通过独立信号更新，避免每次进度回调重建整个弹窗）
				if isActivePkg {
					ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
						ui.ProgressBar(a.catalogInstallProgress)
						ui.Dynamic(func() {
							if status := a.catalogInstallStatus.Get(); status != "" {
								ui.Text(status).Style(style.Width(style.Fill), style.FontSize(12), style.TextColor(style.Palette.TextMuted))
							}
						})
					})
				}

				// 底部按钮栏
				ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center), style.Wrap(true)).Children(func() {
					ui.Button(tr.CatalogExportBtn).Key("cat-detail-export").
						Disabled(isActivePkg).
						OnClick(func() {
							a.exportCatalogPackage()
						})
					if pkg.Update != nil && strings.TrimSpace(pkg.Update.GitHubRelease) != "" {
						chkLabel := tr.CatalogCheckUpdateBtn
						if a.catalogDetailChecking {
							chkLabel = tr.CatalogCheckingUpdate
						}
						ui.Button(chkLabel).Key("cat-detail-check-update").
							Disabled(isActivePkg || a.catalogDetailChecking).
							OnClick(func() {
								a.checkCatalogPackageUpdate()
							})
					}
					if a.catalogDetailInstalled != nil && !isActivePkg {
						swCopy := *a.catalogDetailInstalled
						if swCopy.InstallExists && swCopy.ExecutablePath != "" {
							ui.Button(tr.CatalogRowActionLaunch).Key("cat-detail-launch").OnClick(func() {
								a.launchSoftware(swCopy, "")
							})
						}
						if swCopy.InstallPath != "" {
							ui.Button(tr.CatalogOpenFolderBtn).Key("cat-detail-open-dir").OnClick(func() {
								a.openSoftwareInstallDir(swCopy)
							})
						}
					}
					ui.Spacer()
					if isActivePkg {
						ui.Button(tr.CatalogHideToBackground).Key("cat-detail-bg").OnClick(func() {
							a.catalogDetailModalOpen.Set(false)
						})
						ui.Button(tr.Cancel).Key("cat-detail-cancel-dl").OnClick(func() {
							a.cancelCatalogInstall()
						})
					} else {
						ui.Button(tr.Close).Key("cat-detail-close").OnClick(func() {
							a.catalogDetailModalOpen.Set(false)
						})
						actionLabel := tr.CatalogInstallBtn
						allowOverride := false
						if a.catalogDetailInstalled != nil {
							actionLabel = tr.CatalogUpgradeBtn
							allowOverride = true
						}
						ui.PrimaryButton(actionLabel).Key("cat-detail-install").
							Disabled(pkg.EffectiveCompatStatus() == catalog.CompatStatusUnsupported).
							OnClick(func() {
								a.startCatalogInstall(allowOverride)
							})
					}
				})
			})
		})
	})
}

func formatCatalogSyncTime(rfc3339 string) string {
	raw := strings.TrimSpace(rfc3339)
	if raw == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return raw
	}
	return t.Local().Format("2006-01-02 15:04")
}

func (a *App) startEditCatalogSource(src catalog.SourceConfig) {
	a.catalogEditingSourceID = src.ID
	a.catalogNewSourceKind.Set(src.Kind)
	a.catalogNewSourceName.Set(src.Name)
	a.catalogNewSourceLoc.Set(src.Location)
	a.catalogNewSourceBranch.Set(src.Branch)
	a.bumpModal()
}

func (a *App) cancelEditCatalogSource() {
	a.catalogEditingSourceID = ""
	a.catalogNewSourceKind.Set(catalog.SourceKindNative)
	a.catalogNewSourceName.Set("")
	a.catalogNewSourceLoc.Set("")
	a.catalogNewSourceBranch.Set("")
	a.bumpModal()
}

func (a *App) catalogSourcesModalView() {
	c := ui.Current()
	sizeR := c.Size()
	p := palette()
	tr := a.tr()

	ui.Watch(a.catalogSourcesModalOpen.Get, func(open, prev bool) {
		if prev && !open && a.catalogEditingSourceID != "" {
			a.cancelEditCatalogSource()
		}
	})

	ui.Dialog(a.catalogSourcesModalOpen, func(panel ui.Element) {
		panel.Key("modal-catalog-sources").Style(style.MaxWidth(700))

		widthAttr := style.Dynamic(func() style.Attr {
			winW := sizeR.Get().Width
			if winW <= 0 {
				winW = 1020
			}
			modalW := min(max(winW-120, 360), 620)
			return style.Width(modalW)
		})
		scrollMaxHAttr := style.Dynamic(func() style.Attr {
			winH := sizeR.Get().Height
			if winH <= 0 {
				winH = 720
			}
			return style.MaxHeight(min(max(winH-220, 220), 460))
		})

		ui.Dynamic(func() {
			_ = a.catalogRev.Get()
			_ = a.modalRev.Get()

			ui.Column().Style(widthAttr, style.MinWidth(0), style.Gap(12)).Children(func() {
				ui.Text(tr.CatalogSourcesTitle).Style(style.FontSize(17), style.FontWeight(style.Bold))

				ui.ScrollView().Key("cat-sources-scroll").Style(style.Width(style.Fill), scrollMaxHAttr).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(0, 12, 4, 0), style.Gap(12)).Children(func() {
						// 1. 推荐预设源
						ui.Text(tr.CatalogPresetsTitle).Style(style.FontSize(13), style.FontWeight(style.Bold))
						for _, src := range a.catalogSources {
							if !src.Preset {
								continue
							}
							sCopy := src
							a.catalogSourceRowView(sCopy)
						}

						ui.Divider().Style(style.Background(p.cardBorder))

						// 2. 自定义源列表
						ui.Text(tr.CatalogCustomSourcesTitle).Style(style.FontSize(13), style.FontWeight(style.Bold))
						customCnt := 0
						for _, src := range a.catalogSources {
							if src.Preset {
								continue
							}
							customCnt++
							sCopy := src
							a.catalogSourceRowView(sCopy)
						}
						if customCnt == 0 {
							ui.Text("—").Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
						}

						ui.Divider().Style(style.Background(p.cardBorder))

						// 3. 添加 / 编辑自定义源表单（按源类型响应式联动提示与字段）
						isEditing := a.catalogEditingSourceID != ""
						formTitle := tr.CatalogAddSourceTitle
						submitLabel := tr.CatalogSourceAddBtn
						if isEditing {
							formTitle = tr.CatalogSourceEditTitle
							submitLabel = tr.CatalogSourceSaveBtn
						}
						ui.Text(formTitle).Style(style.FontSize(13), style.FontWeight(style.Bold))

						ui.Dynamic(func() {
							curKind := a.catalogNewSourceKind.Get()
							if curKind == "" {
								curKind = catalog.SourceKindNative
							}
							kindLabels := []string{tr.CatalogSourceKindNative, tr.CatalogSourceKindScoop, tr.CatalogSourceKindSPS}
							kindValues := []string{catalog.SourceKindNative, catalog.SourceKindScoop, catalog.SourceKindSPS}
							curKindLabel := kindLabels[0]
							for i, v := range kindValues {
								if v == curKind {
									curKindLabel = kindLabels[i]
									break
								}
							}
							locPlaceholder := tr.CatalogSourceLocNativeHint
							fileExts := []string{"zip", "json"}
							fileFilterName := "Catalog / ZIP (*.zip, *.json)"
							switch curKind {
							case catalog.SourceKindScoop:
								locPlaceholder = tr.CatalogSourceLocScoopHint
								fileExts = []string{"zip"}
								fileFilterName = "Scoop Bucket ZIP (*.zip)"
							case catalog.SourceKindSPS:
								locPlaceholder = tr.CatalogSourceLocSPSHint
								fileExts = []string{"zip"}
								fileFilterName = "SyMenuSuite ZIP (*.zip)"
							}

							kindSelSig := ui.NewSignal(curKindLabel)
							ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(8)).Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(8), style.Align(style.Center)).Children(func() {
									ui.Select(kindSelSig, kindLabels).Key("cat-new-src-kind").Style(style.Width(170), style.NoShrink(true)).OnChange(func() {
										chosen := kindSelSig.Peek()
										for i, l := range kindLabels {
											if l == chosen {
												a.catalogNewSourceKind.Set(kindValues[i])
												break
											}
										}
									})
									ui.TextInput(a.catalogNewSourceName).
										Placeholder(tr.CatalogSourceNamePlaceholder).
										Key("cat-new-src-name").
										Style(style.Grow(1), style.MinWidth(0))
								})
								ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(8), style.Align(style.Center)).Children(func() {
									ui.TextInput(a.catalogNewSourceLoc).
										Placeholder(locPlaceholder).
										Key("cat-new-src-loc").
										Style(style.Grow(1), style.MinWidth(0))
									ui.Button(tr.Browse).Key("cat-new-src-browse").Style(style.NoShrink(true)).OnClick(func() {
										exts := fileExts
										fName := fileFilterName
										a.runAsync(func() {
											paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
												Parent: a.win,
												Title:  formTitle,
												Filters: []mygo.FileFilter{
													{Name: fName, Extensions: exts},
												},
											})
											if err != nil || len(paths) == 0 {
												return
											}
											a.update(func() {
												a.catalogNewSourceLoc.Set(paths[0])
												if strings.TrimSpace(a.catalogNewSourceName.Peek()) == "" {
													base := strings.TrimSuffix(filepath.Base(paths[0]), filepath.Ext(paths[0]))
													a.catalogNewSourceName.Set(base)
												}
											})
										})
									})
									ui.Button(tr.CatalogBrowseFolder).Key("cat-new-src-browse-dir").Style(style.NoShrink(true)).OnClick(func() {
										a.runAsync(func() {
											paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
												Parent:    a.win,
												Title:     tr.CatalogBrowseFolder,
												Directory: true,
											})
											if err != nil || len(paths) == 0 {
												return
											}
											a.update(func() {
												a.catalogNewSourceLoc.Set(paths[0])
												if strings.TrimSpace(a.catalogNewSourceName.Peek()) == "" {
													a.catalogNewSourceName.Set(filepath.Base(filepath.Clean(paths[0])))
												}
											})
										})
									})
								})
								ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(8), style.Align(style.Center)).Children(func() {
									if curKind == catalog.SourceKindScoop {
										ui.TextInput(a.catalogNewSourceBranch).
											Placeholder(tr.CatalogSourceBranchPlaceholder).
											Key("cat-new-src-branch").
											Style(style.Width(180))
									}
									ui.Spacer()
									if isEditing {
										ui.Button(tr.CatalogSourceCancelEdit).Key("cat-new-src-cancel-edit").Style(style.NoShrink(true)).OnClick(func() {
											a.cancelEditCatalogSource()
										})
									}
									ui.PrimaryButton(submitLabel).Key("cat-new-src-submit").Style(style.NoShrink(true)).OnClick(func() {
										a.addCustomCatalogSource()
									})
								})
							})
						})
					})
				})

				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
					ui.Button(tr.Close).Key("cat-sources-close").OnClick(func() {
						a.catalogSourcesModalOpen.Set(false)
					})
				})
			})
		})
	})
}

func (a *App) catalogSourceRowView(src catalog.SourceConfig) {
	p := palette()
	tr := a.tr()

	enSig := ui.NewSignal(src.Enabled)
	ui.Row().Style(
		style.Width(style.Fill), style.Padding(10, 12), style.Radius(8),
		style.Background(p.subtleBg), style.Gap(10), style.Align(style.Center),
	).Children(func() {
		ui.Switch(enSig, "").Key("cat-src-toggle-" + src.ID).OnChange(func() {
			a.toggleCatalogSource(src.ID, enSig.Peek(), enSig.Peek() && src.LastSyncedAt == "")
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Wrap(true)).Children(func() {
				ui.Text(src.Name).Style(style.FontSize(13), style.FontWeight(style.Bold))
				pillBadge(strings.ToUpper(src.Kind), p.card, style.Palette.TextMuted)
				if src.LastSyncedAt != "" {
					pillBadge(i18n.Fmt(tr.CatalogSourceSyncedCountFmt, src.PackageCount), p.accentTint, style.Palette.Accent)
				} else {
					pillBadge(tr.CatalogSourceNotSynced, p.card, style.Palette.TextMuted)
				}
			})
			metaText := src.Location
			if syncedAt := formatCatalogSyncTime(src.LastSyncedAt); syncedAt != "" {
				metaText = fmt.Sprintf("%s · %s", src.Location, i18n.Fmt(tr.CatalogSourceSyncedAtFmt, syncedAt))
			}
			ui.Text(metaText).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
			if src.LastError != "" {
				errCopy := src.LastError
				nameCopy := src.Name
				ui.Row().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(6), style.Align(style.Center)).Children(func() {
					ui.Text(errCopy).Style(style.Grow(1), style.MinWidth(0), style.FontSize(11), style.TextColor(style.Palette.Danger), style.SingleLine(true))
					ui.Button(tr.CatalogSourceViewError).Key("cat-src-err-" + src.ID).Style(style.NoShrink(true)).OnClick(func() {
						a.showInfo(tr.CatalogSourceErrorDetailTitle, nameCopy+"\n\n"+errCopy)
					})
				})
			}
		})
		ui.Button(tr.CatalogSyncBtn).Key("cat-src-sync-" + src.ID).
			Disabled(a.catalogSyncing).
			OnClick(func() {
				a.syncCatalogSource(src.ID)
			})
		if !src.Preset {
			srcCopy := src
			iconButton("cat-src-edit-"+src.ID, iconEdit, tr.CatalogSourceEditTitle, a.catalogSyncing, false, nil).OnClick(func() {
				a.startEditCatalogSource(srcCopy)
			})
			iconButton("cat-src-del-"+src.ID, iconTrash, tr.Delete, a.catalogSyncing, true, nil).OnClick(func() {
				if a.catalogEditingSourceID == src.ID {
					a.cancelEditCatalogSource()
				}
				a.runAsync(func() {
					err := a.catalogSvc.DeleteSource(src.ID)
					sources, _ := a.catalogSvc.ListSources()
					managed, _ := a.softwareSvc.LoadManagedSoftware()
					items, _ := a.catalogSvc.ListCatalogItems(managed)
					a.update(func() {
						if err != nil {
							a.logAndToastError(tr.Error, err)
							return
						}
						a.catalogSources = sources
						a.setCatalogItems(items)
						a.bumpCatalog()
					})
				})
			})
		}
	})
}

func (a *App) addCustomCatalogSource() {
	tr := a.tr()
	loc := strings.TrimSpace(a.catalogNewSourceLoc.Peek())
	if loc == "" {
		a.showInfo(tr.Error, tr.CatalogSourceLocationPlaceholder)
		return
	}
	kind := strings.TrimSpace(a.catalogNewSourceKind.Peek())
	if kind == "" {
		kind = catalog.SourceKindNative
	}
	if kind == catalog.SourceKindSPS && isSafeHTTPURL(loc) {
		a.showInfo(tr.Error, tr.CatalogSourceSPSNoHTTPErr)
		return
	}
	name := strings.TrimSpace(a.catalogNewSourceName.Peek())
	branch := ""
	if kind == catalog.SourceKindScoop {
		branch = strings.TrimSpace(a.catalogNewSourceBranch.Peek())
	}

	editingID := a.catalogEditingSourceID
	enabled := true
	if editingID != "" {
		for _, cur := range a.catalogSources {
			if cur.ID == editingID {
				enabled = cur.Enabled
				break
			}
		}
	}

	a.runAsync(func() {
		saved, err := a.catalogSvc.SaveSource(catalog.SourceConfig{
			ID:       editingID,
			Name:     name,
			Kind:     kind,
			Location: loc,
			Branch:   branch,
			Enabled:  enabled,
		})
		var sources []catalog.SourceConfig
		if err == nil {
			sources, _ = a.catalogSvc.ListSources()
		}
		a.update(func() {
			if err != nil {
				a.logAndToastError(tr.Error, err)
				return
			}
			wasEditing := editingID != ""
			a.catalogEditingSourceID = ""
			a.catalogNewSourceKind.Set(catalog.SourceKindNative)
			a.catalogNewSourceName.Set("")
			a.catalogNewSourceLoc.Set("")
			a.catalogNewSourceBranch.Set("")
			if sources != nil {
				a.catalogSources = sources
			}
			a.bumpCatalog()
			a.bumpModal()
			if wasEditing {
				a.toast(tr.Success, tr.CatalogSourceSavedToast)
			}
			if saved.Enabled && !a.catalogSyncing {
				a.syncCatalogSource(saved.ID)
			}
		})
	})
}

func (a *App) catalogDropSourceModalView() {
	tr := a.tr()

	ui.Dialog(a.catalogDropSourceModalOpen, func(panel ui.Element) {
		panel.Key("modal-catalog-drop-source").Style(style.MaxWidth(520))
		ui.Dynamic(func() {
			_ = a.modalRev.Get()
			det := a.catalogDropDetected
			if det == nil {
				return
			}
			ui.Column().Style(style.Width(460), style.MinWidth(0), style.Gap(12)).Children(func() {
				ui.Text(tr.CatalogDropSourceTitle).Style(style.FontSize(16), style.FontWeight(style.Bold))
				ui.Text(i18n.Fmt(tr.CatalogDropSourceMsgFmt, filepath.Base(det.Path), strings.ToUpper(det.SourceKind))).
					Style(style.Width(style.Fill), style.FontSize(13), style.TextColor(style.Palette.TextMuted))
				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(8)).Children(func() {
					ui.Button(tr.Cancel).OnClick(func() {
						a.catalogDropSourceModalOpen.Set(false)
						a.catalogDropDetected = nil
					})
					ui.PrimaryButton(tr.CatalogDropSourceAddBtn).Key("cat-drop-src-confirm").OnClick(func() {
						chosen := *det
						a.catalogDropSourceModalOpen.Set(false)
						a.catalogDropDetected = nil
						a.runAsync(func() {
							saved, err := a.catalogSvc.SaveSource(catalog.SourceConfig{
								Name:     chosen.Label,
								Kind:     chosen.SourceKind,
								Location: chosen.Path,
								Enabled:  true,
							})
							var sources []catalog.SourceConfig
							if err == nil {
								sources, _ = a.catalogSvc.ListSources()
							}
							a.update(func() {
								if err != nil {
									a.logAndToastError(tr.Error, err)
									return
								}
								if sources != nil {
									a.catalogSources = sources
								}
								a.bumpCatalog()
								a.requestNavigate(pageCatalog)
								if !a.catalogSyncing {
									a.syncCatalogSource(saved.ID)
								}
							})
						})
					})
				})
			})
		})
	})
}

func (a *App) exportCatalogBundle() {
	if a.catalogSvc == nil {
		return
	}
	tr := a.tr()
	a.runAsync(func() {
		managed, err := a.softwareSvc.LoadManagedSoftware()
		if err != nil {
			a.update(func() { a.logAndToastError(tr.Error, err) })
			return
		}
		bundle, err := a.catalogSvc.ExportBundle(managed)
		if err != nil {
			a.update(func() { a.logAndToastError(tr.Error, err) })
			return
		}
		data, err := catalog.MarshalBundleJSON(bundle)
		if err != nil {
			a.update(func() { a.logAndToastError(tr.Error, err) })
			return
		}
		savePath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       tr.CatalogBundleExportBtn,
			DefaultPath: "carrydock-apps.cdbundle.json",
			Filters: []mygo.FileFilter{
				{Name: "CarryDock Install Bundle (*.cdbundle.json)", Extensions: []string{"json"}},
			},
		})
		if err != nil || strings.TrimSpace(savePath) == "" {
			return
		}
		if err := os.WriteFile(savePath, data, 0o644); err != nil {
			a.update(func() { a.logAndToastError(tr.Error, err) })
			return
		}
		a.update(func() {
			a.catalogBundleModalOpen.Set(false)
			a.toast(tr.Success, tr.CatalogBundleExportSaved+": "+filepath.Base(savePath))
		})
	})
}

func (a *App) openCatalogBundlePicker() {
	tr := a.tr()
	a.runAsync(func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.win,
			Title:  tr.CatalogBundleImportBtn,
			Filters: []mygo.FileFilter{
				{Name: "CarryDock Install Bundle (*.cdbundle.json, *.json)", Extensions: []string{"json"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		raw, err := os.ReadFile(paths[0])
		if err != nil {
			a.update(func() { a.logAndToastError(tr.Error, err) })
			return
		}
		bundle, err := catalog.ParseInstallBundle(raw)
		if err != nil {
			a.update(func() { a.logAndToastError(tr.Error, err) })
			return
		}
		a.update(func() {
			cp := bundle
			a.catalogBundlePending = &cp
			a.catalogBundlePendingLabel = filepath.Base(paths[0])
			a.catalogBundleBusy = false
			a.bumpModal()
		})
	})
}

func (a *App) executeCatalogBundleRestore() {
	if a.catalogSvc == nil || a.catalogBundlePending == nil || a.catalogBundleBusy {
		return
	}
	if a.settingsSvc.GetInstallPath() == "" {
		a.showInfo(a.tr().HomeInstallDirNotConfig, a.tr().HomeInstallDirNotConfigMsg)
		return
	}
	bundle := *a.catalogBundlePending
	a.catalogBundleBusy = true
	a.bumpModal()
	tr := a.tr()

	a.runAsync(func() {
		toSync, err := a.catalogSvc.ApplyBundleSources(bundle)
		if err != nil {
			a.update(func() {
				a.catalogBundleBusy = false
				a.logAndToastError(tr.Error, err)
				a.bumpModal()
			})
			return
		}
		for _, srcID := range toSync {
			_, _ = a.catalogSvc.SyncSource(context.Background(), srcID)
		}
		sources, _ := a.catalogSvc.ListSources()
		managed, _ := a.softwareSvc.LoadManagedSoftware()
		items, _ := a.catalogSvc.ListCatalogItems(managed)
		plan, planErr := a.catalogSvc.PlanBundleRestore(bundle, managed)

		a.update(func() {
			a.catalogBundleBusy = false
			a.catalogBundlePending = nil
			a.catalogBundlePendingLabel = ""
			a.catalogBundleModalOpen.Set(false)
			a.catalogSources = sources
			a.setCatalogItems(items)
			a.bumpCatalog()
			a.requestNavigate(pageCatalog)

			if planErr != nil {
				a.logAndToastError(tr.Error, planErr)
				return
			}
			queued := 0
			for _, target := range plan.ToInstall {
				if a.enqueueCatalogItem(catalogQueueItem{
					SourceID:   target.SourceID,
					SourceName: target.SourceName,
					Entry:      target.Entry,
					Pkg:        target.Pkg,
				}) {
					queued++
				}
			}
			if len(plan.Missing) > 0 {
				missingNames := make([]string, 0, len(plan.Missing))
				for _, m := range plan.Missing {
					missingNames = append(missingNames, fmt.Sprintf("• %s (%s)", m.Name, m.PackageID))
				}
				a.showInfo(tr.CatalogBundleRestoreTitle, i18n.Fmt(tr.CatalogBundleRestoreMissingFmt,
					queued, len(plan.AlreadyInstalled), len(plan.Missing), strings.Join(missingNames, "\n")))
				return
			}
			if queued == 0 {
				a.toast(tr.Success, tr.CatalogBundleRestoreAllInstalled)
				return
			}
			a.toast(tr.Success, i18n.Fmt(tr.CatalogBundleRestoreQueuedFmt, queued, len(plan.AlreadyInstalled)))
		})
	})
}

func (a *App) catalogBundleModalView() {
	p := palette()
	tr := a.tr()

	ui.Dialog(a.catalogBundleModalOpen, func(panel ui.Element) {
		panel.Key("modal-catalog-bundle").Style(style.MaxWidth(560))
		ui.Dynamic(func() {
			_ = a.modalRev.Get()
			ui.Column().Style(style.Width(500), style.MinWidth(0), style.Gap(12)).Children(func() {
				if a.catalogBundlePending != nil {
					bundle := a.catalogBundlePending
					label := a.catalogBundlePendingLabel
					if label == "" {
						label = "bundle.cdbundle.json"
					}
					ui.Text(tr.CatalogBundleRestoreTitle).Style(style.FontSize(16), style.FontWeight(style.Bold))
					ui.Text(i18n.Fmt(tr.CatalogBundleRestoreDescFmt, label, len(bundle.Sources), len(bundle.Packages))).
						Style(style.Width(style.Fill), style.FontSize(13), style.TextColor(style.Palette.TextMuted))

					ui.ScrollView().Style(style.Width(style.Fill), style.MaxHeight(220)).Children(func() {
						ui.Column().Style(style.Width(style.Fill), style.Gap(6), style.Padding(0, 8, 0, 0)).Children(func() {
							for _, bp := range bundle.Packages {
								ui.Row().Style(style.Width(style.Fill), style.Padding(6, 10), style.Radius(6), style.Background(p.subtleBg), style.Gap(8), style.Align(style.Center)).Children(func() {
									ui.Text(bp.Name).Style(style.Grow(1), style.MinWidth(0), style.FontSize(12), style.FontWeight(style.Bold), style.SingleLine(true))
									if bp.Version != "" {
										pillBadge("v"+bp.Version, p.card, style.Palette.TextMuted)
									}
									if bp.SourceID != "" {
										pillBadge(bp.SourceID, p.card, style.Palette.TextMuted)
									}
								})
							}
						})
					})

					ui.Row().Style(style.Width(style.Fill), style.Justify(style.End), style.Gap(8), style.Align(style.Center)).Children(func() {
						if a.catalogBundleBusy {
							ui.Spinner().Style(style.Width(16), style.Height(16))
							ui.Text(tr.CatalogBundleRestoreWorking).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
							ui.Spacer()
						}
						ui.Button(tr.Cancel).Key("cat-bundle-cancel").Disabled(a.catalogBundleBusy).OnClick(func() {
							a.catalogBundlePending = nil
							a.catalogBundleModalOpen.Set(false)
						})
						ui.PrimaryButton(tr.CatalogBundleRestoreConfirm).Key("cat-bundle-confirm").
							Disabled(a.catalogBundleBusy).
							OnClick(func() {
								a.executeCatalogBundleRestore()
							})
					})
					return
				}

				ui.Text(tr.CatalogBundleModalTitle).Style(style.FontSize(16), style.FontWeight(style.Bold))

				ui.Row().Style(style.Width(style.Fill), style.Padding(12), style.Radius(8), style.Background(p.subtleBg), style.Gap(10), style.Align(style.Center)).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
						ui.Text(tr.CatalogBundleExportBtn).Style(style.FontSize(13), style.FontWeight(style.Bold))
						ui.Text(tr.CatalogBundleExportDesc).Style(style.Width(style.Fill), style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					})
					ui.PrimaryButton(tr.CatalogBundleExportBtn).Key("cat-bundle-export").Style(style.NoShrink(true)).OnClick(func() {
						a.exportCatalogBundle()
					})
				})

				ui.Row().Style(style.Width(style.Fill), style.Padding(12), style.Radius(8), style.Background(p.subtleBg), style.Gap(10), style.Align(style.Center)).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
						ui.Text(tr.CatalogBundleImportBtn).Style(style.FontSize(13), style.FontWeight(style.Bold))
						ui.Text(tr.CatalogBundleImportDesc).Style(style.Width(style.Fill), style.FontSize(12), style.TextColor(style.Palette.TextMuted))
					})
					ui.Button(tr.CatalogBundleImportBtn).Key("cat-bundle-import").Style(style.NoShrink(true)).OnClick(func() {
						a.openCatalogBundlePicker()
					})
				})

				ui.Row().Style(style.Width(style.Fill), style.Justify(style.End)).Children(func() {
					ui.Button(tr.Close).Key("cat-bundle-close").OnClick(func() {
						a.catalogBundleModalOpen.Set(false)
					})
				})
			})
		})
	})
}
