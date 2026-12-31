package lyrics

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type stubTrip func(*http.Request) (*http.Response, error)

func (f stubTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonBody(body string) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}

func TestNeteaseByID(t *testing.T) {
	c := New()
	c.http = &http.Client{Transport: stubTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("id") != "7" {
			t.Fatalf("id = %s", r.URL.RawQuery)
		}
		return jsonBody(`{"lrc":{"lyric":"[00:01.00]hello"}}`), nil
	})}
	lines, err := c.NeteaseByID(context.Background(), 7)
	if err != nil || len(lines) != 1 || lines[0].Text != "hello" {
		t.Fatal(lines, err)
	}
}

func TestMatchUsesFirstProvider(t *testing.T) {
	c := New()
	c.http = &http.Client{Transport: stubTrip(func(r *http.Request) (*http.Response, error) {
		switch {
		case strings.Contains(r.URL.Host, "music.163.com") && strings.Contains(r.URL.Path, "search"):
			return jsonBody(`{"result":{"songs":[{"id":9}]}}`), nil
		case strings.Contains(r.URL.Host, "music.163.com"):
			return jsonBody(`{"lrc":{"lyric":"[00:00.00]matched"}}`), nil
		default:
			return jsonBody(`{}`), nil
		}
	})}
	lines, err := c.Match(context.Background(), "晴天", 180000)
	if err != nil || len(lines) != 1 || lines[0].Text != "matched" {
		t.Fatal(lines, err)
	}
}

func TestPickDuration(t *testing.T) {
	hits := []searchHit{{ID: "a", Duration: 200}, {ID: "b", Duration: 181}, {ID: "c", Duration: 90}}
	if got := pickDuration(hits, 180000); got.ID != "b" {
		t.Fatalf("got %#v", got)
	}
	if got := pickDuration(hits, 0); got.ID != "a" {
		t.Fatalf("fallback %#v", got)
	}
}
