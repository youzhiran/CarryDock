package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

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
}

func (a *App) cancelCatalogDetailLoad() {
	if a.catalogDetailCancel != nil {
		a.catalogDetailCancel()
		a.catalogDetailCancel = nil
	}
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
		a.catalogDetailPkg = &cp
		a.catalogDetailLoading = false
		a.catalogDetailModalOpen.Set(true)
		a.bumpModal()
		return
	}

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
				a.catalogDetailPkg = &cp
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
	a.catalogDetailLoading = false
	a.catalogDetailChecking = false
	a.catalogDetailErr = ""
	if !a.catalogInstalling {
		a.catalogInstallStatus.Set("")
		a.catalogInstallProgress.Set(0)
	}
	a.catalogDetailModalOpen.Set(true)
	a.bumpModal()
}

func (a *App) startCatalogInstall(allowOverride bool) {
	if a.catalogDetailPkg == nil {
		return
	}
	pkg := *a.catalogDetailPkg
	item := catalogQueueItem{
		SourceID:      a.catalogDetailSourceID,
		SourceName:    a.catalogDetailSourceName,
		Entry:         catalog.CatalogEntry{ID: pkg.ID, Name: pkg.Name, Version: pkg.Version},
		Pkg:           &pkg,
		Installed:     a.catalogDetailInstalled,
		AllowOverride: allowOverride,
		FromDetail:    true,
	}
	if a.enqueueCatalogItem(item) && a.catalogQueueActive != nil && a.catalogQueueActive.key() != item.key() {
		a.toast(a.tr().Success, i18n.Fmt(a.tr().CatalogQueueEnqueuedFmt, 1))
	}
}

func (a *App) cancelCatalogInstall() {
	a.cancelCatalogQueue(false)
}

