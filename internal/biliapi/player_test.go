package biliapi

import (
	"net/http"
	"testing"

	"BiliLine_Windows/internal/musicapi"
)

func TestPlayMeta(t *testing.T) {
	c := mockClient(t, func(r *http.Request) string {
		switch r.URL.Path {
		case "/x/player/pagelist":
			if r.URL.Query().Get("bvid") != "BV1xx411c7mD" {
				t.Fatal(r.URL.RawQuery)
			}
			return `{"code":0,"data":[{"cid":11,"duration":90},{"cid":22,"duration":180}]}`
		case "/x/player/wbi/v2":
			q := r.URL.Query()
			if q.Get("cid") != "22" || q.Get("w_rid") == "" {
				t.Fatal(q)
			}
			return `{"code":0,"data":{"bgm_info":{"music_title":"发现《晴天》"}}}`
		default:
			t.Fatal(r.URL.Path)
			return ""
		}
	})
	meta, err := c.PlayMeta(musicapi.Song{BV: "BV1xx411c7mD", CID: 22})
	if err != nil || meta.CID != 22 || meta.DurationMs != 180000 || meta.MusicTitle != "发现《晴天》" {
		t.Fatal(meta, err)
	}
}
