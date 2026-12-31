package biliapi

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"BiliLine_Windows/internal/musicapi"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonResponse(body string) *http.Response {
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}

func mockClient(t *testing.T, handler func(*http.Request) string) *Client {
	t.Helper()
	c, err := newClient(".test-session-" + rand.Text())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(c.path) })
	c.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.Scheme != "https" || r.URL.Host != "api.bilibili.com" {
			t.Fatalf("unexpected request: %s", r.URL.Path)
		}
		if r.URL.Path == navPath {
			return jsonResponse(`{"code":0,"data":{"isLogin":true,"mid":123,"uname":"Test","wbi_img":{"img_url":"https://i.example/7cd084941338484aae1ad9425b84077c.png","sub_url":"https://i.example/4932caff0ff746eab6f01bf08b70ac45.png"}}}`), nil
		}
		return jsonResponse(handler(r)), nil
	})
	return c
}

func TestSearch(t *testing.T) {
	c := mockClient(t, func(r *http.Request) string {
		q := r.URL.Query()
		if r.URL.Path != "/x/web-interface/wbi/search/type" || q.Get("search_type") != "video" || q.Has("order") || q.Get("page") != "1" || q.Get("keyword") != "a b" || len(q.Get("w_rid")) != 32 || !strings.Contains(r.URL.RawQuery, "a%20b") {
			t.Fatal("unexpected search parameters")
		}
		return `{"code":0,"data":{"result":[{"aid":8,"bvid":"BV8","title":"<em class=\"keyword\">a</em>&amp;b","author":"<em>X</em>"},{"type":"ketang","aid":9,"bvid":"BV9"},{"aid":10},{"aid":2,"bvid":"BV2"}]}}`
	})
	songs, err := c.Search("a b!()*'")
	if err != nil || len(songs) != 2 || songs[0].Name != "a&b" || songs[0].Artist != "X" || songs[0].BV != "BV8" || songs[1].ID != 2 {
		t.Fatal(songs, err)
	}
	q := signQuery(url.Values{"foo": {"114"}, "bar": {"514"}, "baz": {"1919810"}}, c.mixin, 1702204169)
	if q != "bar=514&baz=1919810&foo=114&wts=1702204169&w_rid=6149fdadf571698ca7e6a567265cd0ee" {
		t.Fatal(q)
	}
}

func TestAudio(t *testing.T) {
	preview := 0
	pages := 0
	c := mockClient(t, func(r *http.Request) string {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/x/player/pagelist":
			pages++
			if q.Get("avid") != "42" {
				t.Fatal("missing aid")
			}
			return `{"code":0,"data":[{"cid":1},{"cid":2}]}`
		case "/x/player/wbi/playurl":
			if q.Get("w_rid") == "" || !(q.Get("avid") == "42" && q.Get("cid") == "1" || q.Get("bvid") == "BV42" && q.Get("cid") == "2") {
				t.Fatal("incorrect part")
			}
			return fmt.Sprintf(`{"code":0,"data":{"is_preview":%d,"dash":{"audio":[{"codecs":"mp4a.40.2","baseUrl":"http://example/audio","bandwidth":8},{"codecs":"flac","baseUrl":"https://example/flac","bandwidth":9},{"codecs":"mp4a.40.2","base_url":"https://example/low","bandwidth":1},{"codecs":"mp4a.40.2","baseUrl":"https://example/high","bandwidth":2}]}}}`, preview)
		default:
			t.Fatal(r.URL.Path)
			return ""
		}
	})
	if s, err := c.Stream(42); s != "https://example/high" || err != nil {
		t.Fatal(s, err)
	}
	song := musicapi.Song{BV: "BV42", CID: 2}
	if s, err := c.VideoStream(song); s != "https://example/high" || err != nil || pages != 1 {
		t.Fatal(s, err)
	}
	preview = 1
	if _, err := c.VideoStream(song); err == nil {
		t.Fatal("preview accepted")
	}
}

func TestLogin(t *testing.T) {
	c := mockClient(t, nil)
	status := 86101
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme != "https" {
			t.Fatal("insecure request")
		}
		switch r.URL.Host + r.URL.Path {
		case "passport.bilibili.com/x/passport-login/web/qrcode/generate":
			return jsonResponse(`{"code":0,"data":{"qrcode_key":"sample","url":"https://passport.bilibili.com/scan"}}`), nil
		case "passport.bilibili.com/x/passport-login/web/qrcode/poll":
			if r.URL.Query().Get("qrcode_key") != "sample" {
				t.Fatal("wrong key")
			}
			resp := jsonResponse(fmt.Sprintf(`{"code":0,"data":{"code":%d}}`, status))
			if status == 0 {
				resp.Header.Add("Set-Cookie", "SESSDATA=example; Domain=.bilibili.com; Path=/; Secure; Max-Age=3600")
			}
			return resp, nil
		case "api.bilibili.com" + navPath:
			if cookie, err := r.Cookie("SESSDATA"); err == nil && cookie.Value == "example" {
				return jsonResponse(`{"code":0,"data":{"isLogin":true,"mid":123,"uname":"Test"}}`), nil
			}
			return jsonResponse(`{"code":-101,"data":{"isLogin":false}}`), nil
		default:
			return nil, errors.New("unexpected request")
		}
	})
	c.http.Transport = transport
	key, _, err := c.QR()
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := c.CheckQR("other"); got != 800 {
		t.Fatal("accepted foreign QR key")
	}
	for _, step := range [][2]int{{86101, 801}, {86090, 802}, {86038, 800}, {0, 803}} {
		status = step[0]
		if status == 0 {
			key, _, err = c.QR()
			if err != nil {
				t.Fatal(err)
			}
		}
		if got, err := c.CheckQR(key); got != step[1] || err != nil {
			t.Fatal(got, err)
		}
	}
	restored, err := newClient(c.path)
	if err != nil {
		t.Fatal(err)
	}
	restored.http.Transport = transport
	if id, name, err := restored.Profile(); id != 123 || name != "Test" || err != nil {
		t.Fatal(id, name, err)
	}
	if err := restored.Logout(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(c.path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("session not removed")
	}
	if id, _, err := restored.Profile(); id != 0 || err != nil {
		t.Fatal(id, err)
	}
}
