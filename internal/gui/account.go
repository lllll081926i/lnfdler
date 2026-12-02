package gui

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/lobehub/lobe-mygo/pkg/action"
	"github.com/lobehub/lobe-mygo/pkg/display"
	"github.com/lobehub/lobe-mygo/pkg/feedback"
	"github.com/lobehub/lobe-mygo/pkg/field"
	"github.com/lobehub/lobe-mygo/pkg/layout"
	"github.com/lobehub/lobe-mygo/pkg/lucide"
	"github.com/lobehub/lobe-mygo/pkg/nav"
	"github.com/lobehub/lobe-mygo/pkg/theme"

	"lnfdler/internal/catalog"
	"lnfdler/internal/lnfun"
	"lnfdler/internal/reader"
	"lnfdler/internal/store"
)

// ---- 登录 ----

func (a *App) openLogin() {
	a.loginOpen = true
	a.loginErr = ""
	a.loginBusy = false
}

func (a *App) doLogin() {
	if a.svc == nil || a.loginBusy {
		return
	}
	user := trimSpace(a.loginUser)
	pass := a.loginPass
	if user == "" || pass == "" {
		a.loginErr = "账号和密码都不能为空"
		return
	}
	a.loginBusy = true
	a.loginErr = ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		res, err := a.svc.HTTP.Login(ctx, user, pass)
		a.post(func() {
			a.loginBusy = false
			if err != nil {
				a.loginErr = err.Error()
				return
			}
			store.PutAccount(store.Account{
				UID: res.UID, Nickname: res.Nickname, Avatar: res.Avatar,
				SecurityKey: res.SecurityKey,
			})
			a.loginOpen = false
			a.loginPass = ""
			a.me = &accountView{
				UID: res.UID, Nickname: res.Nickname, Avatar: res.Avatar,
			}
			a.notify("已登录："+res.Nickname, 1)
			a.syncAccount()
			if a.book != nil {
				go a.refreshBookAccess(a.book.ID)
			}
		})
	}()
}

// refreshBookAccess 登录后后台刷新当前书籍目录，解除原本因未登录标记的锁状态。
func (a *App) refreshBookAccess(bookID string) {
	if a.svc == nil || bookID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	nb, err := a.svc.Fetcher.BuildStructure(ctx, bookID, nil)
	if err != nil || nb == nil {
		return
	}
	a.post(func() {
		if a.book == nil || a.book.ID != bookID {
			return
		}
		// 保留已缓存章节正文，只更新服务端返回的最新 Locked 状态
		cached := map[string]reader.Chapter{}
		for _, v := range a.book.Volumes {
			for _, ch := range v.Chapters {
				if ch.Loaded {
					cached[ch.ID] = ch
				}
			}
		}
		for vi := range nb.Volumes {
			for ci := range nb.Volumes[vi].Chapters {
				ch := &nb.Volumes[vi].Chapters[ci]
				if old, ok := cached[ch.ID]; ok {
					ch.Paras = old.Paras
					ch.Loaded = true
					ch.Locked = false
				}
			}
		}
		a.book = nb
		_ = a.svc.Cache.Save(nb)
	})
}

func (a *App) doLogout() {
	store.ClearAccount()
	if a.svc != nil {
		a.svc.HTTP.SetSecurityKey("")
	}
	a.me = nil
	a.shelfRemote = nil
	a.histRemote = nil
	a.msgs = nil
	a.unread = unreadView{}
	a.notify("已退出登录", 1)
}

// ---- 同步 ----

