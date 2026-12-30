package main

import (
	"strings"
	"time"

	"github.com/vtb-link/bianka/proto"
)

func ResponseQueCtrl(DmParsed *proto.CmdDanmuData) {
	cfg := getConfigSnapshot()

	if cfg.EnableMusicServer {
		if strings.HasPrefix(DmParsed.Msg, "点歌 ") {
			SendMusicServer("search", DmParsed.Msg[7:])
		}
	}

	SendDmToWs(DmParsed)

	if DmParsed.Msg == "取消排队" {
		DeleteLine(DmParsed.OpenID)
		return
	}

	if DmParsed.Msg == "我在哪" {
		SendWhereToWs(DmParsed.OpenID)
		return
	}

	if cfg.IsOnlyGift {
		return
	}

	if !isKeyWordMatch(DmParsed.Msg) {
		return
	}
	openID := DmParsed.OpenID

	lineMu.Lock()
	if line.GuardIndex[openID] != 0 || line.GiftIndex[openID] != 0 || line.CommonIndex[openID] != 0 {
		lineMu.Unlock()
		return
	}
	lineMu.Unlock()

	userStruct, ok := getSpecialUser(openID)
	switch {
	case ok:
		if userStruct.EndTime < time.Now().Unix() {
			deleteSpecialUser(openID)
			return
		}

		lineTemp := Line{
			OpenID:     openID,
			UserName:   DmParsed.Uname,
			Avatar:     DmParsed.UFace,
			PrintColor: cfg.GuardPrintColor,
		}
		lineMu.Lock()
		line.GuardLine = append(line.GuardLine, lineTemp)
		line.GuardIndex[openID] = len(line.GuardLine)
		SendLineToWs(lineTemp, GiftLine{}, GuardLineType)
		SetLine(line)
		lineMu.Unlock()
	case DmParsed.GuardLevel <= 3 && DmParsed.GuardLevel != 0:
		lineTemp := Line{
			OpenID:     openID,
			UserName:   DmParsed.Uname,
			Avatar:     DmParsed.UFace,
			PrintColor: cfg.GuardPrintColor,
		}
		lineMu.Lock()
		line.GuardLine = append(line.GuardLine, lineTemp)
		line.GuardIndex[openID] = len(line.GuardLine)
		SendLineToWs(lineTemp, GiftLine{}, GuardLineType)
		SetLine(line)
		lineMu.Unlock()
	default:
		lineMu.Lock()
		if len(line.CommonLine) <= cfg.MaxLineCount {
			lineTemp := Line{
				OpenID:     openID,
				UserName:   DmParsed.Uname,
				Avatar:     DmParsed.UFace,
				PrintColor: cfg.CommonPrintColor,
			}
			line.CommonLine = append(line.CommonLine, lineTemp)
			line.CommonIndex[openID] = len(line.CommonLine)
			SendLineToWs(lineTemp, GiftLine{}, CommonLineType)
			SetLine(line)
		}
		lineMu.Unlock()
	}
}
