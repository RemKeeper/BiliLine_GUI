package lyrics

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

var errNoLyric = errors.New("暂无歌词")

// Client fetches lyrics from public music APIs. It is safe for concurrent use.
type Client struct {
	http *http.Client
}

func New() *Client {
	return &Client{http: &http.Client{Timeout: 10 * time.Second}}
}

func (c *Client) client() *http.Client {
	if c != nil && c.http != nil {
		return c.http
	}
	return http.DefaultClient
}

// NeteaseByID loads lyrics for a known NetEase song ID.
func (c *Client) NeteaseByID(ctx context.Context, id int64) ([]Line, error) {
	if id <= 0 {
		return nil, errNoLyric
	}
	u := "https://music.163.com/api/song/lyric?os=pc&lv=-1&kv=-1&tv=-1&id=" + strconv.FormatInt(id, 10)
	var r struct {
		Nolyric bool `json:"nolyric"`
		Lrc     struct {
			Lyric string `json:"lyric"`
		} `json:"lrc"`
	}
	if err := c.getJSON(ctx, u, "https://music.163.com/", &r); err != nil {
		return nil, err
	}
	if r.Nolyric {
		return nil, errNoLyric
	}
	lines := ParseLRC(r.Lrc.Lyric)
	if len(lines) == 0 {
		return nil, errNoLyric
	}
	return lines, nil
}

// Match searches NetEase, QQ Music and Kugou the same way bbplayer does, and
// returns the first provider that yields timed lyrics.
func (c *Client) Match(ctx context.Context, keyword string, durationMs int) ([]Line, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, errNoLyric
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	type outcome struct {
		lines []Line
		err   error
	}
	ch := make(chan outcome, 3)
	var wg sync.WaitGroup
	run := func(fn func(context.Context, string, int) ([]Line, error)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			lines, err := fn(ctx, keyword, durationMs)
			select {
			case ch <- outcome{lines, err}:
			case <-ctx.Done():
			}
		}()
	}
	run(c.matchNetease)
	run(c.matchQQ)
	run(c.matchKugou)
	go func() {
		wg.Wait()
		close(ch)
	}()

	var last error
	for item := range ch {
		if item.err == nil && len(item.lines) > 0 {
			cancel()
			return item.lines, nil
		}
		if item.err != nil {
			last = item.err
		}
	}
	if last == nil {
		last = errNoLyric
	}
	return nil, last
}

func (c *Client) matchNetease(ctx context.Context, keyword string, _ int) ([]Line, error) {
	u := "https://music.163.com/api/search/get?type=1&offset=0&limit=10&s=" + url.QueryEscape(keyword)
	var r struct {
		Result struct {
			Songs []struct {
				ID int64 `json:"id"`
			} `json:"songs"`
		} `json:"result"`
	}
	if err := c.getJSON(ctx, u, "https://music.163.com/", &r); err != nil {
		return nil, err
	}
	if len(r.Result.Songs) == 0 || r.Result.Songs[0].ID <= 0 {
		return nil, errNoLyric
	}
	return c.NeteaseByID(ctx, r.Result.Songs[0].ID)
}

type searchHit struct {
	ID       string
	Duration int
}

func (c *Client) matchQQ(ctx context.Context, keyword string, durationMs int) ([]Line, error) {
	body := fmt.Sprintf(`{"comm":{"ct":"19","cv":"1859","uin":"0"},"req":{"method":"DoSearchForQQMusicDesktop","module":"music.search.SearchCgiService","param":{"grp":1,"num_per_page":10,"page_num":1,"query":%s,"search_type":0}}}`, strconv.Quote(keyword))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://u.y.qq.com/cgi-bin/musicu.fcg", strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json;charset=utf-8")
	req.Header.Set("Referer", "https://y.qq.com/")
	req.Header.Set("User-Agent", "Mozilla/5.0")
	var r struct {
		Req struct {
			Data struct {
				Body struct {
					Song struct {
						List []struct {
							MID      string `json:"mid"`
							Interval int    `json:"interval"`
						} `json:"list"`
					} `json:"song"`
				} `json:"body"`
			} `json:"data"`
		} `json:"req"`
	}
	if err := c.doJSON(req, &r); err != nil {
		return nil, err
	}
	hits := make([]searchHit, 0, len(r.Req.Data.Body.Song.List))
	for _, song := range r.Req.Data.Body.Song.List {
		if song.MID != "" {
			hits = append(hits, searchHit{ID: song.MID, Duration: song.Interval})
		}
	}
	best := pickDuration(hits, durationMs)
	if best.ID == "" {
		return nil, errNoLyric
	}
	u := "https://i.y.qq.com/lyric/fcgi-bin/fcg_query_lyric_new.fcg?songmid=" + url.QueryEscape(best.ID) + "&g_tk=5381&format=json&inCharset=utf8&outCharset=utf-8&nobase64=1"
	var lyric struct {
		Lyric string `json:"lyric"`
	}
	if err := c.getJSON(ctx, u, "https://y.qq.com/", &lyric); err != nil {
		return nil, err
	}
	lines := ParseLRC(html.UnescapeString(lyric.Lyric))
	if len(lines) == 0 {
		return nil, errNoLyric
	}
	return lines, nil
}

