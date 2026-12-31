package musicapi

import (
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
)

type Song struct {
	ID           int64
	Name, Artist string
	BV           string
	CID          int64
	Duration     int // milliseconds
}
type Playlist struct {
	ID   int64
	Name string
	Kind int
	MID  int64
}
type artist struct{ Name string }
type track struct {
	ID          int64
	Name        string
	Dt          int
	Ar, Artists []artist
}

func (s track) song() Song {
	artists := s.Ar
	if len(artists) == 0 {
		artists = s.Artists
	}
	var names []string
	for _, a := range artists {
		if a.Name != "" {
			names = append(names, a.Name)
		}
	}
	return Song{ID: s.ID, Name: s.Name, Artist: strings.Join(names, " / "), Duration: s.Dt}
}
func idString(id int64) string { return strconv.FormatInt(id, 10) }

func (c *Client) Playlists(uid int64) ([]Playlist, error) {
	var lists []Playlist
	seen := make(map[int64]bool)
	for offset := 0; ; {
		var r struct {
			result
			Playlist []Playlist
			More     bool
		}
		_, err := c.post(web+"user/playlist", map[string]string{"uid": idString(uid), "limit": "100", "offset": strconv.Itoa(offset)}, &r)
		if err != nil {
			return nil, err
		}
		if err = r.check(); err != nil {
			return nil, err
		}
		before := len(lists)
		for _, p := range r.Playlist {
			if !seen[p.ID] && p.ID > 0 {
				lists = append(lists, p)
				seen[p.ID] = true
			}
		}
		if !r.More {
			return lists, nil
		}
		if len(lists) == before {
			return nil, invalidResponse
		}
		offset += len(r.Playlist)
	}
}

func (c *Client) Search(keyword string) ([]Song, error) {
	var r struct {
		result
		Result struct{ Songs []track }
	}
	_, err := c.post(web+"cloudsearch/pc", map[string]string{"s": strings.TrimSpace(keyword), "type": "1", "limit": "50", "offset": "0"}, &r)
	if err != nil {
		return nil, err
	}
	if err = r.check(); err != nil {
		return nil, err
	}
	songs := make([]Song, 0, len(r.Result.Songs))
	for _, s := range r.Result.Songs {
		if s.ID > 0 {
			songs = append(songs, s.song())
		}
	}
	return songs, nil
}

func (c *Client) Tracks(pid int64) ([]Song, error) {
	var r struct {
		result
		Playlist *struct {
			TrackIDs []struct{ ID int64 }
			Tracks   []track
		}
	}
	_, err := c.post(web+"v6/playlist/detail", map[string]string{"id": idString(pid), "n": "500", "s": "0"}, &r)
	if err != nil {
		return nil, err
	}
	if err = r.check(); err != nil {
		return nil, err
	}
	if r.Playlist == nil {
		return nil, invalidResponse
	}
	p := r.Playlist
	available := make(map[int64]Song, len(p.Tracks))
	for _, s := range p.Tracks {
		if s.ID > 0 && s.Name != "" {
			available[s.ID] = s.song()
		}
	}
	// trackIds is authoritative: tracks can be truncated and detail responses reordered.
	var order, missing []int64
	if len(p.TrackIDs) == 0 {
		for _, s := range p.Tracks {
			order = append(order, s.ID)
		}
	} else {
		for _, s := range p.TrackIDs {
			if s.ID > 0 {
				order = append(order, s.ID)
			}
		}
	}
	for _, id := range order {
		if _, ok := available[id]; !ok {
			missing = append(missing, id)
		}
	}
	const batch = 500
	for len(missing) > 0 {
		ids := missing[:min(batch, len(missing))]
		missing = missing[len(ids):]
		items := make([]map[string]string, len(ids))
		for i, id := range ids {
			items[i] = map[string]string{"id": idString(id)}
		}
		idsJSON, _ := json.Marshal(ids)
		itemsJSON, _ := json.Marshal(items)
		var detail struct {
			result
			Songs []track
		}
		_, err = c.post(web+"v3/song/detail", map[string]string{"ids": string(idsJSON), "c": string(itemsJSON)}, &detail)
		if err != nil {
			return nil, err
		}
		if err = detail.check(); err != nil {
			return nil, err
		}
		for _, s := range detail.Songs {
			available[s.ID] = s.song()
		}
	}
	songs := make([]Song, 0, len(order))
	for _, id := range order {
		if s, ok := available[id]; ok {
			songs = append(songs, s)
		}
	}
	return songs, nil
}

var unavailable = errors.New("网易云音乐没有可播放的完整 MP3 音源")

func (c *Client) Stream(id int64) (string, error) {
	var r struct {
		result
		Data []struct {
			ID            int64
			Code          int
			URL, Type     string
			FreeTrialInfo any
			TrialMode     int
		}
	}
	_, err := c.post(web+"song/enhance/player/url", map[string]string{"ids": "[" + idString(id) + "]", "br": "320000"}, &r)
	if err != nil {
		return "", err
	}
	if err = r.check(); err != nil {
		return "", err
	}
	for _, s := range r.Data {
		if s.ID != id || s.Code != 200 || s.FreeTrialInfo != nil || s.TrialMode != 0 || !strings.EqualFold(s.Type, "mp3") {
			continue
		}
		u, err := url.Parse(s.URL)
		if err != nil || u.User != nil || u.Port() != "" || u.Path == "" || (u.Scheme != "http" && u.Scheme != "https") {
			continue
		}
		host := strings.ToLower(u.Hostname())
		if !strings.HasSuffix(host, ".music.126.net") && !strings.HasSuffix(host, ".music.163.com") {
			continue
		}
		u.Scheme = "https"
		return u.String(), nil
	}
	return "", unavailable
}
