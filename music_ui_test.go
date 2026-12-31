package main

import (
	"fmt"
	"testing"

	"BiliLine_Windows/internal/musicapi"
	"github.com/egoist/mygo/ui"
)

func TestMusicQRAndLoginStatus(t *testing.T) {
	const url = "https://example.invalid/login?key=test"
	if musicQR("") != nil || musicQR(url) == nil {
		t.Fatal("expected a QR bitmap only for a nonempty login URL")
	}
	defer musicState.Set(musicState.Peek())
	state := musicSnapshot{LoginURL: url, LoginStatus: "等待扫码"}
	musicState.Set(state)
	view := ui.NewTester(musicView, 720, 520)
	defer view.Close()
	for _, status := range []string{"等待扫码", "已扫码，请在手机上确认", "二维码已过期，请重新获取"} {
		state.LoginStatus = status
		musicState.Set(state)
		view.Frame()
		if !view.HasText(status) {
			t.Fatalf("missing login state %q: %v", status, view.Texts())
		}
	}
	state.LoginURL = ""
	musicState.Set(state)
	view.Frame()
	if !view.HasExactText("获取二维码") {
		t.Fatalf("missing QR retry action: %v", view.Texts())
	}
}

func TestMusicLibraryNavigation(t *testing.T) {
	defer musicState.Set(musicState.Peek())
	state := musicSnapshot{
		User: "主播", Playlists: []musicapi.Playlist{{ID: 3, Name: "直播收藏"}}, PlaylistName: "直播收藏",
		Current: "正在播放的歌", Paused: true, Pending: []string{"待播歌曲 · 小明", "待播歌曲 · 小明"},
		Results: []musicapi.Song{{ID: 99, Name: "搜索命中", Artist: "歌手"}},
	}
	for i := 0; i <= musicPageSize; i++ {
		state.Tracks = append(state.Tracks, musicapi.Song{ID: int64(i + 1), Name: fmt.Sprintf("曲目%03d", i)})
	}
	musicState.Set(state)
	view := ui.NewTester(musicView, 920, 720)
	defer view.Close()
	check := func(labels ...string) {
		t.Helper()
		for _, label := range labels {
			if !view.HasText(label) {
				t.Fatalf("missing %q: %v", label, view.Texts())
			}
		}
	}
	click := func(label string) {
		t.Helper()
		if err := view.Click(label); err != nil {
			t.Fatal(err)
		}
		view.Frame()
	}
	check("主播", "直播收藏", "曲目000", "从此播放", "加入队列", "正在播放的歌", "继续", "下一首", "退出登录")
	last := fmt.Sprintf("曲目%03d", musicPageSize)
	if view.HasText(last) {
		t.Fatal("rendered songs beyond the first page")
	}
	click("下页")
	check(last, "2 / 2")
	click("搜索歌曲")
	check("搜索命中", "歌手")
	click("待播队列")
	check("1.  待播歌曲 · 小明", "2.  待播歌曲 · 小明", "清空待播")
	state.Pending = nil
	state.Paused = false
	musicState.Set(state)
	view.Frame()
	check("暂无待播歌曲", "暂停")
}

func TestMusicPageBounds(t *testing.T) {
	n := musicPageSize
	for _, tc := range []struct{ count, page, first, end, pages int }{
		{0, 0, 0, 0, 1}, {n, 0, 0, n, 1}, {2 * n, 1, n, 2 * n, 2},
		{n + 1, 5, n, n + 1, 2}, {10 * n, -1, 0, n, 10},
	} {
		first, end, pages := musicPageBounds(tc.count, tc.page)
		if first != tc.first || end != tc.end || pages != tc.pages {
			t.Errorf("musicPageBounds(%d, %d) = (%d, %d, %d)", tc.count, tc.page, first, end, pages)
		}
	}
}
