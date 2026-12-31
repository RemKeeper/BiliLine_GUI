package main

import (
	"fmt"
	"strings"

	"BiliLine_Windows/internal/audio"
	"BiliLine_Windows/internal/musicapi"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	qrcode "github.com/skip2/go-qrcode"
)

var musicWindow *mygo.Window

func openMusicWindow() {
	if w := musicWindow; w != nil && !w.IsDestroyed() {
		if w.IsMinimized() {
			w.Restore()
		}
		w.Focus()
		return
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title: "直播点歌 · 网易云 / B 站", Width: 920, Height: 720,
		MinWidth: 720, MinHeight: 520, Content: ui.View(musicView),
	})
	musicWindow = w
	setWindowIcon(w)
	w.OnClosed(func() {
		if musicWindow == w {
			musicWindow = nil
			music.CloseView()
		}
	})
	music.Open()
}

func musicView() {
	loggedIn := ui.NewMemo(func() bool { return musicState.Get().User != "" })
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(12), s.Background(s.Palette.Background)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text("点歌音源").Style(s.FontSize(16), s.FontWeight(s.Bold))
			musicTabs(int(musicState.Peek().Source), []string{"网易云音乐", "B 站"}, func(i int) { music.SwitchSource(musicSource(i)) })
			ui.Text(func() string { return musicState.Get().User }).Style(s.Grow(1), s.MaxLines(1), s.TextColor(s.Palette.TextMuted))
			ui.Button("复制展示页").OnClick(func() {
				mygo.Clipboard.WriteText(httpDisplayURL("/music"))
			})
			ui.Button("刷新").OnClick(music.Refresh)
			ui.Show(loggedIn, func() { ui.Button("退出登录").OnClick(music.Logout) })
		})
		ui.Show(func() bool { return musicState.Get().Notice != "" }, func() {
			ui.Text(func() string { return musicState.Get().Notice }).Style(s.MaxLines(2), s.TextColor(s.Palette.TextMuted))
		})
		if !audio.BilibiliAvailable() {
			ui.Show(func() bool { return musicState.Get().Source == bilibili }, func() {
				ui.Text("未检测到 FFmpeg。普通 B 站音频仍可播放，特殊或无法内部解码的音源将无法回退。").Style(s.TextColor(s.Palette.TextMuted))
			})
		}
		tab := ui.NewSignal(0)
		ui.Show(loggedIn, func() { musicLibrary(tab) }, musicLoginView)
		ui.Show(func() bool { return loggedIn.Get() || musicState.Get().Current != "" }, func() { musicControls(tab) })
	})
}

func musicQR(url string) *ui.Bitmap {
	if url == "" {
		return nil
	}
	png, err := qrcode.Encode(url, qrcode.Medium, 384)
	if err != nil {
		return nil
	}
	bmp, _ := ui.DecodeBitmap(png)
	return bmp
}

func musicLoginView() {
	url := ui.NewMemo(func() string { return musicState.Get().LoginURL })
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(14)).Children(func() {
		ui.Text(func() string { return "使用" + musicState.Get().Source.name() + " App 扫码登录" }).Style(s.FontSize(17), s.FontWeight(s.Bold))
		ui.Dynamic(func() {
			if link := url.Get(); link != "" {
				if bmp := musicQR(link); bmp != nil {
					ui.Image(bmp).Fit(ui.Contain).Style(s.Width(192), s.Height(192))
				} else {
					ui.Text("二维码生成失败，请重新获取").Style(s.TextColor(s.Palette.Danger))
				}
			}
		})
		ui.Text(func() string { return musicState.Get().LoginStatus }).Style(s.TextColor(s.Palette.TextMuted))
		ui.PrimaryButton(func() string {
			if url.Get() != "" {
				return "更换二维码"
			}
			return "获取二维码"
		}).OnClick(music.Login)
	})
}

func musicTabs(initial int, labels []string, change func(int)) {
	selected := ui.NewSignal(initial)
	ui.Segmented(selected, labels...).FillEqually()
	ui.Effect(func() {
		if i := selected.Get(); i != initial {
			initial = i
			change(i)
		}
	})
}

