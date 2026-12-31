package biliapi

import (
	"errors"
	"net/url"
	"strconv"

	"BiliLine_Windows/internal/musicapi"
)

// PlayMeta is the Bilibili playback identity used for lyric matching.
type PlayMeta struct {
	CID        int64
	DurationMs int
	MusicTitle string
}

// PlayMeta resolves the played part, duration, and recognized BGM title.
func (c *Client) PlayMeta(song musicapi.Song) (PlayMeta, error) {
	params := url.Values{}
	if song.BV != "" {
		params.Set("bvid", song.BV)
	} else if song.ID > 0 {
		params.Set("avid", strconv.FormatInt(song.ID, 10))
	} else {
		return PlayMeta{}, errors.New("无效的哔哩哔哩视频")
	}
	var pages []struct {
		CID      int64
		Duration int
	}
	if err := c.get("/x/player/pagelist", params, false, &pages); err != nil {
		return PlayMeta{}, err
	}
	if len(pages) == 0 {
		return PlayMeta{}, errors.New("找不到视频分 P")
	}
	meta := PlayMeta{CID: song.CID}
	if meta.CID <= 0 {
		meta.CID = pages[0].CID
	}
	for _, page := range pages {
		if page.CID == meta.CID {
			meta.DurationMs = page.Duration * 1000
			break
		}
	}
	if meta.DurationMs == 0 {
		meta.DurationMs = pages[0].Duration * 1000
	}
	if meta.CID <= 0 {
		return meta, errors.New("找不到视频分 P")
	}
	params.Set("cid", strconv.FormatInt(meta.CID, 10))
	var info struct {
		Bgm *struct {
			MusicTitle string `json:"music_title"`
		} `json:"bgm_info"`
	}
	if err := c.get("/x/player/wbi/v2", params, true, &info); err != nil {
		return meta, nil
	}
	if info.Bgm != nil {
		meta.MusicTitle = info.Bgm.MusicTitle
	}
	return meta, nil
}
