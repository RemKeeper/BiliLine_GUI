package lyrics

import (
	"testing"
	"time"
)

func TestCleanKeyword(t *testing.T) {
	cases := map[string]string{
		"【4K】周杰伦《晴天》MV": "晴天",
		"翻唱「夜曲」现场":      "夜曲",
		"【官方】晴天":        "晴天",
		"“Hello” Live":  "Live",
		"普通标题":          "普通标题",
	}
	for in, want := range cases {
		if got := CleanKeyword(in); got != want {
			t.Errorf("CleanKeyword(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMusicTitle(t *testing.T) {
	if got := MusicTitle("发现《晴天》"); got != "晴天" {
		t.Fatalf("MusicTitle = %q", got)
	}
	if got := MusicTitle("夜曲"); got != "夜曲" {
		t.Fatalf("plain title = %q", got)
	}
}

func TestParseLRCAndCurrent(t *testing.T) {
	lines := ParseLRC("[ti:demo]\n[00:01.00]第一句\n[00:03.500]第二句\n[00:05]第三句\n")
	if len(lines) != 3 || lines[0].Text != "第一句" || lines[1].Time != 3500*time.Millisecond {
		t.Fatalf("parsed %#v", lines)
	}
	if got := Current(nil, 0); got != "暂无歌词" {
		t.Fatalf("missing = %q", got)
	}
	if got := Current(lines, 0); got != "第一句" {
		t.Fatalf("before first = %q", got)
	}
	if got := Current(lines, 2*time.Second); got != "第一句" {
		t.Fatalf("mid = %q", got)
	}
	if got := Current(lines, 4*time.Second); got != "第二句" {
		t.Fatalf("second = %q", got)
	}
}

func TestParseLRCRejectsEmpty(t *testing.T) {
	if ParseLRC("[00:00.00]\n[ar:x]\n") != nil {
		t.Fatal("expected no lines")
	}
}