func (a *App) checkCatalogPackageUpdate() {
	if a.catalogDetailPkg == nil || a.catalogDetailChecking {
		return
	}
	pkg := *a.catalogDetailPkg
	reqSeq := a.catalogDetailReqSeq
	a.catalogDetailChecking = true
	a.bumpModal()
	tr := a.tr()

	a.runAsync(func() {
		updated, hasUpdate, err := a.catalogSvc.CheckPackageUpdate(context.Background(), pkg)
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
			a.toast(tr.Success, i18n.Fmt(tr.CatalogUpdateFoundFmt, cp.Version))
			a.bumpModal()
		})
	})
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
			a.cancelCatalogDetailLoad()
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

						// 安全校验状态徽章条
						arch := catalog.HostArch()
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

						// 手工拖入纳管后按名称匹配但缺少软件库版本元数据时的明确提示
						if a.catalogDetailInstalled != nil && strings.TrimSpace(a.catalogDetailInstalled.CatalogVersion) == "" {
							ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(10, 12), style.Radius(8), style.Background(p.warningTint), style.Gap(4)).Children(func() {
								ui.Text(tr.CatalogVersionUntrackedTitle).Style(style.Width(style.Fill), style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(style.Palette.Warning))
								ui.Text(tr.CatalogVersionUntrackedDesc).Style(style.Width(style.Fill), style.FontSize(11), style.TextColor(style.Palette.TextMuted))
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

						// 下载构建物列表
						if resolvedArch, grp, ok := pkg.ResolveArtifact(arch); ok {
							ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Padding(10, 12), style.Radius(8), style.Background(p.subtleBg), style.Gap(4)).Children(func() {
								ui.Text(fmt.Sprintf("%s (%s)", tr.CatalogArtifactsTitle, resolvedArch)).Style(style.FontSize(12), style.FontWeight(style.Bold))
								for _, f := range grp.Files {
									ui.Text(f.URL).Style(style.Width(style.Fill), style.FontSize(11), style.TextColor(style.Palette.TextMuted)).Selectable()
								}
							})
						}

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
				ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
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

func (a *App) catalogSourcesModalView() {
	c := ui.Current()
	sizeR := c.Size()
	p := palette()
	tr := a.tr()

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
			return style.MaxHeight(min(max(winH-220, 220), 440))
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

						// 3. 添加自定义源表单
						ui.Text(tr.CatalogAddSourceTitle).Style(style.FontSize(13), style.FontWeight(style.Bold))
						kindLabels := []string{tr.CatalogSourceKindNative, tr.CatalogSourceKindScoop, tr.CatalogSourceKindSPS}
						kindValues := []string{catalog.SourceKindNative, catalog.SourceKindScoop, catalog.SourceKindSPS}
						curKindLabel := kindLabels[0]
						for i, v := range kindValues {
							if v == a.catalogNewSourceKind.Peek() {
								curKindLabel = kindLabels[i]
								break
							}
						}
						kindSelSig := ui.NewSignal(curKindLabel)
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
								Placeholder(tr.CatalogSourceLocationPlaceholder).
								Key("cat-new-src-loc").
								Style(style.Grow(1), style.MinWidth(0))
							ui.Button(tr.Browse).Key("cat-new-src-browse").Style(style.NoShrink(true)).OnClick(func() {
								a.runAsync(func() {
									paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
										Parent: a.win,
										Title:  tr.CatalogAddSourceTitle,
										Filters: []mygo.FileFilter{
											{Name: "Catalog / ZIP (*.zip, *.json)", Extensions: []string{"zip", "json"}},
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
							ui.TextInput(a.catalogNewSourceBranch).
								Placeholder(tr.CatalogSourceBranchPlaceholder).
								Key("cat-new-src-branch").
								Style(style.Width(180))
							ui.Spacer()
							ui.PrimaryButton(tr.CatalogSourceAddBtn).Key("cat-new-src-submit").Style(style.NoShrink(true)).OnClick(func() {
								a.addCustomCatalogSource()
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
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				ui.Text(src.Name).Style(style.FontSize(13), style.FontWeight(style.Bold))
				pillBadge(strings.ToUpper(src.Kind), p.card, style.Palette.TextMuted)
				if src.LastSyncedAt != "" {
					pillBadge(i18n.Fmt(tr.CatalogSourceSyncedCountFmt, src.PackageCount), p.accentTint, style.Palette.Accent)
				} else {
					pillBadge(tr.CatalogSourceNotSynced, p.card, style.Palette.TextMuted)
				}
			})
			ui.Text(src.Location).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
			if src.LastError != "" {
				ui.Text(src.LastError).Style(style.FontSize(11), style.TextColor(style.Palette.Danger), style.SingleLine(true))
			}
		})
		ui.Button(tr.CatalogSyncBtn).Key("cat-src-sync-" + src.ID).
			Disabled(a.catalogSyncing).
			OnClick(func() {
				a.syncCatalogSource(src.ID)
			})
		if !src.Preset {
			iconButton("cat-src-del-"+src.ID, iconTrash, tr.Delete, a.catalogSyncing, true, nil).OnClick(func() {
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
	loc := strings.TrimSpace(a.catalogNewSourceLoc.Peek())
	if loc == "" {
		a.showInfo(a.tr().Error, a.tr().CatalogSourceLocationPlaceholder)
		return
	}
	kind := strings.TrimSpace(a.catalogNewSourceKind.Peek())
	if kind == "" {
		kind = catalog.SourceKindNative
	}
	name := strings.TrimSpace(a.catalogNewSourceName.Peek())
	branch := strings.TrimSpace(a.catalogNewSourceBranch.Peek())

	a.runAsync(func() {
		saved, err := a.catalogSvc.SaveSource(catalog.SourceConfig{
			Name:     name,
			Kind:     kind,
			Location: loc,
			Branch:   branch,
			Enabled:  true,
		})
		var sources []catalog.SourceConfig
		if err == nil {
			sources, _ = a.catalogSvc.ListSources()
		}
		a.update(func() {
			if err != nil {
				a.logAndToastError(a.tr().Error, err)
				return
			}
			a.catalogNewSourceName.Set("")
			a.catalogNewSourceLoc.Set("")
			a.catalogNewSourceBranch.Set("")
			if sources != nil {
				a.catalogSources = sources
			}
			a.bumpCatalog()
			if !a.catalogSyncing {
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