func (a *App) syncAccount() {
	if a.svc == nil || !a.svc.HTTP.LoggedIn() {
		return
	}
	if a.syncing {
		return
	}
	a.syncing = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		svc := a.svc

		prof, perr := svc.HTTP.FetchProfile(ctx)
		shelf, serr := svc.HTTP.FetchShelf(ctx)
		hist, herr := svc.HTTP.FetchHistory(ctx)
		unread, _ := svc.HTTP.FetchUnread(ctx)

		var sb, hb []store.ShelfBook
		if serr == nil {
			for _, e := range shelf {
				sb = append(sb, shelfToStore(e))
			}
			store.MergeLibrary(sb, "sync", true)
		}
		if herr == nil {
			for _, e := range hist {
				hb = append(hb, shelfToStore(e))
			}
		}
		if serr == nil || herr == nil {
			store.PutAccountCache(store.AccountCache{Shelf: sb, History: hb})
		}
		store.PutUnread(store.UnreadCache{
			All: unread.All, Reply: unread.Reply, Mention: unread.Mention,
			Like: unread.Like, System: unread.System, DM: unread.DM, Fan: unread.Fan,
		})

		a.post(func() {
			a.syncing = false
			if prof != nil {
				a.me = &accountView{
					UID: prof.UID, Nickname: prof.Nickname, Avatar: prof.Avatar,
					Sign: prof.Sign, Level: prof.Level, LevelName: prof.LevelName,
					Exp: prof.Exp, NextExp: prof.NextExp,
					Followers: prof.Followers, Following: prof.Following,
				}
			}
			if serr == nil {
				a.shelfRemote = sb
			}
			if herr == nil {
				a.histRemote = hb
			}
			a.unread = unreadView{
				All: unread.All, Reply: unread.Reply, Mention: unread.Mention,
				Like: unread.Like, System: unread.System, DM: unread.DM, Fan: unread.Fan,
			}
			if perr != nil {
				a.notify("资料同步失败："+perr.Error(), 2)
			}
		})
	}()
}

func shelfToStore(e lnfun.ShelfEntry) store.ShelfBook {
	return store.ShelfBook{
		ID: e.BookID, Title: e.Title, Author: e.Author, Cover: e.Cover,
		Status: e.Status, Words: e.Words, Chapters: e.Chapters,
		UpdatedAt: e.UpdatedAt, Favorited: true,
	}
}

type accountView struct {
	UID       int64
	Nickname  string
	Avatar    string
	Sign      string
	Level     int
	LevelName string
	Exp       int
	NextExp   int
	Followers int
	Following int
}

type unreadView struct {
	All, Reply, Mention, Like, System, DM, Fan int
}

// ---- 登录弹窗（精致居中布局）----

func (a *App) loginModal(c *ui.Context, p pal) {
	feedback.Modal(c, &a.loginOpen, feedback.ModalProps{
		Title:    "",
		Width:    400,
		NoFooter: true,
	}, func() {
		ui.Column(c).Gap(sp4).Padding(sp2, sp1, sp1, sp1).Children(func() {
			// 品牌头部
			ui.Column(c).Center().Gap(sp2).FillWidth().Padding(0, 0, sp1, 0).Children(func() {
				brandMark(c, 36)
				ui.Text(c, "登录轻之国度").FontSize(16).FontWeight(700).TextColor(p.text())
				ui.Text(c, "同步站点书架、阅读历史与站内消息").FontSize(12).TextColor(p.faint())
			})

			// 输入表单
			ui.Column(c).Gap(sp2).FillWidth().Children(func() {
				ui.Column(c).Gap(4).Children(func() {
					ui.Text(c, "账号").FontSize(12).FontWeight(550).TextColor(p.dim())
					field.Input(c, &a.loginUser, field.InputProps{
						Placeholder: "请输入邮箱或用户名",
						Prefix:      lucide.User(),
						Size:        theme.Large,
					})
				})
				ui.Column(c).Gap(4).Children(func() {
					ui.Text(c, "密码").FontSize(12).FontWeight(550).TextColor(p.dim())
					pw := field.InputPassword(c, &a.loginPass, field.InputProps{
						Placeholder: "请输入登录密码",
						Prefix:      lucide.Lock(),
						Size:        theme.Large,
					})
					if pw.Submitted() {
						a.doLogin()
					}
				})
			})

			if a.loginErr != "" {
				feedback.Alert(c, a.loginErr, feedback.AlertProps{
					Type:    feedback.Error,
					Variant: feedback.Soft,
				})
			}

			// 操作按钮
			ui.Row(c).Gap(sp2).FillWidth().Padding(sp1, 0, 0, 0).Children(func() {
				if action.Button(c, "取消", action.ButtonProps{
					Variant: action.Default, Size: theme.Large,
				}).Width(96).Clicked() {
					a.loginOpen = false
				}
				if action.Button(c, chose(a.loginBusy, "登录中…", "立即登录"), action.ButtonProps{
					Variant: action.Primary, Size: theme.Large,
				}).Grow(1).Disabled(a.loginBusy).Clicked() {
					a.doLogin()
				}
			})
		})
	})
}

