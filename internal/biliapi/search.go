package biliapi

import (
	"encoding/json"
	"errors"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"BiliLine_Windows/internal/musicapi"
)

var highlight = regexp.MustCompile(`(?i)</?em\b[^>]*>`)

func searchText(s string) string { return html.UnescapeString(highlight.ReplaceAllString(s, "")) }

func (c *Client) Search(keyword string) ([]musicapi.Song, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, errors.New("请输入搜索关键词")
	}
	var data struct {
		Result []struct {
			Type, Title, Author, Bvid string
			Aid, Cid                  int64
		}
	}
	params := url.Values{"search_type": {"video"}, "keyword": {keyword}, "page": {"1"}}
	if err := c.get("/x/web-interface/wbi/search/type", params, true, &data); err != nil {
		return nil, err
	}
	songs := make([]musicapi.Song, 0, len(data.Result))
	for _, v := range data.Result {
		if v.Type == "ketang" || v.Bvid == "" || v.Aid <= 0 {
			continue
		}
		songs = append(songs, musicapi.Song{ID: v.Aid, BV: v.Bvid, CID: v.Cid, Name: searchText(v.Title), Artist: searchText(v.Author)})
	}
	return songs, nil
}

func (c *Client) Stream(id int64) (string, error) {
	return c.VideoStream(musicapi.Song{ID: id})
}

type audioTrack struct {
	Codecs, BaseURL string
	URL             string `json:"base_url"`
	Bandwidth       int64
}

func (c *Client) VideoStream(song musicapi.Song) (string, error) {
	params := url.Values{}
	if song.BV != "" {
		params.Set("bvid", song.BV)
	} else if song.ID > 0 {
		params.Set("avid", strconv.FormatInt(song.ID, 10))
	} else {
		return "", errors.New("无效的哔哩哔哩视频")
	}
	if song.CID <= 0 {
		var pages []struct{ CID int64 }
		if err := c.get("/x/player/pagelist", params, false, &pages); err != nil {
			return "", err
		}
		if len(pages) == 0 || pages[0].CID <= 0 {
			return "", errors.New("找不到视频分 P")
		}
		song.CID = pages[0].CID
	}
	params.Set("cid", strconv.FormatInt(song.CID, 10))
	params.Set("fnval", "4048")
	params.Set("fnver", "0")
	params.Set("fourk", "1")
	params.Set("qlt", "30280")
	params.Set("voice_balance", "1")
	var play struct {
		Preview json.RawMessage `json:"is_preview"`
		Dash    struct{ Audio []audioTrack }
	}
	if err := c.get("/x/player/wbi/playurl", params, true, &play); err != nil {
		return "", err
	}
	switch string(play.Preview) {
	case "", "0", "false":
	default:
		return "", errors.New("该视频仅提供试看")
	}
	var best string
	var bandwidth int64
	for _, track := range play.Dash.Audio {
		switch strings.ToLower(track.Codecs) {
		case "mp4a.40.2", "mp4a.40.5", "mp4a.40.29":
		default:
			continue
		}
		for _, raw := range []string{track.BaseURL, track.URL} {
			u, err := url.Parse(raw)
			if err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && (best == "" || track.Bandwidth > bandwidth) {
				best, bandwidth = raw, track.Bandwidth
			}
		}
	}
	if best == "" {
		return "", errors.New("此视频没有可用的 AAC 音频")
	}
	return best, nil
}
