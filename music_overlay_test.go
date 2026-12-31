package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"BiliLine_Windows/internal/lyrics"
	"BiliLine_Windows/internal/musicapi"
)

func TestOverlayLyricAndQueue(t *testing.T) {
	p := &testMusicPlayer{make(chan string, 1), make(chan string, 1), make(chan struct{}, 1)}
	m := newMusicController(p, func(musicSnapshot) {})
	m.current = &musicSlot{item: musicItem{
		source:    netease,
		requester: "alice",
		song:      musicapi.Song{ID: 1, Name: "晴天", Artist: "周杰伦"},
	}}
	m.state.Playback = "播放中"
	m.lyrics = []lyrics.Line{{Time: 0, Text: "故事的小黄花"}, {Time: 3 * time.Second, Text: "从出生那年就飘着"}}
	m.queue.requests = []musicItem{{keyword: "夜曲", requester: "bob", source: netease}}
	m.storeOverlay()

	view := m.Overlay()
	if !view.Playing || view.Title != "晴天" || view.Artist != "周杰伦" || view.Requester != "alice" {
		t.Fatalf("current = %#v", view)
	}
	if view.Lyric != "故事的小黄花" || !view.HasLyrics {
		t.Fatalf("lyric = %#v", view)
	}
	if len(view.Requests) != 1 || view.Requests[0].Requester != "bob" {
		t.Fatalf("queue = %#v", view.Requests)
	}

	m.lyrics = nil
	m.storeOverlay()
	if got := m.Overlay().Lyric; got != "暂无歌词" {
		t.Fatalf("missing lyric = %q", got)
	}
}

func TestMusicOverlayHTTP(t *testing.T) {
	mux := WebServer()
	req := httptest.NewRequest(http.MethodGet, "/music", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 200 || rec.Body.Len() == 0 {
		t.Fatalf("page status %d len %d", rec.Code, rec.Body.Len())
	}

	req = httptest.NewRequest(http.MethodGet, "/getMusicOverlay", nil)
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("overlay status %d", rec.Code)
	}
	var payload musicOverlay
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Lyric == "" {
		t.Fatal("lyric should default to 暂无歌词")
	}
}