// ---- 侧栏底部账号面板 ----

func (a *App) accountPanel(c *ui.Context, p pal) {
	if a.me == nil {
		row := ui.ButtonBase(c).Label("登录站点账号").Row().FillWidth().Height(34).
			AlignItems(ui.Center).Justify(ui.Start).Radius(radius).Cursor(ui.CursorPointer)
		hoverFill(row, c, p, false)
		row.Children(func() {
			ui.Box(c).Size(36, 34).Center().Shrink(0).Children(func() {
				ui.Icon(c, lucide.LogIn()).FontSize(15.5).TextColor(p.dim())
			})
			if !a.navCollapsed {
				ui.Text(c, "登录账号").FontSize(12.5).TextColor(p.dim()).SingleLine().Grow(1).MinWidth(0)
			}
		})
		if row.Clicked() {
			a.openLogin()
		}
		return
	}

	row := ui.ButtonBase(c).Label(a.me.Nickname).Row().FillWidth().Height(42).
		AlignItems(ui.Center).Justify(ui.Start).Radius(radius).Cursor(ui.CursorPointer)
	hoverFill(row, c, p, a.route == RouteAccount)
	row.Children(func() {
		var imgSrc ui.ImageSource
		if bm := a.cov.bitmap(a.me.Avatar, ""); bm != nil {
			imgSrc = bm
		}
		ui.Box(c).Size(36, 36).Center().Shrink(0).Children(func() {
			if a.navCollapsed && a.unread.All > 0 {
				feedback.Badge(c, feedback.BadgeProps{Dot: true}, func() {
					display.Avatar(c, a.me.Nickname, display.AvatarProps{
						Size: 24, Shape: display.AvatarCircle, Image: imgSrc, Fallback: display.AvatarText,
					})
				})
			} else {
				display.Avatar(c, a.me.Nickname, display.AvatarProps{
					Size: 24, Shape: display.AvatarCircle, Image: imgSrc, Fallback: display.AvatarText,
				})
			}
		})
		if !a.navCollapsed {
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, a.me.Nickname).FontSize(12).FontWeight(550).TextColor(p.text()).SingleLine()
				if a.me.LevelName != "" {
					ui.Text(c, fmt.Sprintf("Lv.%d %s", a.me.Level, a.me.LevelName)).
						FontSize(10.5).TextColor(p.faint()).SingleLine()
				}
			})
			if a.unread.All > 0 {
				display.Tag(c, nonzeroStr(a.unread.All), display.TagProps{
					Color: display.TagError, Variant: display.TagSolid, Size: theme.Small, Round: true,
				})
			}
		}
	})
	if row.Clicked() {
		a.navTo(RouteAccount)
	}
}

// ---- 账号页 ----

