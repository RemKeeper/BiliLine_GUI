package biliapi

import (
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"BiliLine_Windows/internal/musicapi"
)

const libraryPageLimit = 20

func (c *Client) Playlists(uid int64) ([]musicapi.Playlist, error) {
	return c.Lists(uid, 0)
}

func (c *Client) Tracks(id int64) ([]musicapi.Song, error) {
	return c.Videos(musicapi.Playlist{ID: id})
}

type libraryEntry struct {
	ID, MID      int64
	Title, Uname string
	Attr, State  int
	Upper        struct{ MID int64 }
}

func (c *Client) Lists(uid int64, tab int) ([]musicapi.Playlist, error) {
	mid := strconv.FormatInt(uid, 10)
	var path string
	params := url.Values{"up_mid": {mid}}
	switch tab {
	case 0:
		path = "/x/v3/fav/folder/created/list-all"
	case 1:
		path = "/x/v3/fav/folder/collected/list"
		params.Set("platform", "web")
		params.Set("ps", "20")
	case 2:
		return []musicapi.Playlist{{ID: 1, Name: "稍后再看", Kind: tab, MID: uid}}, nil
	case 3:
		path = "/x/relation/followings"
		params = url.Values{"vmid": {mid}, "ps": {"50"}}
	default:
		return nil, errors.New("未知的哔哩哔哩列表类型")
	}

	var lists []musicapi.Playlist
	seen := make(map[int64]bool)
	for pn, offset := 1, 0; pn <= libraryPageLimit; pn++ {
		if tab != 0 {
			params.Set("pn", strconv.Itoa(pn))
		}
		var page struct {
			List         []libraryEntry
			Count, Total int
			HasMore      *bool `json:"has_more"`
		}
		if err := c.get(path, params, false, &page); err != nil {
			return nil, err
		}
		before := len(seen)
		for _, item := range page.List {
			p := musicapi.Playlist{ID: item.ID, Name: item.Title, MID: uid, Kind: tab}
			if tab == 3 {
				p.ID, p.MID, p.Name = item.MID, item.MID, item.Uname
			} else if tab == 1 {
				p.MID = item.Upper.MID
			}
			if p.ID <= 0 || seen[p.ID] {
				continue
			}
			seen[p.ID] = true
			// The collected endpoint also returns other users' favorite folders.
			if tab == 1 && (item.State != 0 || item.Attr != 0) {
				continue
			}
			lists = append(lists, p)
		}
		offset += len(page.List)
		if len(seen) == before || tab == 0 || !libraryMore(page.HasMore, offset, max(page.Count, page.Total)) {
			break
		}
	}
	return lists, nil
}

func libraryMore(flag *bool, offset, total int) bool {
	if flag != nil {
		return *flag
	}
	return offset < total
}

type libraryVideo struct {
	ID, Aid, CID        int64
	Bvid, Title, Author string
	Upper, Owner        struct{ Name string }
	Type, Attr          int
}

func (c *Client) videoPage(p musicapi.Playlist, pn, offset int) ([]libraryVideo, bool, error) {
	id := strconv.FormatInt(p.ID, 10)
	params := url.Values{"pn": {strconv.Itoa(pn)}}
	switch p.Kind {
	case 0, 1:
		path := "/x/v3/fav/resource/list"
		if p.Kind == 0 {
			params.Set("media_id", id)
			params.Set("ps", "40")
		} else {
			path = "/x/space/fav/season/list"
			params.Set("season_id", id)
			params.Set("ps", "20")
		}
		var page struct {
			Medias []libraryVideo
			Info   struct {
				MediaCount int `json:"media_count"`
			}
			HasMore *bool `json:"has_more"`
		}
		err := c.get(path, params, false, &page)
		return page.Medias, libraryMore(page.HasMore, offset+len(page.Medias), page.Info.MediaCount), err
	case 2:
		var watch struct{ List []libraryVideo }
		err := c.get("/x/v2/history/toview", nil, false, &watch)
		return watch.List, false, err
	case 3:
		if p.MID > 0 {
			id = strconv.FormatInt(p.MID, 10)
		}
		params.Set("mid", id)
		params.Set("ps", "30")
		params.Set("order", "pubdate")
		params.Set("keyword", "")
		var uploads struct {
			List struct{ VList []libraryVideo }
			Page struct{ Count int }
		}
		err := c.get("/x/space/wbi/arc/search", params, true, &uploads)
		return uploads.List.VList, offset+len(uploads.List.VList) < uploads.Page.Count, err
	default:
		return nil, false, errors.New("未知的哔哩哔哩列表类型")
	}
}

func (c *Client) Videos(p musicapi.Playlist) ([]musicapi.Song, error) {
	var songs []musicapi.Song
	seen := make(map[int64]bool)
	for pn, offset := 1, 0; pn <= libraryPageLimit; pn++ {
		videos, more, err := c.videoPage(p, pn, offset)
		if err != nil {
			return nil, err
		}
		before := len(seen)
		for _, v := range videos {
			aid, artist := v.Aid, v.Author
			switch p.Kind {
			case 0, 1:
				aid, artist = v.ID, v.Upper.Name
			case 2:
				artist = v.Owner.Name
			}
			if aid <= 0 || seen[aid] {
				continue
			}
			seen[aid] = true
			if strings.TrimSpace(v.Bvid) == "" || (p.Kind == 0 && (v.Attr != 0 || (v.Type != 0 && v.Type != 2))) {
				continue
			}
			songs = append(songs, musicapi.Song{ID: aid, Name: v.Title, Artist: artist, BV: v.Bvid, CID: v.CID})
		}
		offset += len(videos)
		if len(seen) == before || !more {
			break
		}
	}
	return songs, nil
}

var libraryBV = regexp.MustCompile(`\b[Bb][Vv]([A-Za-z0-9]{10})\b`)

func (c *Client) Parts(input string) ([]musicapi.Song, error) {
	match := libraryBV.FindStringSubmatch(input)
	if match == nil {
		return nil, errors.New("请输入有效的 BV 号或视频链接")
	}
	bv := "BV" + match[1]
	var detail struct {
		Aid   int64
		Title string
		Owner struct{ Name string }
		Pages []struct {
			CID  int64
			Part string
		}
	}
	if err := c.get("/x/web-interface/view", url.Values{"bvid": {bv}}, false, &detail); err != nil {
		return nil, err
	}
	var songs []musicapi.Song
	for _, page := range detail.Pages {
		if detail.Aid <= 0 || page.CID <= 0 {
			continue
		}
		name := page.Part
		if strings.TrimSpace(name) == "" {
			name = detail.Title
		}
		songs = append(songs, musicapi.Song{ID: detail.Aid, Name: name, Artist: detail.Owner.Name, BV: bv, CID: page.CID})
	}
	if len(songs) == 0 {
		return nil, errors.New("视频没有可播放的分 P")
	}
	return songs, nil
}
