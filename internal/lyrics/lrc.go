package lyrics

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Line is one timed lyric sentence.
type Line struct {
	Time time.Duration
	Text string
}

var (
	lrcTime    = regexp.MustCompile(`\[(\d{1,3}):(\d{1,2})(?:[.:](\d{1,3}))?\]`)
	lrcMeta    = regexp.MustCompile(`^\[[A-Za-z]+:`)
	priorityKW = regexp.MustCompile(`《(.+?)》|「(.+?)」`)
	stripKW    = regexp.MustCompile(`【.*?】|“.*?”`)
	bgmTitle   = regexp.MustCompile(`《(.+?)》`)
)

// CleanKeyword follows bbplayer: prefer 《title》 / 「title」, otherwise drop 【】 and quoted spans.
func CleanKeyword(keyword string) string {
	keyword = strings.TrimSpace(keyword)
	if m := priorityKW.FindStringSubmatch(keyword); m != nil {
		if m[1] != "" {
			return m[1]
		}
		if m[2] != "" {
			return m[2]
		}
	}
	replaced := strings.TrimSpace(stripKW.ReplaceAllString(keyword, ""))
	if replaced != "" {
		return replaced
	}
	return keyword
}

// MusicTitle extracts the recognized song name from Bilibili bgm_info.music_title.
func MusicTitle(title string) string {
	title = strings.TrimSpace(title)
	if m := bgmTitle.FindStringSubmatch(title); m != nil && m[1] != "" {
		return m[1]
	}
	return title
}

// ParseLRC converts standard LRC text into timed lines. Empty or untimed files yield nil.
func ParseLRC(raw string) []Line {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	var lines []Line
	for _, row := range strings.Split(raw, "\n") {
		row = strings.TrimSpace(row)
		if row == "" || lrcMeta.MatchString(row) && !lrcTime.MatchString(row) {
			continue
		}
		matches := lrcTime.FindAllStringSubmatchIndex(row, -1)
		if len(matches) == 0 {
			continue
		}
		text := strings.TrimSpace(lrcTime.ReplaceAllString(row, ""))
		text = strings.TrimSpace(strings.TrimPrefix(text, "]"))
		if text == "" || isMetaText(text) {
			continue
		}
		for _, m := range matches {
			stamp := parseStamp(row[m[2]:m[3]], row[m[4]:m[5]], frac(row, m))
			lines = append(lines, Line{Time: stamp, Text: text})
		}
	}
	if len(lines) == 0 {
		return nil
	}
	sortLines(lines)
	return lines
}

func frac(row string, m []int) string {
	if m[6] < 0 {
		return ""
	}
	return row[m[6]:m[7]]
}

func parseStamp(min, sec, frac string) time.Duration {
	minutes, _ := strconv.Atoi(min)
	seconds, _ := strconv.Atoi(sec)
	ms := 0
	switch len(frac) {
	case 1:
		n, _ := strconv.Atoi(frac)
		ms = n * 100
	case 2:
		n, _ := strconv.Atoi(frac)
		ms = n * 10
	case 3:
		ms, _ = strconv.Atoi(frac)
	}
	return time.Duration(minutes)*time.Minute + time.Duration(seconds)*time.Second + time.Duration(ms)*time.Millisecond
}

func isMetaText(text string) bool {
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return false
		}
	}
	return true
}

func sortLines(lines []Line) {
	for i := 1; i < len(lines); i++ {
		j := i
		for j > 0 && lines[j].Time < lines[j-1].Time {
			lines[j], lines[j-1] = lines[j-1], lines[j]
			j--
		}
	}
}

const missingLyric = "暂无歌词"

// Current returns the lyric line at pos, or 暂无歌词 when none are available.
func Current(lines []Line, pos time.Duration) string {
	if len(lines) == 0 {
		return missingLyric
	}
	text := ""
	for _, line := range lines {
		if line.Time > pos {
			break
		}
		text = line.Text
	}
	if text == "" {
		return lines[0].Text
	}
	return text
}

// Missing is the overlay text used when a track has no lyrics.
func Missing() string { return missingLyric }