func musicLibrary(tab *ui.Signal[int]) {
	keyword := ui.NewSignal("")
	ui.Segmented(tab, "我的歌单", "搜索歌曲", "待播队列").FillEqually()
	ui.TabPanels(tab, func() {
		ui.Show(func() bool { return musicState.Get().Source == bilibili }, biliLibraryView, musicPlaylistsView)
	}, func() {
		pager := newMusicPager()
		search := func() {
			if q := strings.TrimSpace(keyword.Peek()); q != "" {
				pager.goTo(0)
				music.Search(q)
			}
		}
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.TextInput(keyword).Placeholder("输入歌曲名或歌手，按回车搜索").OnSubmit(search).Style(s.Grow(1))
			ui.PrimaryButton("搜索").Disabled(func() bool { return strings.TrimSpace(keyword.Get()) == "" }).OnClick(search)
		})
		musicSongsView(pager, func() []musicapi.Song { return musicState.Get().Results }, "暂无搜索结果", func(bv string) {
			music.Parts(bv)
			tab.Set(0)
		})
	}, musicPendingView).Style(s.Width(s.Fill), s.Gap(10))
}

func musicControls(tab *ui.Signal[int]) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(12), s.Gap(8), s.Align(s.Center), s.Background(s.Palette.Surface), s.Radius(10)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Text(func() string {
				if current := musicState.Get().Current; current != "" {
					return current
				}
				return "暂无播放歌曲"
			}).Style(s.FontWeight(s.Bold), s.MaxLines(1))
			ui.Text(func() string { return musicState.Get().Playback }).Style(s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
		})
		ui.Button(func() string { return fmt.Sprintf("待播 %d", len(musicState.Get().Pending)) }).Disabled(func() bool { return musicState.Get().User == "" }).OnClick(func() { tab.Set(2) })
		ui.PrimaryButton(func() string {
			if musicState.Get().Paused {
				return "继续"
			}
			return "暂停"
		}).Disabled(func() bool { return musicState.Get().Current == "" }).OnClick(music.Toggle)
		ui.Button("下一首").Disabled(func() bool { return musicState.Get().Current == "" && len(musicState.Get().Pending) == 0 }).OnClick(music.Next)
	})
}

func biliLibraryView() {
	selected := ui.NewSignal(musicState.Peek().LibraryTab)
	ui.Segmented(selected, "收藏夹", "订阅合集", "稍后再看", "关注的 UP 主投稿", "分 P 视频").Style(s.Width(s.Fill))
	ui.Effect(func() {
		if i := selected.Get(); i != musicState.Peek().LibraryTab {
			music.Library(i)
		}
	})
	active := ui.NewMemo(func() int { return musicState.Get().LibraryTab })
	ui.Effect(func() { selected.Set(active.Get()) })
	ui.Show(func() bool { return musicState.Get().LibraryTab == biliParts }, func() {
		input := ui.NewSignal("")
		pager := newMusicPager()
		load := func() { pager.goTo(0); music.Parts(input.Peek()) }
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.TextInput(input).Placeholder("输入 BV 号或 B 站视频链接").OnSubmit(load).Style(s.Grow(1))
			ui.Button("加载分 P").OnClick(load)
		})
		musicSongsView(pager, func() []musicapi.Song { return musicState.Get().Tracks }, "输入视频地址后选择分 P", nil)
	}, func() {
		ui.Dynamic(func() { active.Get(); musicPlaylistsView() })
	})
}

func musicPlaylistsView() {
	tracks := newMusicPager()
	ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(16)).Children(func() {
		ui.Column().Style(s.Width(242), s.Height(s.Fill), s.Gap(8)).Children(func() {
			ui.Text("歌单列表").Style(s.FontWeight(s.Bold))
			musicList(newMusicPager(), func() []musicapi.Playlist { return musicState.Get().Playlists }, "暂无歌单", func(_ int, p musicapi.Playlist) {
				ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center), s.Padding(6), s.Background(s.Palette.Surface), s.Radius(6)).Children(func() {
					ui.Text(p.Name).Style(s.Grow(1), s.Basis(0), s.MaxLines(2))
					ui.Button("查看").OnClick(func() {
						tracks.goTo(0)
						music.Select(p)
					})
				})
			})
		})
		ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill), s.Gap(8)).Children(func() {
			ui.Text(func() string {
				if name := musicState.Get().PlaylistName; name != "" {
					return name
				}
				return "请选择左侧歌单"
			}).Style(s.FontWeight(s.Bold), s.MaxLines(1))
			musicSongsView(tracks, func() []musicapi.Song { return musicState.Get().Tracks }, "暂无歌曲", music.Parts)
		})
	})
}

