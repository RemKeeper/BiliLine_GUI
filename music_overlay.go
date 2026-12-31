package main

import (
	"context"
	"sync"

	"BiliLine_Windows/internal/biliapi"
	"BiliLine_Windows/internal/lyrics"
	"BiliLine_Windows/internal/musicapi"
)

type overlayTrack struct {
	Title, Artist, Requester, Source, Label string
}

type musicOverlay struct {
	Playing                          bool
	Paused                           bool
	Title, Artist, Requester, Source string
	Lyric                            string
	HasLyrics                        bool
	PositionMs                       int64
	Requests, Upcoming               []overlayTrack
}

var (
	lyricClient   = lyrics.New()
	lyricBiliOnce sync.Once
	lyricBili     *biliapi.Client
)

func biliLyricClient() *biliapi.Client {
	lyricBiliOnce.Do(func() {
		c, err := biliapi.New()
		if err == nil {
			lyricBili = c
		}
	})
	return lyricBili
}

func loadTrackLyrics(ctx context.Context, source musicSource, song musicapi.Song) []lyrics.Line {
	if source == bilibili {
		return loadBilibiliLyrics(ctx, song)
	}
	if song.ID <= 0 {
		return nil
	}
	lines, err := lyricClient.NeteaseByID(ctx, song.ID)
	if err != nil {
		return nil
	}
	return lines
}

func loadBilibiliLyrics(ctx context.Context, song musicapi.Song) []lyrics.Line {
	keyword := lyrics.CleanKeyword(song.Name)
	duration := song.Duration
	if client := biliLyricClient(); client != nil {
		if meta, err := client.PlayMeta(song); err == nil {
			if meta.DurationMs > 0 {
				duration = meta.DurationMs
			}
			if title := lyrics.MusicTitle(meta.MusicTitle); title != "" {
				keyword = title
			}
		}
	}
	if keyword == "" {
		keyword = lyrics.CleanKeyword(song.Artist + " " + song.Name)
	}
	lines, err := lyricClient.Match(ctx, keyword, duration)
	if err != nil {
		return nil
	}
	return lines
}

func (m *musicController) fetchLyrics(slot *musicSlot) {
	m.lyrics = nil
	m.lyricSeq++
	seq := m.lyricSeq
	if m.loadLyrics == nil || slot == nil {
		return
	}
	song := slot.item.song
	source := slot.item.source
	ctx := slot.ctx
	go func() {
		lines := m.loadLyrics(ctx, source, song)
		m.post(func() {
			if seq != m.lyricSeq || slot != m.current {
				return
			}
			m.lyrics = lines
		})
	}()
}

func overlayItem(item musicItem) overlayTrack {
	title := item.song.Name
	if title == "" {
		title = item.keyword
	}
	return overlayTrack{
		Title:     title,
		Artist:    item.song.Artist,
		Requester: item.requester,
		Source:    item.source.name(),
		Label:     item.label(),
	}
}

func (m *musicController) storeOverlay() {
	view := musicOverlay{Lyric: lyrics.Missing(), Requests: []overlayTrack{}, Upcoming: []overlayTrack{}}
	if m.current != nil {
		item := m.current.item
		view.Playing = m.state.Playback == "播放中" || m.state.Playback == "加载中…"
		view.Paused = m.state.Paused
		view.Title = item.song.Name
		if view.Title == "" {
			view.Title = item.keyword
		}
		if view.Title == "" {
			view.Title = m.state.Current
		}
		view.Artist = item.song.Artist
		view.Requester = item.requester
		view.Source = item.source.name()
		view.HasLyrics = len(m.lyrics) > 0
		view.Lyric = lyrics.Current(m.lyrics, m.player.Position())
	}
	for _, item := range m.queue.requests {
		view.Requests = append(view.Requests, overlayItem(item))
	}
	if m.queue.index < len(m.queue.tracks) {
		end := m.queue.index + 8
		if end > len(m.queue.tracks) {
			end = len(m.queue.tracks)
		}
		for _, song := range m.queue.tracks[m.queue.index:end] {
			view.Upcoming = append(view.Upcoming, overlayItem(musicItem{source: m.queue.source, song: song}))
		}
	}
	m.overlayMu.Lock()
	m.overlay = view
	m.overlayLines = append([]lyrics.Line(nil), m.lyrics...)
	m.overlayMu.Unlock()
}

func (m *musicController) Overlay() musicOverlay {
	m.overlayMu.RLock()
	view := m.overlay
	lines := append([]lyrics.Line(nil), m.overlayLines...)
	m.overlayMu.RUnlock()
	if view.Requests == nil {
		view.Requests = []overlayTrack{}
	}
	if view.Upcoming == nil {
		view.Upcoming = []overlayTrack{}
	}
	if view.Playing {
		pos := m.player.Position()
		view.PositionMs = pos.Milliseconds()
		view.HasLyrics = len(lines) > 0
		view.Lyric = lyrics.Current(lines, pos)
	}
	if view.Lyric == "" {
		view.Lyric = lyrics.Missing()
	}
	return view
}

func currentMusicOverlay() musicOverlay {
	if music == nil {
		return musicOverlay{Lyric: lyrics.Missing(), Requests: []overlayTrack{}, Upcoming: []overlayTrack{}}
	}
	return music.Overlay()
}
