package main

import (
	"strings"

	"BiliLine_Windows/internal/musicapi"
)

const (
	biliFavorites = iota
	biliSeasons
	biliWatchLater
	biliFollowing
	biliParts
)

func (m *musicController) Library(tab int) {
	m.post(func() {
		if m.state.Source != bilibili || m.state.UID == 0 || tab < 0 || tab > biliParts {
			return
		}
		m.loadLibrary(tab)
	})
}

func (m *musicController) loadLibrary(tab int) {
	m.library++
	m.selection++
	n, uid := m.library, m.state.UID
	m.state.LibraryTab = tab
	m.state.Playlists, m.state.Tracks = nil, nil
	m.state.PlaylistName = ""
	if tab == biliParts {
		m.state.Notice = ""
		return
	}
	m.state.Notice = "正在加载歌单…"
	m.submit(func(api musicService) {
		var lists []musicapi.Playlist
		var err error
		if b, ok := api.(biliService); ok {
			lists, err = b.Lists(uid, tab)
		} else {
			lists, err = api.Playlists(uid)
		}
		m.post(func() {
			if n != m.library {
				return
			}
			if err != nil {
				m.state.Notice = "歌单加载失败，请刷新重试"
				return
			}
			m.state.Playlists = lists
			m.state.Notice = ""
			if tab == biliWatchLater && len(lists) > 0 {
				m.selectList(lists[0])
			}
		})
	})
}

func (m *musicController) Parts(input string) {
	input = strings.TrimSpace(input)
	if input == "" {
		return
	}
	m.post(func() {
		if m.state.Source != bilibili || m.state.User == "" {
			return
		}
		m.loadLibrary(biliParts)
		n := m.library
		m.state.Notice = "正在加载分 P…"
		m.submit(func(api musicService) {
			parts, err := api.(biliService).Parts(input)
			m.post(func() {
				if n != m.library {
					return
				}
				m.state.Notice = ""
				if err != nil || len(parts) == 0 {
					m.state.Notice = "无法加载分 P，请检查 BV 号或视频链接"
					return
				}
				m.state.Tracks = parts
			})
		})
	})
}
