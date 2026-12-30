package main

import (
	"fmt"
	"regexp"

	"github.com/vtb-link/bianka/basic"
	"github.com/vtb-link/bianka/live"
	"github.com/vtb-link/bianka/proto"
	"golang.org/x/exp/slog"
)

func messageHandle(ws *basic.WsClient, msg *proto.Message) error {
	cmd, data, err := proto.AutomaticParsingMessageCommand(msg.Payload())
	if err != nil {
		return err
	}
	switch cmd {
	case proto.CmdLiveOpenPlatformDanmu:
		DanmuData := data.(*proto.CmdDanmuData)
		slog.Info("danmu", "uname", DanmuData.Uname, "msg", DanmuData.Msg)
		ResponseQueCtrl(DanmuData)

	case proto.CmdLiveOpenPlatformSendGift:
		GiftData := data.(*proto.CmdSendGiftData)

		cfg := getConfigSnapshot()
		if !cfg.AutoJoinGiftLine {
			break
		}
		if !GiftData.Paid {
			break
		}

		lineMu.Lock()
		if line.GiftIndex[GiftData.OpenID] != 0 {
			lineMu.Unlock()
			break
		}
		lineTemp := GiftLine{
			OpenID:     GiftData.OpenID,
			UserName:   GiftData.Uname,
			Avatar:     GiftData.Uface,
			PrintColor: cfg.GiftPrintColor,
			GiftPrice:  float64(GiftData.Price * GiftData.GiftNum / 1000),
		}
		if (float64(GiftData.GiftNum*GiftData.Price))/1000 >= cfg.GiftLinePrice {
			line.GiftLine = append(line.GiftLine, lineTemp)
			line.GiftIndex[GiftData.OpenID] = len(line.GiftLine)
			SendLineToWs(Line{}, lineTemp, GiftLineType)
			SetLine(line)
		}
		lineMu.Unlock()
	case live.CmdLiveOpenPlatformGuard:
		slog.Info("guard", "cmd", cmd, "data", data.(*proto.CmdGuardData))
	}

	return nil
}

var (
	AccessSecret       = ""
	AppID        int64 = 123456
	AccessKey          = ""
)

func RoomConnect(IdCode string) (AppClient *live.Client, GameId string, WsClient *basic.WsClient, HeartbeatCloseChan chan bool) {
	setRoomConnectErr(nil)
	LinkConfig := live.NewConfig(AccessKey, AccessSecret, AppID)

	client := live.NewClient(LinkConfig)

	AppStart, err := client.AppStart(IdCode)
	if err != nil {
		setRoomConnectErr(err)
		slog.Error("应用流程开启失败", "err", err)
		return nil, "", nil, nil
	}
	setRoomID(AppStart.AnchorInfo.RoomID)
	HeartbeatCloseChan = make(chan bool, 1)
	NewHeartbeat(client, AppStart.GameInfo.GameID, HeartbeatCloseChan)

	dispatcherHandleMap := basic.DispatcherHandleMap{
		proto.OperationMessage: messageHandle,
	}
	onCloseCallback := func(wcs *basic.WsClient, startResp basic.StartResp, closeType int) {
		slog.Info("WebsocketClient onClose", "startResp", startResp)
		if closeType == live.CloseReceivedShutdownMessage || closeType == live.CloseAuthFailed {
			slog.Info("WebsocketClient exit")
			return
		}
		switch closeType {
		case live.CloseAuthFailed:
			showError("请求鉴权失败，请检查身份码")
		case live.CloseReadingConnError:
			showError("读取链接错误,请重启客户端")
		case live.CloseReceivedShutdownMessage:
			showError("收到来自于B站的关闭消息，连接被关闭")
		case live.CloseTypeUnknown:
			showError("未知原因导致连接关闭")
		}

		err := wcs.Reconnection(startResp)
		if err != nil {
			slog.Error("Reconnection fail", "err", err)
		}
	}
	wsClient, err := basic.StartWebsocket(AppStart, dispatcherHandleMap, onCloseCallback, logger)
	if err != nil {
		slog.Error("Websocket 开启失败", "err", err)
		showError(fmt.Sprintf("弹幕连接失败: %v", err))
		return client, AppStart.GameInfo.GameID, nil, HeartbeatCloseChan
	}
	return client, AppStart.GameInfo.GameID, wsClient, HeartbeatCloseChan
}

var KeyWordMatchMap = make(map[string]bool)

func KeyWordMatchInit(keyWord string) {
	reg := regexp.MustCompile(`[^.,!！；：’“‘”?？;:，。、-]+`)
	matches := reg.FindAllString(keyWord, -1)
	for _, match := range matches {
		KeyWordMatchMap[match] = true
	}
}

func resetKeyWordMatch(keyWord string) {
	keyWordMu.Lock()
	KeyWordMatchMap = make(map[string]bool)
	KeyWordMatchInit(keyWord)
	keyWordMu.Unlock()
}

func isKeyWordMatch(msg string) bool {
	keyWordMu.RLock()
	defer keyWordMu.RUnlock()
	return KeyWordMatchMap[msg]
}