func (a *App) accountPage(c *ui.Context, p pal) {
	if a.me == nil {
		ui.Column(c).Fill().Children(func() {
			a.pageHeader(c, p, "站点账号", "未登录")
			ui.Box(c).Grow(1).Center().Children(func() {
				display.Empty(c, display.EmptyProps{
					Icon:        lucide.User(),
					Title:       "还没有登录轻之国度账号",
					Description: "登录后可同步站点的在线书架、云端阅读历史与站内消息。",
					Action: func() {
						if iconButton(c, lucide.LogIn(), "立即登录", action.ButtonProps{
							Variant: action.Primary, Size: theme.Middle,
						}).Clicked() {
							a.openLogin()
						}
					},
				})
			})
		})
		return
	}

	me := a.me
	ui.Column(c).Fill().Children(func() {
		a.pageHeader(c, p, "我的账号", fmt.Sprintf("UID %d · 轻之国度", me.UID), func() {
			if a.syncing {
				display.Tag(c, "正在同步…", display.TagProps{
					Color: display.TagProcessing, Variant: display.TagFilled, Size: theme.Small,
				})
			} else if iconButton(c, lucide.RefreshCw(), "同步数据", action.ButtonProps{
				Variant: action.Default, Size: theme.Small,
			}).Clicked() {
				a.syncAccount()
			}
			if iconButton(c, lucide.LogOut(), "退出登录", action.ButtonProps{
				Variant: action.Text, Size: theme.Small,
			}).Clicked() {
				a.doLogout()
			}
		})

		ui.Scroll(c).Grow(1).Basis(0).Padding(sp5, gutter, gutter, gutter).Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Column(c).FillWidth().MaxWidth(980).Gap(sp5).Children(func() {
					// ── 个人资料卡（左：头像与简介 / 右：3 个点击直达的数据块）──
					ui.Box(c).FillWidth().Padding(sp5).Radius(radiusL).
						Background(p.surface2()).Border(1, p.line()).Children(func() {
						ui.Row(c).Gap(sp5).AlignItems(ui.Center).Wrap().Children(func() {
							// 头像 + 基础信息
							ui.Row(c).Gap(sp4).AlignItems(ui.Center).Grow(1).MinWidth(280).Children(func() {
								var imgSrc ui.ImageSource
								if bm := a.cov.bitmap(me.Avatar, ""); bm != nil {
									imgSrc = bm
								}
								display.Avatar(c, me.Nickname, display.AvatarProps{
									Size:     64,
									Shape:    display.AvatarCircle,
									Image:    imgSrc,
									Fallback: display.AvatarText,
								})
								ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
									ui.Row(c).Gap(sp2).AlignItems(ui.Center).Wrap().Children(func() {
										ui.Text(c, me.Nickname).FontSize(18).FontWeight(700).TextColor(p.text()).SingleLine()
										if me.LevelName != "" {
											display.Tag(c, fmt.Sprintf("Lv.%d %s", me.Level, me.LevelName), display.TagProps{
												Color: display.TagBlue, Variant: display.TagFilled, Size: theme.Small,
											})
										}
									})
									ui.Text(c, firstNonEmptyStr(me.Sign, "暂无个人简介")).
										FontSize(12.5).TextColor(p.dim()).Lines(1, 2)
									ui.Row(c).Gap(sp3).AlignItems(ui.Center).Children(func() {
										ui.Text(c, fmt.Sprintf("关注 %d", me.Following)).FontSize(11.5).TextColor(p.faint())
										ui.Box(c).Size(3, 3).Radius(1.5).Background(p.line2())
										ui.Text(c, fmt.Sprintf("粉丝 %d", me.Followers)).FontSize(11.5).TextColor(p.faint())
									})
								})
							})

							// 数据指标块（点击直接切换对应标签页）
							ui.Row(c).Gap(sp3).Shrink(0).AlignItems(ui.Center).Children(func() {
								statTiles := []struct {
									tab   int
									label string
									val   int
								}{
									{0, "在线书架", len(a.shelfRemote)},
									{1, "阅读历史", len(a.histRemote)},
									{2, "未读消息", a.unread.All},
								}
								for _, st := range statTiles {
									st := st
									active := a.accTab == st.tab
									tile := ui.Column(c).Width(92).Padding(10, 12).Gap(2).Center().
										Radius(radius).Cursor(ui.CursorPointer).
										Background(p.surface()).
										Border(1, chose(active, p.accent(), p.line()))
									tile.Children(func() {
										nTxt := ui.Text(c, fmt.Sprint(st.val)).FontSize(18).FontWeight(700).
											TextColor(chose(active, p.accent(), p.text())).FontFeatures("tnum")
										numeric(nTxt, false)
										ui.Text(c, st.label).FontSize(11).TextColor(p.faint()).SingleLine()
									})
									if tile.Clicked() {
										a.accTab = st.tab
										if st.tab == 2 && len(a.msgs) == 0 {
											a.loadMessages(firstNonEmptyStr(a.msgKind, "system"), 1)
										}
									}
								}
							})
						})
					})

					// ── 标签栏 ──
					prevTab := a.accTab
					nav.Tabs(c, &a.accTab, nav.TabsProps{
						Variant: nav.TabsSquare,
						Size:    theme.Middle,
						Items: []nav.TabItem{
							{Label: fmt.Sprintf("在线书架 (%d)", len(a.shelfRemote)), Icon: lucide.BookMarked()},
							{Label: fmt.Sprintf("阅读历史 (%d)", len(a.histRemote)), Icon: lucide.History()},
							{Label: chose(a.unread.All > 0, fmt.Sprintf("站内信 (%d 未读)", a.unread.All), "站内信"), Icon: lucide.Mail()},
						},
					}, nil)
					if a.accTab != prevTab {
						a.animSeq++
						if a.accTab == 2 && len(a.msgs) == 0 {
							a.loadMessages(firstNonEmptyStr(a.msgKind, "system"), 1)
						}
					}

					// ── 内容区 ──
					switch a.accTab {
					case 0:
						a.remoteGrid(c, p, a.shelfRemote, "在线书架为空", "收藏的轻小说会同步显示在这里。", true)
					case 1:
						a.remoteGrid(c, p, a.histRemote, "暂无云端阅读历史", "在站点阅读过的记录会显示在这里。", false)
					default:
						a.messagesPanel(c, p)
					}
				})
			})
		})
	})
}