func musicSongsView(pager *musicPager, songs func() []musicapi.Song, empty string, parts func(string)) {
	musicList(pager, songs, empty, func(index int, song musicapi.Song) {
		ui.Row().Style(s.Width(s.Fill), s.Padding(8), s.Gap(8), s.Align(s.Center), s.Background(s.Palette.Surface), s.Radius(6)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Text(song.Name).Style(s.MaxLines(1), s.FontWeight(s.Medium))
				ui.Text(song.Artist).Style(s.MaxLines(1), s.TextColor(s.Palette.TextMuted), s.FontSize(12))
			})
			if song.BV != "" && parts != nil {
				ui.Button("分 P").OnClick(func() { parts(song.BV) })
			}
			ui.Button("加入队列").OnClick(func() { music.Enqueue(song) })
			ui.PrimaryButton("从此播放").OnClick(func() {
				all := songs()
				if index < len(all) && all[index] == song {
					music.Play(all, index)
				}
			})
		})
	})
}

func musicPendingView() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
		ui.Text("待播歌曲 · 点歌人").Style(s.FontWeight(s.Bold))
		ui.Button("清空待播").Disabled(func() bool { return len(musicState.Get().Pending) == 0 }).OnClick(music.Clear)
	})
	musicList(newMusicPager(), func() []string { return musicState.Get().Pending }, "暂无待播歌曲", func(index int, label string) {
		ui.Text(fmt.Sprintf("%d.  %s", index+1, label)).Style(s.Width(s.Fill), s.Padding(10), s.Background(s.Palette.Surface), s.Radius(6))
	})
}

const musicPageSize = 24

type musicPager struct {
	page   *ui.Signal[int]
	scroll *ui.ScrollState
}

func newMusicPager() *musicPager {
	return &musicPager{ui.NewSignal(0), ui.NewScrollState()}
}

func (p *musicPager) goTo(page int) {
	p.page.Set(page)
	p.scroll.ScrollTo(0, 0)
}

func musicPageBounds(count, page int) (first, end, pages int) {
	pages = max(1, (count+musicPageSize-1)/musicPageSize)
	first = min(max(0, page), pages-1) * musicPageSize
	return first, min(first+musicPageSize, count), pages
}

func musicList[T comparable](pager *musicPager, items func() []T, empty string, render func(int, T)) {
	type row struct {
		index int
		value T
	}
	ui.Show(func() bool { return len(items()) > musicPageSize }, func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			page := func() int { return min(pager.page.Get(), (len(items())-1)/musicPageSize) }
			ui.Button("上页").Disabled(func() bool { return page() == 0 }).OnClick(func() { pager.goTo(page() - 1) })
			ui.Text(func() string {
				_, _, pages := musicPageBounds(len(items()), page())
				return fmt.Sprintf("%d / %d", page()+1, pages)
			}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.Button("下页").Disabled(func() bool { return (page()+1)*musicPageSize >= len(items()) }).OnClick(func() { pager.goTo(page() + 1) })
		})
	})
	ui.ScrollView().TrackScroll(pager.scroll).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Show(func() bool { return len(items()) == 0 }, func() {
				ui.Text(empty).Style(s.Padding(12), s.TextColor(s.Palette.TextMuted))
			})
			ui.For(func() []row {
				all := items()
				start, end, _ := musicPageBounds(len(all), pager.page.Get())
				rows := make([]row, end-start)
				for i := range rows {
					rows[i] = row{start + i, all[start+i]}
				}
				return rows
			}, func(r row) row { return r }, func(r row) { render(r.index, r.value) })
		})
	})
}
