package biliapi

import (
	"fmt"
	"net/http"
	"slices"
	"testing"

	"BiliLine_Windows/internal/musicapi"
)

func TestLibraryFavorites(t *testing.T) {
	c := mockClient(t, func(r *http.Request) string {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/x/v3/fav/folder/created/list-all":
			if q.Get("up_mid") != "123" {
				t.Fatal(q)
			}
			return `{"code":0,"data":{"list":[{"id":3,"title":"Music"}]}}`
		case "/x/v3/fav/resource/list":
			if q.Get("media_id") != "3" {
				t.Fatal(q)
			}
			switch q.Get("pn") {
			case "1":
				return `{"code":0,"data":{"has_more":true,"medias":[{"id":5,"type":2,"title":"First","bvid":"BV1xx411c7mD","upper":{"name":"A"}},{"type":12,"id":7,"bvid":"skip"},{"id":6,"attr":9,"bvid":"gone"}]}}`
			case "2":
				return `{"code":0,"data":{"has_more":false,"medias":[{"id":5,"bvid":"duplicate"},{"id":8},{"id":0,"bvid":"invalid"},{"id":4,"bvid":"BV1xx411c7mE"}]}}`
			}
		}
		t.Fatal(r.URL)
		return ""
	})
	lists, err := c.Playlists(123)
	if err != nil || len(lists) != 1 || lists[0].Name != "Music" || lists[0].Kind != 0 {
		t.Fatal(lists, err)
	}
	got, err := c.Tracks(lists[0].ID)
	want := []musicapi.Song{{ID: 5, BV: "BV1xx411c7mD", Name: "First", Artist: "A"}, {ID: 4, BV: "BV1xx411c7mE"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatal(got, err)
	}
}

func TestLibrarySeasons(t *testing.T) {
	c := mockClient(t, func(r *http.Request) string {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/x/v3/fav/folder/collected/list":
			if q.Get("platform") != "web" || q.Get("up_mid") != "123" {
				t.Fatal(q)
			}
			if q.Get("pn") == "1" {
				return `{"code":0,"data":{"list":[{"id":6,"attr":22},{"id":7,"state":1}],"has_more":true}}`
			}
			return `{"code":0,"data":{"list":[{"id":8,"title":"Season","upper":{"mid":10}}],"has_more":false}}`
		case "/x/space/fav/season/list":
			if q.Get("season_id") != "8" {
				t.Fatal(q)
			}
			return fmt.Sprintf(`{"code":0,"data":{"info":{"media_count":2},"medias":[{"id":%s,"bvid":"BV1xx411c7m%s","upper":{"name":"B"}}]}}`, q.Get("pn"), q.Get("pn"))
		}
		t.Fatal(r.URL)
		return ""
	})
	lists, err := c.Lists(123, 1)
	if err != nil || len(lists) != 1 || lists[0] != (musicapi.Playlist{ID: 8, Name: "Season", Kind: 1, MID: 10}) {
		t.Fatal(lists, err)
	}
	got, err := c.Videos(lists[0])
	if err != nil || len(got) != 2 || got[0].ID != 1 || got[1].ID != 2 || got[1].Artist != "B" {
		t.Fatal(got, err)
	}
}

func TestLibraryWatchLater(t *testing.T) {
	calls := 0
	c := mockClient(t, func(r *http.Request) string {
		calls++
		if r.URL.Path != "/x/v2/history/toview" {
			t.Fatal(r.URL)
		}
		return `{"code":0,"data":{"list":[{"aid":10,"bvid":"BV1xx411c7mD","owner":{"name":"C"},"cid":99}]}}`
	})
	lists, err := c.Lists(123, 2)
	if err != nil || calls != 0 || len(lists) != 1 || lists[0].Kind != 2 {
		t.Fatal(lists, err)
	}
	got, err := c.Videos(lists[0])
	if err != nil || calls != 1 || len(got) != 1 || got[0].ID != 10 || got[0].Artist != "C" || got[0].CID != 99 {
		t.Fatal(got, err)
	}
}

func TestLibraryFollowings(t *testing.T) {
	c := mockClient(t, func(r *http.Request) string {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/x/relation/followings":
			if q.Get("vmid") != "123" {
				t.Fatal(q)
			}
			return fmt.Sprintf(`{"code":0,"data":{"total":2,"list":[{"mid":%s,"uname":"Uploader"}]}}`, q.Get("pn"))
		case "/x/space/wbi/arc/search":
			if q.Get("mid") != "2" || q.Get("w_rid") == "" || q.Get("order") != "pubdate" {
				t.Fatal(q)
			}
			return fmt.Sprintf(`{"code":0,"data":{"page":{"count":2},"list":{"vlist":[{"aid":%s,"bvid":"BV1xx411c7m%s","author":"Coauthor"}]}}}`, q.Get("pn"), q.Get("pn"))
		}
		t.Fatal(r.URL)
		return ""
	})
	lists, err := c.Lists(123, 3)
	if err != nil || len(lists) != 2 || lists[1].Name != "Uploader" || lists[1].Kind != 3 {
		t.Fatal(lists, err)
	}
	got, err := c.Videos(lists[1])
	if err != nil || len(got) != 2 || got[1].Artist != "Coauthor" || got[1].ID != 2 {
		t.Fatal(got, err)
	}
}

func TestLibraryParts(t *testing.T) {
	c := mockClient(t, func(r *http.Request) string {
		if r.URL.Path != "/x/web-interface/view" || r.URL.Query().Get("bvid") != "BV1xx411c7mD" {
			t.Fatal(r.URL)
		}
		return `{"code":0,"data":{"aid":42,"owner":{"name":"A"},"title":"Video","pages":[{"cid":8,"part":"Intro"},{"cid":0},{"cid":3}]}}`
	})
	for _, input := range []string{"BV1xx411c7mD", "https://www.bilibili.com/video/BV1xx411c7mD/?p=2"} {
		got, err := c.Parts(input)
		want := []musicapi.Song{{ID: 42, Name: "Intro", Artist: "A", CID: 8, BV: "BV1xx411c7mD"}, {ID: 42, Name: "Video", Artist: "A", CID: 3, BV: "BV1xx411c7mD"}}
		if err != nil || !slices.Equal(got, want) {
			t.Fatal(got, err)
		}
	}
	if _, err := c.Parts("BV1xx411c7mDtooLong"); err == nil {
		t.Fatal("accepted malformed BV")
	}
}

func TestLibraryRepeatedPage(t *testing.T) {
	calls := 0
	c := mockClient(t, func(r *http.Request) string {
		calls++
		return `{"code":0,"data":{"has_more":true,"medias":[{"id":5,"bvid":"BV1xx411c7mD"}]}}`
	})
	got, err := c.Tracks(2)
	if err != nil || calls != 2 || len(got) != 1 {
		t.Fatal(got, calls, err)
	}
}