// remoteGrid 站点侧书单网格（居中空状态容器 + 统一书卡网格）。
func (a *App) remoteGrid(c *ui.Context, p pal, list []store.ShelfBook, emptyTitle, emptyDesc string, showDiscover bool) {
	if len(list) == 0 {
		ui.Box(c).FillWidth().MinHeight(280).Center().Radius(radiusL).
			Background(p.surface2()).Border(1, p.line()).Padding(sp6).Children(func() {
			display.Empty(c, display.EmptyProps{
				Icon: lucide.Library(), Title: emptyTitle, Description: emptyDesc,
				Action: func() {
					if showDiscover {
						if iconButton(c, lucide.Compass(), "去浏览发现", action.ButtonProps{
							Variant: action.Primary, Size: theme.Middle,
						}).Clicked() {
							a.navTo(RouteBrowse)
						}
					}
				},
			})
		})
		return
	}
	bookGrid(c, len(list), func(i int) {
		b := list[i]
		cached := a.svc != nil && a.svc.Cache.Exists(b.ID)
		var prog float64
		if pg, ok := store.GetProgress(b.ID); ok && pg.Total > 0 {
			prog = float64(pg.Done) / float64(pg.Total)
		}
		a.bookCardView(c, p, bookCardProps{
			Key:        fmt.Sprintf("rg:%d:%s", a.animSeq, b.ID),
			Book:       bookFromShelf(b),
			Status:     b.Status,
			Words:      b.Words,
			Downloaded: cached,
			Progress:   prog,
			OnOpen:     func() { a.openShelfBook(b) },
		}, i)
	})
}

// messagesPanel 站内信（全部 5 类消息 + 分页 + 全部已读）。
func (a *App) messagesPanel(c *ui.Context, p pal) {
	kinds := []struct {
		key   string
		label string
		n     int
	}{
		{"system", "系统通知", a.unread.System},
		{"reply", "回复我的", a.unread.Reply},
		{"mention", "提到我的", a.unread.Mention},
		{"like", "收到的赞", a.unread.Like},
		{"fan", "新增粉丝", a.unread.Fan},
	}
	if a.msgKind == "" {
		a.msgKind = "system"
	}

	ui.Column(c).Gap(sp3).Children(func() {
		ui.Row(c).Gap(sp2).AlignItems(ui.Center).Children(func() {
			for _, k := range kinds {
				k := k
				active := a.msgKind == k.key
				label := k.label
				if k.n > 0 {
					label = fmt.Sprintf("%s (%d)", k.label, k.n)
				}
				a.pill(c, p, label, active, true, func() {
					a.msgKind = k.key
					a.msgPage = 1
					a.loadMessages(k.key, 1)
				})
			}
			ui.Box(c).Grow(1)
			if len(a.msgs) > 0 {
				if iconButton(c, lucide.CheckCheck(), "全部已读", action.ButtonProps{
					Variant: action.Text, Size: theme.Small,
				}).Clicked() {
					a.markAllRead()
				}
			}
		})

		if a.msgBusy {
			ui.Column(c).Gap(sp2).Children(func() {
				for range 4 {
					display.Skeleton(c, display.SkeletonProps{Height: 68, Animation: display.SkeletonSweep})
				}
			})
			return
		}
		if len(a.msgs) == 0 {
			ui.Box(c).FillWidth().MinHeight(240).Center().Radius(radiusL).
				Background(p.surface2()).Border(1, p.line()).Padding(sp6).Children(func() {
				display.Empty(c, display.EmptyProps{
					Icon: lucide.MailOpen(), Title: "暂无此类消息",
				})
			})
			return
		}

		ui.Column(c).Gap(sp2).Children(func() {
			for i, m := range a.msgs {
				m := m
				row := layout.Block(c, layout.BlockProps{Variant: layout.BlockOutlined}).
					Key(fmt.Sprintf("msg:%d:%s", a.animSeq, m.ID)).
					Padding(sp3, sp4).Radius(radius).Transition(rowEnter(i))
				row.Children(func() {
					ui.Column(c).Gap(sp1).Children(func() {
						ui.Row(c).Gap(sp2).AlignItems(ui.Center).Children(func() {
							if m.Unread {
								ui.Box(c).Size(7, 7).Radius(3.5).Background(p.danger()).Shrink(0)
							}
							t := ui.Text(c, firstNonEmptyStr(m.Title, "(无标题)")).FontSize(13).
								FontWeight(chose(m.Unread, 650, 520)).TextColor(p.text()).SingleLine()
							_ = t
							ui.Box(c).Grow(1)
							if m.From != "" {
								ui.Text(c, m.From).FontSize(11).TextColor(p.dim())
							}
							ui.Text(c, shortDT(m.At)).FontSize(11).TextColor(p.faint())
						})
						if m.Content != "" {
							ui.Text(c, clipRunes(m.Content, 240)).FontSize(12).
								TextColor(p.dim()).Lines(3, 5).LineHeight(1.65)
						}
					})
				})
			}
		})

		if a.msgTotal > 20 {
			cur := a.msgPage
			if cur < 1 {
				cur = 1
			}
			ui.Box(c).Padding(sp2, 0, 0, 0).Children(func() {
				nav.Pagination(c, &cur, nav.PaginationProps{
					Total:    a.msgTotal,
					PageSize: 20,
					Size:     theme.Small,
					Align:    nav.AlignCenter,
				})
			})
			if cur != a.msgPage {
				a.loadMessages(a.msgKind, cur)
			}
		}
	})
}

