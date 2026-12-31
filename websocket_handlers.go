package main

import (
	"encoding/json"
	"net/http"
	"strconv"
)

func handleGetAllLine(writer http.ResponseWriter, request *http.Request) {
	lineJson, err := json.Marshal(snapshotLine())
	if err != nil {
		return
	}
	_, err = writer.Write(lineJson)
	if err != nil {
		return
	}
}

func handleGetLineLength(writer http.ResponseWriter, request *http.Request) {
	snap := snapshotLine()
	LineLength := len(snap.GuardLine) + len(snap.GiftLine) + len(snap.CommonLine)
	_, err := writer.Write([]byte(strconv.Itoa(LineLength)))
	if err != nil {
		return
	}
}

func handleGetConfig(writer http.ResponseWriter, request *http.Request) {
	ConfigJsonByte, err := json.Marshal(getConfigSnapshot())
	if err != nil {
		return
	}
	_, err = writer.Write(ConfigJsonByte)
	if err != nil {
		return
	}
}

func handleGetMusicOverlay(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	data, err := json.Marshal(currentMusicOverlay())
	if err != nil {
		return
	}
	_, err = writer.Write(data)
	if err != nil {
		return
	}
}

func handleExit(writer http.ResponseWriter, request *http.Request) {
	clientMu.Lock()
	client := AppClient
	gameID := GameId
	ws := WsClient
	hb := CloseHeartbeatChan
	clientMu.Unlock()
	CloseRoomConnect(client, gameID, ws, hb)
}
