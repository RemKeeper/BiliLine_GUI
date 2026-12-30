package main

import (
	"reflect"
	"sort"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	s "github.com/egoist/mygo/style"
)

type markTarget struct {
	OpenID   string
	UserName string
}

type editSpecialTarget struct {
	OpenID   string
	UserName string
	EndTime  int64
}

type SpecialUserEntry struct {
	OpenID   string
	UserName string
	EndTime  int64
}

type queueItem struct {
	Key       string
	OpenID    string
	UserName  string
	Color     s.Color
	Kind      int
	GiftPrice float64
}

func lineRowEqual(a, b LineRow) bool {
	return reflect.DeepEqual(a, b)
}

func specialUserEntriesEqual(a, b []SpecialUserEntry) bool {
	return reflect.DeepEqual(a, b)
}

var (
	roomInfoLoading = ui.NewSignal(true)
	roomInfo        = ui.NewSignalFunc(RoomInfo{}, nil)
	mainFailed      = ui.NewSignal(false)
	mainPage        = ui.NewSignal("main")
	coverImage      = ui.NewSignal[ui.ImageSource](nil)
	errorOpen       = ui.NewSignal(false)
	errorMsg        = ui.NewSignal("")
	queueSnapshot   = ui.NewSignalFunc(LineRow{}, lineRowEqual)
	specialUsers    = ui.NewSignalFunc([]SpecialUserEntry{}, specialUserEntriesEqual)
	markTargetSig   = ui.NewSignal[*markTarget](nil)
	editSpecialSig  = ui.NewSignal[*editSpecialTarget](nil)
	sponsorOpen     = ui.NewSignal(false)
	clockTick       = ui.NewSignal(0)
)

var (
	lineMu        sync.RWMutex
	specialUserMu sync.RWMutex
	configMu      sync.RWMutex
	connectMu     sync.RWMutex
	clientMu      sync.RWMutex
	keyWordMu     sync.RWMutex
)

func showError(msg string) {
	mygo.RunOnMain(func() {
		errorMsg.Set(msg)
		errorOpen.Set(true)
	})
}

func setRoomID(id int) {
	connectMu.Lock()
	RoomId = id
	connectMu.Unlock()
}

func setRoomConnectErr(err error) {
	connectMu.Lock()
	roomConnectErr = err
	connectMu.Unlock()
}

func getRoomConnectState() (int, error) {
	connectMu.RLock()
	defer connectMu.RUnlock()
	return RoomId, roomConnectErr
}

func getConfigSnapshot() RunConfig {
	configMu.RLock()
	defer configMu.RUnlock()
	return globalConfiguration
}

func setGlobalConfig(cfg RunConfig) {
	configMu.Lock()
	globalConfiguration = cfg
	configMu.Unlock()
}

func copyIntMap(m map[string]int) map[string]int {
	out := make(map[string]int, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func snapshotLineLocked() LineRow {
	return LineRow{
		GuardLine:   append([]Line(nil), line.GuardLine...),
		GiftLine:    append([]GiftLine(nil), line.GiftLine...),
		CommonLine:  append([]Line(nil), line.CommonLine...),
		GuardIndex:  copyIntMap(line.GuardIndex),
		GiftIndex:   copyIntMap(line.GiftIndex),
		CommonIndex: copyIntMap(line.CommonIndex),
	}
}

func snapshotLine() LineRow {
	lineMu.RLock()
	defer lineMu.RUnlock()
	return snapshotLineLocked()
}

func snapshotSpecialUsers() map[string]SpecialUserStruct {
	specialUserMu.RLock()
	defer specialUserMu.RUnlock()
	out := make(map[string]SpecialUserStruct, len(SpecialUserList))
	for k, v := range SpecialUserList {
		out[k] = v
	}
	return out
}

func getSpecialUser(openID string) (SpecialUserStruct, bool) {
	specialUserMu.RLock()
	defer specialUserMu.RUnlock()
	u, ok := SpecialUserList[openID]
	return u, ok
}

func notifySpecialUsersChanged() {
	entries := specialUserEntries(snapshotSpecialUsers())
	mygo.RunOnMain(func() {
		specialUsers.Set(entries)
	})
}

func setSpecialUser(openID string, u SpecialUserStruct) {
	specialUserMu.Lock()
	if SpecialUserList == nil {
		SpecialUserList = make(map[string]SpecialUserStruct)
	}
	SpecialUserList[openID] = u
	specialUserMu.Unlock()
	configMu.Lock()
	globalConfiguration.SpecialUserList = snapshotSpecialUsers()
	cfg := globalConfiguration
	configMu.Unlock()
	SetConfig(cfg)
	notifySpecialUsersChanged()
}

func deleteSpecialUser(openID string) {
	specialUserMu.Lock()
	delete(SpecialUserList, openID)
	specialUserMu.Unlock()
	configMu.Lock()
	globalConfiguration.SpecialUserList = snapshotSpecialUsers()
	cfg := globalConfiguration
	configMu.Unlock()
	SetConfig(cfg)
	notifySpecialUsersChanged()
}

func specialUserEntries(m map[string]SpecialUserStruct) []SpecialUserEntry {
	out := make([]SpecialUserEntry, 0, len(m))
	for k, v := range m {
		out = append(out, SpecialUserEntry{OpenID: k, UserName: v.UserName, EndTime: v.EndTime})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].UserName != out[j].UserName {
			return out[i].UserName < out[j].UserName
		}
		return out[i].OpenID < out[j].OpenID
	})
	return out
}

func containsSpecialUser(entries []SpecialUserEntry, openID string) bool {
	for _, e := range entries {
		if e.OpenID == openID {
			return true
		}
	}
	return false
}

func lineColorToStyle(lc LineColor, fallback s.Color) s.Color {
	if lc.IsEmpty() {
		return fallback
	}
	return s.RGB(uint8(lc.R), uint8(lc.G), uint8(lc.B))
}

func styleToLineColor(c s.Color) LineColor {
	return LineColor{
		R: uint32(c.R) * 257,
		G: uint32(c.G) * 257,
		B: uint32(c.B) * 257,
	}
}

type colorPreset struct {
	Name  string
	Color s.Color
}

var colorPresets = []colorPreset{
	{"暗蓝", s.RGB(6, 68, 255)},
	{"深绿", s.RGB(18, 146, 14)},
	{"淡蓝", s.RGB(58, 150, 221)},
	{"红色", s.RGB(255, 26, 45)},
	{"暗紫", s.RGB(187, 31, 211)},
	{"暗棕", s.RGB(193, 156, 0)},
	{"蓝色", s.RGB(59, 120, 255)},
	{"绿色", s.RGB(22, 198, 12)},
	{"亮蓝", s.RGB(100, 221, 221)},
	{"大红", s.RGB(231, 72, 86)},
	{"紫色", s.RGB(180, 0, 158)},
	{"黄色", s.RGB(249, 241, 165)},
}
