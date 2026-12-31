package musicapi

import (
	"crypto/rand"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type transport func(*http.Request) *http.Response

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }
func reply(body string) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}
func offline(t *testing.T, f transport) *Client {
	t.Helper()
	dir := ".test-session-" + rand.Text()
	t.Cleanup(func() { os.RemoveAll(dir) })
	c, err := newClient(filepath.Join(dir, "session"))
	if err != nil {
		t.Fatal(err)
	}
	c.http.Transport = f
	return c
}

func TestQRSession(t *testing.T) {
	status := 801
	c := offline(t, func(r *http.Request) *http.Response {
		if r.Header.Get("Cookie") != "" || r.FormValue("type") != "3" {
			t.Fatal("unexpected QR session or type")
		}
		switch r.URL.String() {
		case desktop + "unikey":
			return reply(`{"code":200,"unikey":"fake+key"}`)
		case desktop + "client/login":
			if r.FormValue("key") != "fake+key" {
				t.Fatal("wrong key")
			}
			res := reply(fmt.Sprintf(`{"code":%d}`, status))
			res.Header.Add("Set-Cookie", "MUSIC_U=offline-value; Secure; HttpOnly; Max-Age=3600")
			res.Header.Add("Set-Cookie", "other=discard")
			return res
		default:
			t.Fatal("unexpected endpoint")
			return nil
		}
	})
	if id, _, err := c.Profile(); err != nil || id != 0 {
		t.Fatal("expected logged out")
	}
	key, login, err := c.QR()
	if err != nil || login != "https://music.163.com/login?codekey=fake%2Bkey" {
		t.Fatal("bad QR URL", err)
	}
	for ; status <= 803; status++ {
		if got, err := c.CheckQR(key); got != status || err != nil {
			t.Fatal(got, err)
		}
		if status < 803 {
			if _, err = os.Stat(c.path); !os.IsNotExist(err) {
				t.Fatal("saved before approval")
			}
		}
	}
	b, err := os.ReadFile(c.path)
	if err != nil || runtime.GOOS == "windows" && strings.Contains(string(b), "offline-value") {
		t.Fatal("bad session protection", err)
	}
	restored, err := newClient(c.path)
	if err != nil {
		t.Fatal(err)
	}
	restored.http.Transport = transport(func(r *http.Request) *http.Response {
		if r.URL.String() != web+"nuser/account/get" || r.FormValue("params") == "" {
			t.Fatal("wrong account request")
		}
		if v, err := r.Cookie("MUSIC_U"); err != nil || v.Value != "offline-value" {
			t.Fatal("missing session")
		}
		if _, err := r.Cookie("other"); err == nil {
			t.Fatal("unexpected cookie")
		}
		return reply(`{"code":200,"profile":{"userId":42,"nickname":"tester"}}`)
	})
	if id, name, err := restored.Profile(); id != 42 || name != "tester" || err != nil {
		t.Fatal(id, name, err)
	}
	if err = restored.Logout(); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(c.path); !os.IsNotExist(err) {
		t.Fatal("logout left session on disk")
	}
	if id, _, err := restored.Profile(); err != nil || id != 0 {
		t.Fatal("logout left session in memory")
	}
}

func TestTracksOrder(t *testing.T) {
	var ids []string
	for i := 1; i <= 502; i++ {
		ids = append(ids, fmt.Sprintf(`{"id":%d}`, i))
	}
	calls := 0
	c := offline(t, func(r *http.Request) *http.Response {
		calls++
		switch calls {
		case 1:
			return reply(`{"code":200,"playlist":{"trackIds":[` + strings.Join(ids, ",") + `,{"id":1}],"tracks":[{"id":1,"name":"one"}]}}`)
		case 2:
			return reply(`{"code":200,"songs":[{"id":501,"name":"late"},{"id":2,"name":"early","ar":[{"name":"a"},{"name":"b"}]}]}`)
		case 3:
			return reply(`{"code":200,"songs":[{"id":502,"name":"last"}]}`)
		default:
			t.Fatal("too many requests")
			return nil
		}
	})
	songs, err := c.Tracks(5)
	if err != nil || len(songs) != 5 || songs[1].Artist != "a / b" {
		t.Fatal(songs, err)
	}
	for i, id := range []int64{1, 2, 501, 502, 1} {
		if songs[i].ID != id {
			t.Fatal(songs)
		}
	}
}

func TestStream(t *testing.T) {
	for _, tc := range []struct {
		host, format, trial string
		ok                  bool
	}{
		{"m7.music.126.net", "mp3", "null", true},
		{"m7.music.126.net", "mp3", `{"end":30}`, false},
		{"m7.music.126.net", "flac", "null", false},
		{"m7.music.126.net.example.org", "mp3", "null", false},
	} {
		c := offline(t, func(r *http.Request) *http.Response {
			return reply(fmt.Sprintf(`{"code":200,"data":[{"id":7,"code":200,"url":"http://%s/file","type":"%s","freeTrialInfo":%s}]}`, tc.host, tc.format, tc.trial))
		})
		u, err := c.Stream(7)
		if (err == nil) != tc.ok || tc.ok && u != "https://m7.music.126.net/file" || !tc.ok && u != "" {
			t.Fatal(tc, u, err)
		}
	}
}

func TestDiscovery(t *testing.T) {
	page := 0
	c := offline(t, func(r *http.Request) *http.Response {
		switch r.URL.String() {
		case web + "cloudsearch/pc":
			return reply(`{"code":200,"result":{"songs":[{"id":5,"name":"song","artists":[{"name":"artist"}]}]}}`)
		case web + "user/playlist":
			page++
			return reply(fmt.Sprintf(`{"code":200,"more":%t,"playlist":[{"id":%d,"name":"list"}]}`, page == 1, page))
		default:
			t.Fatal("unexpected endpoint")
			return nil
		}
	})
	if songs, err := c.Search("hello"); err != nil || len(songs) != 1 || songs[0].Artist != "artist" {
		t.Fatal(songs, err)
	}
	if lists, err := c.Playlists(42); err != nil || len(lists) != 2 || lists[1].ID != 2 {
		t.Fatal(lists, err)
	}
}
