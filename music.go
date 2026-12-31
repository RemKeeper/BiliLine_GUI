package main

import (
	"context"
	"strings"
	"sync"
	"time"

	"BiliLine_Windows/internal/audio"
	"BiliLine_Windows/internal/biliapi"
	"BiliLine_Windows/internal/lyrics"
	"BiliLine_Windows/internal/musicapi"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type musicSource int

const (
	netease musicSource = iota
	bilibili
)

func (s musicSource) name() string {
	if s == bilibili {
		return "哔哩哔哩"
	}
	return "网易云音乐"
}

type musicSnapshot struct {
	Source                                        musicSource
	LibraryTab                                    int
	UID                                           int64
	User, LoginURL, LoginStatus, Notice, Playback string
	Playlists                                     []musicapi.Playlist
	Tracks, Results                               []musicapi.Song
	PlaylistName, Current                         string
	Paused                                        bool
	Pending                                       []string
}

var musicState = ui.NewSignalFunc(musicSnapshot{}, func(a, b musicSnapshot) bool { return false })
var music = func() *musicController {
	m := newMusicController(audio.New(), func(s musicSnapshot) {
		mygo.RunOnMain(func() { musicState.Set(s) })
	})
	m.loadLyrics = loadTrackLyrics
	return m
}()

type musicService interface {
	QR() (string, string, error)
	CheckQR(string) (int, error)
	Profile() (int64, string, error)
	Logout() error
	Playlists(int64) ([]musicapi.Playlist, error)
	Tracks(int64) ([]musicapi.Song, error)
	Search(string) ([]musicapi.Song, error)
	Stream(int64) (string, error)
}

type biliService interface {
	musicService
	Lists(int64, int) ([]musicapi.Playlist, error)
	Videos(musicapi.Playlist) ([]musicapi.Song, error)
	Parts(string) ([]musicapi.Song, error)
	VideoStream(musicapi.Song) (string, error)
}

var _ biliService = (*biliapi.Client)(nil)

type musicPlayer interface {
	Prepare(context.Context, string) error
	Play(context.Context, string) error
	Pause(bool)
	Close()
	Position() time.Duration
}

// Only the controller loop mutates state. API work is serialized separately so
// a slow search cannot hold up pause, skip, or an already buffered transition.
type musicController struct {
	ctx                      context.Context
	cancel                   context.CancelFunc
	once                     sync.Once
	events                   chan func()
	backends                 [2]musicBackend
	library                  int
	player                   musicPlayer
	publish                  func(musicSnapshot)
	state                    musicSnapshot
	login, selection, search int
	gettingQR                bool
	queue                    musicQueue
	current, ahead           *musicSlot
	playMu                   sync.Mutex
	loadLyrics               func(context.Context, musicSource, musicapi.Song) []lyrics.Line
	lyrics                   []lyrics.Line
	lyricSeq                 int
	overlayMu                sync.RWMutex
	overlay                  musicOverlay
	overlayLines             []lyrics.Line
}

type musicBackend struct {
	api          musicService
	jobs, urgent chan func(musicService)
}

func newMusicController(p musicPlayer, publish func(musicSnapshot)) *musicController {
	ctx, cancel := context.WithCancel(context.Background())
	m := &musicController{ctx: ctx, cancel: cancel, player: p, publish: publish, events: make(chan func(), 128)}
	for i := range m.backends {
		m.backends[i] = musicBackend{jobs: make(chan func(musicService), 8), urgent: make(chan func(musicService), 4)}
	}
	return m
}

func (m *musicController) Start() {
	m.once.Do(func() {
		go m.runAPI(netease)
		go m.runAPI(bilibili)
		// RunOnMain waits for the UI thread. Keep it out of the event loop
		// and coalesce snapshots during bursts of chat messages.
		updates := make(chan musicSnapshot)
		go func() {
			for snapshot := range updates {
				m.publish(snapshot)
			}
		}()
		go func() {
			defer close(updates)
			var out chan musicSnapshot
			for {
				select {
				case <-m.ctx.Done():
					return
				case event := <-m.events:
					event()
					m.storeOverlay()
					out = updates
				case out <- m.state:
					out = nil
				}
			}
		}()
		m.Refresh()
	})
}

func (m *musicController) runAPI(source musicSource) {
	b := &m.backends[source]
	for m.ctx.Err() == nil {
		var job func(musicService)
		select {
		case job = <-b.urgent:
		default:
			select {
			case <-m.ctx.Done():
				return
			case job = <-b.urgent:
			case job = <-b.jobs:
			}
		}
		if b.api == nil {
			var err error
			if source == bilibili {
				b.api, err = biliapi.New()
			} else {
				b.api, err = musicapi.New()
			}
			if err != nil {
				b.api = nil
				m.post(func() {
					if m.state.Source == source {
						m.state.LoginStatus = "无法初始化登录存储，请检查用户目录权限"
					}
				})
				continue
			}
		}
		job(b.api)
	}
}

func (m *musicController) Stop() {
	m.cancel()
	m.playMu.Lock()
	defer m.playMu.Unlock()
	m.player.Close()
}

func (m *musicController) post(f func()) {
	select {
	case m.events <- f:
	case <-m.ctx.Done():
	}
}

func (m *musicController) submit(job func(musicService)) {
	select {
	case m.backends[m.state.Source].jobs <- job:
	default:
		m.state.Notice = "音乐服务繁忙，请稍后重试"
	}
}

// Playback and sign-out must not be dropped behind repeated UI searches.
func (m *musicController) priority(ctx context.Context, job func(musicService)) {
	m.priorityFor(m.state.Source, ctx, job)
}

func (m *musicController) priorityFor(source musicSource, ctx context.Context, job func(musicService)) {
	urgent := m.backends[source].urgent
	select {
	case urgent <- job:
	default:
		go func() {
			select {
			case urgent <- job:
			case <-ctx.Done():
			}
		}()
	}
}

func (m *musicController) Open() { m.Start() }
func (m *musicController) CloseView() {
	m.post(func() {
		if m.gettingQR || m.state.LoginURL != "" {
			m.gettingQR = false
			m.login++
			m.state.LoginURL = ""
			m.state.LoginStatus = "请重新获取二维码"
		}
	})
}

func (m *musicController) Refresh() { m.post(m.refresh) }
func (m *musicController) refresh() {
	m.gettingQR = false
	m.login++
	n := m.login
	m.state.LoginURL = ""
	m.state.LoginStatus = "正在检查登录状态…"
	m.submit(func(api musicService) {
		id, name, err := api.Profile()
		m.post(func() {
			if n != m.login {
				return
			}
			if err != nil {
				m.state.LoginStatus = "获取登录状态失败，请刷新重试"
				m.state.Notice = m.state.LoginStatus
				return
			}
			if id == 0 {
				m.reset()
				m.state.LoginStatus = "请使用" + m.state.Source.name() + " App 扫码登录"
				return
			}
			m.state.UID, m.state.User = id, name
			m.state.LoginStatus = "已登录"
			m.loadLibrary(m.state.LibraryTab)
		})
	})
}

func (m *musicController) Login() {
	m.post(func() {
		if m.state.User != "" {
			return
		}
		m.login++
		n := m.login
		m.state.LoginURL = ""
		m.gettingQR = true
		m.state.LoginStatus = "正在获取二维码…"
		m.priority(m.ctx, func(api musicService) {
			key, url, err := api.QR()
			m.post(func() {
				if n != m.login {
					return
				}
				m.gettingQR = false
				if err != nil || key == "" || url == "" {
					m.state.LoginStatus = "二维码获取失败，请重试"
					return
				}
				m.state.LoginURL = url
				m.state.LoginStatus = "等待扫码"
				m.pollQR(n, key, time.Now().Add(3*time.Minute))
			})
		})
	})
}

func (m *musicController) pollQR(n int, key string, deadline time.Time) {
	time.AfterFunc(2*time.Second, func() {
		m.post(func() {
			if n != m.login {
				return
			}
			if time.Now().After(deadline) {
				m.state.LoginURL = ""
				m.state.LoginStatus = "二维码已过期，请重新获取"
				return
			}
			m.priority(m.ctx, func(api musicService) {
				status, err := api.CheckQR(key)
				m.post(func() {
					if n != m.login {
						return
					}
					if err != nil {
						m.state.LoginStatus = "登录检查失败，请重新获取二维码"
						m.state.LoginURL = ""
						return
					}
					switch status {
					case 801, 802:
						if status == 802 {
							m.state.LoginStatus = "已扫码，请在手机上确认"
						}
						m.pollQR(n, key, deadline)
					case 803:
						m.refresh()
					default:
						m.state.LoginStatus = "二维码已失效，请重新获取"
						m.state.LoginURL = ""
					}
				})
			})
		})
	})
}

func (m *musicController) reset() {
	m.library++
	m.selection++
	m.search++
	m.gettingQR = false
	m.state = musicSnapshot{Source: m.state.Source, Current: m.state.Current, Playback: m.state.Playback, Pending: m.state.Pending, Paused: m.state.Paused}
}

func (m *musicController) SwitchSource(source musicSource) {
	m.post(func() {
		if source == m.state.Source || (source != bilibili && source != netease) {
			return
		}
		m.reset()
		m.state.Source = source
		m.refresh()
	})
}

func (m *musicController) Logout() {
	m.post(func() {
		m.login++
		m.removeSource(m.state.Source)
		m.reset()
		m.state.LoginStatus = "正在退出…"
		n := m.login
		m.priority(m.ctx, func(api musicService) {
			err := api.Logout()
			m.post(func() {
				if n != m.login {
					return
				}
				if err != nil {
					m.state.LoginStatus = "清除本地登录信息失败"
					return
				}
				m.state.LoginStatus = "已退出登录"
			})
		})
	})
}

func (m *musicController) Select(p musicapi.Playlist) {
	m.post(func() { m.selectList(p) })
}

func (m *musicController) selectList(p musicapi.Playlist) {
	m.selection++
	n := m.selection
	m.state.PlaylistName = p.Name
	m.state.Tracks = nil
	m.state.Notice = "正在加载歌曲…"
	m.submit(func(api musicService) {
		var tracks []musicapi.Song
		var err error
		if b, ok := api.(biliService); ok {
			tracks, err = b.Videos(p)
		} else {
			tracks, err = api.Tracks(p.ID)
		}
		m.post(func() {
			if n != m.selection {
				return
			}
			m.state.Tracks = tracks
			m.state.Notice = ""
			if err != nil {
				m.state.Notice = "歌曲加载失败，请重试"
			}
		})
	})
}

func (m *musicController) Search(keyword string) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return
	}
	m.post(func() {
		m.search++
		n := m.search
		m.state.Results = nil
		m.state.Notice = "正在搜索…"
		m.submit(func(api musicService) {
			results, err := api.Search(keyword)
			m.post(func() {
				if n != m.search {
					return
				}
				m.state.Results = results
				m.state.Notice = ""
				if err != nil {
					m.state.Notice = "搜索失败，请重试"
				} else if len(results) == 0 {
					m.state.Notice = "没有找到相关歌曲"
				}
			})
		})
	})
}
