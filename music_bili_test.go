package main

import (
	"fmt"
	"testing"

	"BiliLine_Windows/internal/musicapi"
	"github.com/egoist/mygo/ui"
)

type fakeBili struct{ testMusicAPI }

func (fakeBili) Profile() (int64, string, error) { return 42, "B 站用户", nil }
func (fakeBili) Lists(uid int64, tab int) ([]musicapi.Playlist, error) {
	return []musicapi.Playlist{{ID: uid, Kind: tab, Name: fmt.Sprintf("分类%d", tab)}}, nil
}
func (fakeBili) Videos(p musicapi.Playlist) ([]musicapi.Song, error) {
	return []musicapi.Song{{ID: 1, BV: "BV1xx411c7mD", Name: p.Name + "视频"}}, nil
}
func (fakeBili) Parts(input string) ([]musicapi.Song, error) {
	return []musicapi.Song{{ID: 1, BV: input, CID: 100, Name: "第一 P"}, {ID: 1, BV: input, CID: 101, Name: "第二 P"}}, nil
}
func (fakeBili) Search(q string) ([]musicapi.Song, error) {
	return []musicapi.Song{{ID: 7, BV: "BV1xx411c7mD", Name: q}, {ID: 8, BV: "BV1xx411c7mE", Name: "次条"}}, nil
}
func (fakeBili) VideoStream(song musicapi.Song) (string, error) {
	return fmt.Sprintf("%s:%d", song.BV, song.CID), nil
}

func dualController(t *testing.T) (*musicController, *testMusicPlayer, chan musicSnapshot) {
	t.Helper()
	p := &testMusicPlayer{make(chan string, 16), make(chan string, 16), make(chan struct{}, 16)}
	updates := make(chan musicSnapshot, 128)
	m := newMusicController(p, func(s musicSnapshot) { updates <- s })
	m.backends[netease].api = testMusicAPI{}
	m.backends[bilibili].api = fakeBili{}
	m.Start()
	t.Cleanup(m.Stop)
	waitMusic(t, updates, func(s musicSnapshot) bool { return len(s.Playlists) > 0 })
	return m, p, updates
}

func TestBiliRequestKeepsPlaylistAndSource(t *testing.T) {
	m, p, updates := dualController(t)
	m.Play([]musicapi.Song{{ID: 1, Name: "a"}, {ID: 2, Name: "b"}}, 0)
	expectSong(t, p.started, "1")
	expectSong(t, p.prepared, "2")
	m.SwitchSource(bilibili)
	waitMusic(t, updates, func(s musicSnapshot) bool { return s.User == "B 站用户" && s.Current == "a" })
	m.Request("视频", "观众")
	m.Request("第二次", "观众")
	m.SwitchSource(netease)
	waitMusic(t, updates, func(s musicSnapshot) bool { return s.User == "test" && len(s.Pending) == 2 })
	m.Request("9", "主播")
	waitMusic(t, updates, func(s musicSnapshot) bool { return len(s.Pending) == 3 })
	for _, want := range []string{"BV1xx411c7mD:0", "BV1xx411c7mD:0", "9", "2"} {
		p.finish <- struct{}{}
		expectSong(t, p.started, want)
	}
}

func TestBiliLibraryAndPartPlayback(t *testing.T) {
	m, p, updates := dualController(t)
	m.SwitchSource(bilibili)
	for tab := 0; tab < 4; tab++ {
		if tab != 0 {
			m.Library(tab)
		}
		waitMusic(t, updates, func(s musicSnapshot) bool {
			return s.Source == bilibili && len(s.Playlists) == 1 && s.Playlists[0].Kind == tab && (tab != 2 || len(s.Tracks) == 1)
		})
	}
	m.Parts("BV1xx411c7mD")
	var parts []musicapi.Song
	waitMusic(t, updates, func(s musicSnapshot) bool { parts = s.Tracks; return s.LibraryTab == biliParts && len(parts) == 2 })
	m.Play(parts, 1)
	expectSong(t, p.started, "BV1xx411c7mD:101")
	m.SwitchSource(netease)
	waitMusic(t, updates, func(s musicSnapshot) bool { return s.User == "test" })
	m.Logout()
	waitMusic(t, updates, func(s musicSnapshot) bool {
		return s.LoginStatus == "已退出登录" && s.Current == "[B站] 第二 P"
	})
}

func TestBiliMusicTabs(t *testing.T) {
	defer musicState.Set(musicState.Peek())
	old := music
	defer func() { music = old }()
	m, _, updates := dualController(t)
	music = m
	musicState.Set(musicSnapshot{User: "test"})
	view := ui.NewTester(musicView, 920, 720)
	defer view.Close()
	click := func(label string) {
		t.Helper()
		if err := view.Click(label); err != nil {
			t.Fatal(err)
		}
		view.Frame()
	}
	show := func(tab int) {
		t.Helper()
		var state musicSnapshot
		waitMusic(t, updates, func(s musicSnapshot) bool {
			state = s
			return s.Source == bilibili && s.LibraryTab == tab && (tab == 4 || len(s.Playlists) > 0) && (tab != 2 || len(s.Tracks) > 0)
		})
		musicState.Set(state)
		view.Frame()
	}
	click("B 站")
	show(0)
	for i, label := range []string{"收藏夹", "订阅合集", "稍后再看", "关注的 UP 主投稿", "分 P 视频"} {
		if !view.HasText(label) {
			t.Fatalf("missing %s: %v", label, view.Texts())
		}
		if i != 0 {
			click(label)
			show(i)
		}
		if i < 4 && !view.HasText(fmt.Sprintf("分类%d", i)) {
			t.Fatalf("wrong library: %v", view.Texts())
		}
	}
	if !view.HasText("加载分 P") {
		t.Fatal(view.Texts())
	}
}
