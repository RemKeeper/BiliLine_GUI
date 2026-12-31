package main

import (
	"context"
	"strings"

	"BiliLine_Windows/internal/audio"
	"BiliLine_Windows/internal/musicapi"
)

type musicItem struct {
	source             musicSource
	song               musicapi.Song
	keyword, requester string
}

func (i musicItem) label() string {
	name := i.keyword
	if i.song.Name != "" {
		name = i.song.Name
		if i.song.Artist != "" {
			name += " - " + i.song.Artist
		}
	}
	if i.requester != "" {
		name += " · " + i.requester + " 点播"
	}
	if i.source == bilibili {
		return "[B站] " + name
	}
	return name
}

// Requests never advance the playlist cursor. Even an unresolved keyword
// reserves its place, so network timing cannot reorder chat messages.
type musicQueue struct {
	source   musicSource
	tracks   []musicapi.Song
	index    int
	requests []musicItem
}

func (q *musicQueue) peek() (musicItem, bool) {
	if len(q.requests) > 0 {
		return q.requests[0], true
	}
	if q.index < len(q.tracks) {
		return musicItem{source: q.source, song: q.tracks[q.index]}, true
	}
	return musicItem{}, false
}

func (q *musicQueue) pop() (musicItem, bool) {
	i, ok := q.peek()
	if ok {
		if len(q.requests) > 0 {
			q.requests = q.requests[1:]
		} else {
			q.index++
		}
	}
	return i, ok
}

type musicSlot struct {
	item   musicItem
	ctx    context.Context
	cancel context.CancelFunc
	url    string
	failed bool
}

func (m *musicController) Request(keyword, user string) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" || len([]rune(keyword)) > 120 {
		return
	}
	m.post(func() { m.enqueue(musicItem{keyword: keyword, requester: user}) })
}

func (m *musicController) Enqueue(s musicapi.Song) {
	m.post(func() { m.enqueue(musicItem{song: s}) })
}

func (m *musicController) canPlay() bool {
	if m.state.User == "" {
		m.state.Notice = "请先登录" + m.state.Source.name()
		return false
	}
	return true
}

func (m *musicController) enqueue(i musicItem) {
	if !m.canPlay() {
		return
	}
	if len(m.queue.requests) >= 100 {
		m.state.Notice = "点歌队列已满"
		return
	}
	i.source = m.state.Source
	m.queue.requests = append(m.queue.requests, i)
	if m.current == nil {
		m.advance()
	} else {
		m.prefetch()
	}
}

func (m *musicController) Play(tracks []musicapi.Song, index int) {
	if index < 0 || index >= len(tracks) {
		return
	}
	m.post(func() {
		if !m.canPlay() {
			return
		}
		pending := m.queue.requests
		m.stopPlayback()
		m.queue = musicQueue{source: m.state.Source, tracks: tracks, index: index}
		m.advance()
		m.queue.requests = pending
		m.prefetch()
	})
}

func (m *musicController) Next() { m.post(m.advance) }
func (m *musicController) Toggle() {
	m.post(func() {
		if m.current == nil {
			return
		}
		m.state.Paused = !m.state.Paused
		m.player.Pause(m.state.Paused)
	})
}
func (m *musicController) Clear() {
	m.post(func() { m.queue.requests = nil; m.prefetch() })
}

func (m *musicController) removeSource(source musicSource) {
	if m.queue.source == source {
		m.queue.tracks = nil
		m.queue.index = 0
	}
	kept := m.queue.requests[:0]
	for _, item := range m.queue.requests {
		if item.source != source {
			kept = append(kept, item)
		}
	}
	m.queue.requests = kept
	m.prefetch()
	if m.current != nil && m.current.item.source == source {
		m.advance()
	}
}

func (m *musicController) stopPlayback() {
	if m.current != nil {
		m.current.cancel()
		m.current = nil
	}
	if m.ahead != nil {
		m.ahead.cancel()
		m.ahead = nil
	}
	m.queue = musicQueue{}
	m.state.Paused = false
	m.lyrics = nil
	m.lyricSeq++
	m.player.Pause(false)
}

func (m *musicController) advance() {
	if m.current != nil {
		m.current.cancel()
	}
	m.current = nil
	m.state.Paused = false
	m.player.Pause(false)
	item, ok := m.queue.pop()
	if !ok {
		m.state.Current = ""
		m.state.Playback = "播放结束"
		m.state.Pending = nil
		m.lyrics = nil
		m.lyricSeq++
		return
	}
	m.state.Current = item.label()
	m.state.Playback = "加载中…"
	if m.ahead != nil {
		m.current, m.ahead = m.ahead, nil
		if m.current.failed {
			m.skipFailed()
			return
		}
		if m.current.url != "" {
			m.startTrack(m.current)
		}
	} else {
		m.current = m.resolve(item)
	}
	m.prefetch()
}

func (m *musicController) prefetch() {
	next, ok := m.queue.peek()
	if m.ahead != nil && (!ok || m.ahead.item != next) {
		m.ahead.cancel()
		m.ahead = nil
	}
	if ok && m.ahead == nil && m.current != nil && m.current.url != "" {
		m.ahead = m.resolve(next)
	}
	m.state.Pending = make([]string, len(m.queue.requests))
	for i, item := range m.queue.requests {
		m.state.Pending[i] = item.label()
	}
}

func (m *musicController) resolve(item musicItem) *musicSlot {
	ctx, cancel := context.WithCancel(m.ctx)
	if item.source == bilibili {
		ctx = audio.WithBilibili(ctx)
	}
	slot := &musicSlot{item: item, ctx: ctx, cancel: cancel}
	m.priorityFor(item.source, ctx, func(api musicService) {
		if ctx.Err() != nil {
			return
		}
		song := item.song
		if item.keyword != "" {
			matches, err := api.Search(item.keyword)
			if err == nil && len(matches) > 0 {
				song = matches[0]
			}
		}
		var url string
		if song.ID > 0 && ctx.Err() == nil {
			var err error
			if b, ok := api.(biliService); ok {
				url, err = b.VideoStream(song)
			} else {
				url, err = api.Stream(song.ID)
			}
			if err != nil {
				url = ""
			}
		}
		m.post(func() {
			if ctx.Err() != nil {
				return
			}
			slot.url = url
			slot.failed = url == ""
			if slot == m.current {
				if slot.failed {
					m.skipFailed()
					return
				}
				slot.item.song = song
				m.startTrack(slot)
				m.prefetch()
			} else if slot == m.ahead && !slot.failed {
				if item.keyword != "" {
					slot.item.song = song
					m.queue.requests[0] = slot.item
					m.prefetch()
				}
				go func() { _ = m.player.Prepare(ctx, url) }()
			}
		})
	})
	return slot
}

func (m *musicController) skipFailed() {
	m.state.Notice = "未找到或无法播放，已跳过：" + m.current.item.label()
	m.advance()
}

func (m *musicController) startTrack(slot *musicSlot) {
	m.state.Current = slot.item.label()
	m.state.Playback = "播放中"
	m.fetchLyrics(slot)
	go func() {
		m.playMu.Lock()
		if slot.ctx.Err() != nil {
			m.playMu.Unlock()
			return
		}
		err := m.player.Play(slot.ctx, slot.url)
		m.playMu.Unlock()
		m.post(func() {
			if slot != m.current {
				return
			}
			if err != nil {
				m.skipFailed()
			} else {
				m.advance()
			}
		})
	}()
}
