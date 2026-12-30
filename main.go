package main

import (
	"bytes"
	_ "embed"
	"image/png"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	s "github.com/egoist/mygo/style"
	"github.com/vtb-link/bianka/basic"
	"github.com/vtb-link/bianka/live"
	"golang.org/x/exp/slog"
	"gopkg.in/natefinch/lumberjack.v2"
)

//go:embed Resource/bilibili-line.svg
var icon []byte

var (
	RoomId              int
	line                LineRow
	SpecialUserList     map[string]SpecialUserStruct
	globalConfiguration RunConfig
	roomConnectErr      error
)

var AppClient *live.Client
var GameId string
var CloseHeartbeatChan chan bool
var WsClient *basic.WsClient

var logger *slog.Logger

var roomConnectDone = make(chan struct{})

func main() {
	line.GuardIndex = make(map[string]int)
	line.GiftIndex = make(map[string]int)
	line.CommonIndex = make(map[string]int)

	lineTemp, err := GetLine()
	if err == nil && !lineTemp.IsEmpty() {
		line = lineTemp
		if line.GuardIndex == nil {
			line.GuardIndex = make(map[string]int)
		}
		if line.GiftIndex == nil {
			line.GiftIndex = make(map[string]int)
		}
		if line.CommonIndex == nil {
			line.CommonIndex = make(map[string]int)
		}
	}

	r := &lumberjack.Logger{
		Filename:   "./BLine.log",
		LocalTime:  true,
		MaxSize:    1,
		MaxAge:     3,
		MaxBackups: 5,
		Compress:   true,
	}

	logger = slog.New(slog.NewJSONHandler(r, nil))
	slog.SetDefault(logger)

	mygo.App.SetName("哔哩哔哩排队姬")
	mygo.App.SetVersion(NowVersion)
	mygo.Theme.SetSource(mygo.ThemeDark)

	cfg, cfgErr := GetConfig()
	if cfgErr == nil {
		setGlobalConfig(cfg)
		SpecialUserList = make(map[string]SpecialUserStruct)
		if cfg.SpecialUserList != nil {
			SpecialUserList = cfg.SpecialUserList
		}
		resetKeyWordMatch(cfg.LineKey)
	} else {
		slog.Error("Get config Err", "err", cfgErr)
	}

	mygo.App.WhenReady(func() {
		startApp(cfgErr)
	})

	if err := mygo.App.Run(); err != nil {
		slog.Error("app run error", "err", err)
	}
	CloseRoomConnect(AppClient, GameId, WsClient, CloseHeartbeatChan)
}

func startApp(cfgErr error) {
	if cfgErr != nil {
		mainPage.Set("config")
	}

	iconPNG := renderIconPNG()

	var mainWin *mygo.Window
	mainWin = mygo.NewWindow(mygo.WindowOptions{
		Title:     "主页面",
		Width:     720,
		Height:    640,
		MinWidth:  480,
		MinHeight: 400,
		Content:   ui.View(func() { mainWindowView(mainWin) }),
	})
	if len(iconPNG) > 0 {
		_ = mainWin.SetIcon(iconPNG)
	}

	var ctrlWin *mygo.Window
	ctrlWin = mygo.NewWindow(mygo.WindowOptions{
		Title:     "控制界面 点击两次 ╳ 退出",
		Width:     400,
		Height:    600,
		MinWidth:  320,
		MinHeight: 400,
		Content:   ui.View(controlView),
	})
	if len(iconPNG) > 0 {
		_ = ctrlWin.SetIcon(iconPNG)
	}
	var closeClicks int
	ctrlWin.OnClose(func(e *mygo.CloseEvent) {
		if e.Quitting {
			return
		}
		closeClicks++
		if closeClicks > 1 {
			mygo.App.Quit()
			return
		}
		e.PreventDefault()
	})
	ctrlWin.Focus()

	if cfgErr == nil {
		cfg := getConfigSnapshot()
		go func() {
			client, gameId, wsClient, closeChan := RoomConnect(cfg.IdCode)
			clientMu.Lock()
			AppClient = client
			GameId = gameId
			WsClient = wsClient
			CloseHeartbeatChan = closeChan
			clientMu.Unlock()
			close(roomConnectDone)
		}()
		go loadRoomInfo()
	}

	go func() {
		if v, ok := CheckVersion(); ok {
			mygo.RunOnMain(func() { openUpdateWindow(v, iconPNG) })
		}
	}()

	go StartWebServer()
	startQueuePoller()
}

func openUpdateWindow(v VersionSct, iconPNG []byte) {
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:     "有新版本",
		Width:     300,
		Height:    300,
		MinWidth:  260,
		MinHeight: 240,
		Content:   ui.View(updateView(v)),
	})
	if len(iconPNG) > 0 {
		_ = w.SetIcon(iconPNG)
	}
}

func loadRoomInfo() {
	select {
	case <-roomConnectDone:
	case <-time.After(30 * time.Second):
		showError("连接直播间超时，请检查网络或身份码")
		mygo.RunOnMain(func() {
			mainFailed.Set(true)
			roomInfoLoading.Set(false)
		})
		return
	}

	roomID, connErr := getRoomConnectState()
	if connErr != nil || roomID == 0 {
		showError("连接直播间失败，请检查身份码或开放平台配置")
		mygo.RunOnMain(func() {
			mainFailed.Set(true)
			roomInfoLoading.Set(false)
		})
		return
	}

	info, err := GetRoomInfo(strconv.Itoa(roomID))
	if err != nil {
		showError("获得房间信息错误 请重新输入房间号")
		mygo.RunOnMain(func() {
			mainFailed.Set(true)
			roomInfoLoading.Set(false)
		})
		return
	}
	if info.Code != 0 {
		showError("房间号不存在，请检查是否输入正确")
		mygo.RunOnMain(func() {
			mainFailed.Set(true)
			roomInfoLoading.Set(false)
		})
		return
	}

	// HACK:应付折扣礼物的临时功能函数
	GetRoomGiftData(info.Data.RoomId)

	var cover ui.ImageSource
	if info.Data.UserCover != "" {
		resp, err := http.Get(info.Data.UserCover)
		if err != nil {
			slog.Error("获取直播封面错误", "err", err)
		} else {
			data, readErr := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if readErr == nil {
				if bmp, decErr := ui.DecodeBitmap(data); decErr == nil {
					cover = bmp
				}
			}
		}
	}
	if cover == nil {
		if bmp, err := ui.DecodeBitmap(Pic404); err == nil {
			cover = bmp
		}
	}

	mygo.RunOnMain(func() {
		roomInfo.Set(info)
		coverImage.Set(cover)
		mainFailed.Set(false)
		roomInfoLoading.Set(false)
	})
}

func renderIconPNG() (out []byte) {
	defer func() {
		if recover() != nil {
			out = nil
		}
	}()
	img := ui.Render(func() {
		ui.Image(ui.MustParseSVG(icon)).Style(s.Width(64), s.Height(64))
	}, 64, 64, 1)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}
