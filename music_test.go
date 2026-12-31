package main

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"BiliLine_Windows/internal/musicapi"
)

func TestMusicKeyword(t *testing.T) {
	for msg, want := range map[string]string{"点歌  歌名 歌手  ": "歌名 歌手", "点歌 ": "", "想点歌 晴天": "", "点歌曲目": "", "排队": ""} {
		if got := musicKeyword(msg); got != want {
			t.Errorf("%q: got %q want %q", msg, got, want)
		}
	}
}

type testMusicAPI struct{ musicService }

func (testMusicAPI) Profile() (int64, string, error) { return 1, "test", nil }
func (testMusicAPI) Playlists(int64) ([]musicapi.Playlist, error) {
	return []musicapi.Playlist{{ID: 1, Name: "list"}}, nil
}
func (testMusicAPI) Logout() error { return nil }
func (testMusicAPI) Search(s string) ([]musicapi.Song, error) {
	if s == "missing" {
		return nil, nil
	}
	id, _ := strconv.ParseInt(s, 10, 64)
	return []musicapi.Song{{ID: id, Name: s}}, nil
}
func (testMusicAPI) Stream(id int64) (string, error) {
	if id == 99 {
		return "", errors.New("unavailable")
	}
	return strconv.FormatInt(id, 10), nil
}

type testMusicPlayer struct {
	started, prepared chan string
	finish            chan struct{}
}

func (p *testMusicPlayer) Prepare(ctx context.Context, url string) error {
	select {
	case p.prepared <- url:
	case <-ctx.Done():
	}
	return ctx.Err()
}
func (p *testMusicPlayer) Play(ctx context.Context, url string) error {
	select {
	case p.started <- url:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case <-p.finish:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (*testMusicPlayer) Pause(bool)              {}
func (*testMusicPlayer) Close()                  {}
func (*testMusicPlayer) Position() time.Duration { return 0 }

func testController(t *testing.T) (*musicController, *testMusicPlayer, chan musicSnapshot) {
	t.Helper()
	p := &testMusicPlayer{make(chan string, 16), make(chan string, 16), make(chan struct{}, 16)}
	snap := make(chan musicSnapshot, 128)
	m := newMusicController(p, func(s musicSnapshot) { snap <- s })
	m.backends[netease].api = testMusicAPI{}
	m.Start()
	t.Cleanup(m.Stop)
	waitMusic(t, snap, func(s musicSnapshot) bool { return len(s.Playlists) > 0 })
	return m, p, snap
}
func waitMusic(t *testing.T, updates chan musicSnapshot, match func(musicSnapshot) bool) {
	t.Helper()
	timeout := time.After(3 * time.Second)
	var last musicSnapshot
	for {
		select {
		case last = <-updates:
			if match(last) {
				return
			}
		case <-timeout:
			t.Fatalf("timed out, last state: %+v", last)
		}
	}
}
func expectSong(t *testing.T, ch chan string, want string) {
	t.Helper()
	select {
	case got := <-ch:
		if got != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for %s", want)
	}
}

func TestMusicRequestsResumePlaylist(t *testing.T) {
	m, p, snap := testController(t)
	m.Play([]musicapi.Song{{ID: 1, Name: "a"}, {ID: 2, Name: "b"}, {ID: 3, Name: "c"}}, 0)
	expectSong(t, p.started, "1")
	expectSong(t, p.prepared, "2")
	m.Request("7", "alice")
	m.Request("missing", "bob")
	m.Request("99", "eve")
	m.Request("8", "carol")
	expectSong(t, p.prepared, "7")
	for _, want := range []string{"7", "8", "2", "3"} {
		p.finish <- struct{}{}
		expectSong(t, p.started, want)
	}
	p.finish <- struct{}{}
	waitMusic(t, snap, func(s musicSnapshot) bool { return s.Playback == "播放结束" && len(s.Pending) == 0 })
}

func TestMusicClearSkipAndLogout(t *testing.T) {
	m, p, snap := testController(t)
	m.Play([]musicapi.Song{{ID: 1}, {ID: 2}, {ID: 3}}, 1)
	expectSong(t, p.started, "2")
	expectSong(t, p.prepared, "3")
	m.Toggle()
	m.Request("8", "alice")
	expectSong(t, p.prepared, "8")
	waitMusic(t, snap, func(s musicSnapshot) bool { return s.Paused && len(s.Pending) == 1 })
	m.Clear()
	expectSong(t, p.prepared, "3")
	m.Next()
	expectSong(t, p.started, "3")
	m.Logout()
	waitMusic(t, snap, func(s musicSnapshot) bool {
		return s.LoginStatus == "已退出登录" && s.User == "" && s.Current == "" && len(s.Playlists) == 0
	})
}

type qrTestService struct {
	testMusicAPI
	checks int
}

func (s *qrTestService) Profile() (int64, string, error) {
	if s.checks < 2 {
		return 0, "", nil
	}
	return s.testMusicAPI.Profile()
}

func (*qrTestService) QR() (string, string, error) {
	return "key", "https://music.163.com/login?codekey=key", nil
}

func (s *qrTestService) CheckQR(key string) (int, error) {
	if key != "key" {
		return 0, errors.New("unexpected QR key")
	}
	s.checks++
	if s.checks == 1 {
		return 802, nil
	}
	return 803, nil
}

func TestMusicScanConfirmation(t *testing.T) {
	snap := make(chan musicSnapshot, 32)
	m := newMusicController(&testMusicPlayer{}, func(s musicSnapshot) { snap <- s })
	m.backends[netease].api = &qrTestService{}
	m.Start()
	t.Cleanup(m.Stop)
	waitMusic(t, snap, func(s musicSnapshot) bool { return s.LoginStatus == "请使用网易云音乐 App 扫码登录" })
	m.Login()
	waitMusic(t, snap, func(s musicSnapshot) bool { return s.LoginURL != "" })
	m.CloseView()
	waitMusic(t, snap, func(s musicSnapshot) bool { return s.LoginURL == "" })
	m.Login()
	waitMusic(t, snap, func(s musicSnapshot) bool { return s.LoginStatus == "已扫码，请在手机上确认" })
	waitMusic(t, snap, func(s musicSnapshot) bool { return s.LoginURL == "" && s.User == "test" && len(s.Playlists) == 1 })
}

func TestMusicIdleRequest(t *testing.T) {
	m, p, snap := testController(t)
	m.Request("7", "alice")
	expectSong(t, p.started, "7")
	waitMusic(t, snap, func(s musicSnapshot) bool { return s.Current == "7 · alice 点播" })
	m.Enqueue(musicapi.Song{ID: 8, Name: "eight"})
	p.finish <- struct{}{}
	expectSong(t, p.started, "8")
}