func (a *App) loadMessages(kind string, page int) {
	if a.svc == nil || !a.svc.HTTP.LoggedIn() {
		return
	}
	if page < 1 {
		page = 1
	}
	a.msgKind = kind
	a.msgPage = page
	a.msgBusy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		list, total, err := a.svc.HTTP.FetchMessages(ctx, kind, page)
		a.post(func() {
			a.msgBusy = false
			if err != nil {
				a.notify("消息加载失败："+err.Error(), 2)
				return
			}
			a.msgs = list
			a.msgTotal = total
		})
	}()
}

func (a *App) markAllRead() {
	if a.svc == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := a.svc.HTTP.MarkAllRead(ctx)
		a.post(func() {
			if err != nil {
				a.notify("标记失败："+err.Error(), 2)
				return
			}
			a.notify("已全部标记为已读", 1)
			a.unread = unreadView{}
			store.PutUnread(store.UnreadCache{})
			for i := range a.msgs {
				a.msgs[i].Unread = false
			}
		})
	}()
}

// ---- 收藏（站点写回 + 本地库同步）----

func (a *App) toggleSiteFavorite(b *reader.Book) {
	if a.svc == nil || b == nil {
		return
	}
	if !a.svc.HTTP.LoggedIn() {
		a.openLogin()
		return
	}
	want := !store.IsFavorited(b.ID)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		err := a.svc.HTTP.SetShelf(ctx, b.ID, want)
		a.post(func() {
			if err != nil {
				a.notify("站点操作失败："+err.Error(), 2)
				return
			}
			if want {
				store.MergeLibrary([]store.ShelfBook{{
					ID: b.ID, Title: b.Title, Author: b.Author, Cover: b.Cover,
					Status: b.Status, Words: b.Words, Chapters: b.ChapterCount(),
					UpdatedAt: b.UpdatedAt, Tags: b.Tags, Favorited: true,
				}}, "local", false)
				a.notify("已加入站点书架", 1)
			} else {
				store.UnfavoriteFromLibrary(b.ID)
				a.notify("已从站点书架移除", 1)
			}
			a.syncAccount()
		})
	}()
}

func trimSpace(s string) string {
	i, j := 0, len(s)
	for i < j && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
		i++
	}
	for j > i && (s[j-1] == ' ' || s[j-1] == '\t' || s[j-1] == '\n' || s[j-1] == '\r') {
		j--
	}
	return s[i:j]
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if trimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func shortDT(s string) string {
	if len(s) >= 16 {
		return s[5:16]
	}
	return s
}

func clipRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

var _ = mygo.Shell.OpenExternal
var _ = catalog.Book{}