func (c *Client) matchKugou(ctx context.Context, keyword string, durationMs int) ([]Line, error) {
	q := url.Values{
		"api_ver": {"1"}, "area_code": {"1"}, "correct": {"1"}, "pagesize": {"10"},
		"plat": {"2"}, "tag": {"1"}, "sver": {"5"}, "showtype": {"10"}, "page": {"1"},
		"keyword": {keyword}, "version": {"8990"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://mobilecdn.kugou.com/api/v3/search/song?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "IPhone-8990-searchSong")
	var r struct {
		Status int `json:"status"`
		Data   struct {
			Info []struct {
				Hash     string `json:"hash"`
				Duration int    `json:"duration"`
			} `json:"info"`
		} `json:"data"`
	}
	if err := c.doJSON(req, &r); err != nil {
		return nil, err
	}
	hits := make([]searchHit, 0, len(r.Data.Info))
	for _, song := range r.Data.Info {
		if song.Hash != "" {
			hits = append(hits, searchHit{ID: song.Hash, Duration: song.Duration})
		}
	}
	best := pickDuration(hits, durationMs)
	if best.ID == "" {
		return nil, errNoLyric
	}
	searchURL := "https://krcs.kugou.com/search?ver=1&man=yes&client=mobi&keyword=%20-%20&hash=" + url.QueryEscape(best.ID)
	var cand struct {
		Candidates []struct {
			ID        string `json:"id"`
			AccessKey string `json:"accesskey"`
		} `json:"candidates"`
	}
	if err := c.getJSON(ctx, searchURL, "", &cand); err != nil {
		return nil, err
	}
	if len(cand.Candidates) == 0 || cand.Candidates[0].ID == "" {
		return nil, errNoLyric
	}
	dl := url.Values{"ver": {"1"}, "client": {"mobi"}, "fmt": {"lrc"}, "charset": {"utf8"}, "id": {cand.Candidates[0].ID}, "accesskey": {cand.Candidates[0].AccessKey}}
	var file struct {
		Content string `json:"content"`
	}
	if err := c.getJSON(ctx, "https://lyrics.kugou.com/download?"+dl.Encode(), "", &file); err != nil {
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(file.Content)
	if err != nil {
		return nil, err
	}
	lines := ParseLRC(string(raw))
	if len(lines) == 0 {
		return nil, errNoLyric
	}
	return lines, nil
}

func pickDuration(hits []searchHit, durationMs int) searchHit {
	if len(hits) == 0 {
		return searchHit{}
	}
	best := hits[0]
	if durationMs <= 0 {
		return best
	}
	target := (durationMs + 500) / 1000
	limit := 5
	if len(hits) < limit {
		limit = len(hits)
	}
	for _, hit := range hits[:limit] {
		diff := hit.Duration - target
		if diff < 0 {
			diff = -diff
		}
		if diff <= 3 {
			return hit
		}
	}
	return best
}

func (c *Client) getJSON(ctx context.Context, rawURL, referer string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	req.Header.Set("User-Agent", "BiliLine_GUI/1.0")
	return c.doJSON(req, out)
}

func (c *Client) doJSON(req *http.Request, out any) error {
	resp, err := c.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("歌词请求失败（%d）", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return err
	}
	if json.Unmarshal(body, out) != nil {
		return errors.New("歌词数据无效")
	}
	return nil
}
