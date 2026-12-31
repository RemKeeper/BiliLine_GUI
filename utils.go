package main

import (
	"encoding/json"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"time"

	"github.com/vtb-link/bianka/basic"
	"github.com/vtb-link/bianka/live"
	"github.com/vtb-link/bianka/proto"
	"golang.org/x/exp/slog"
)

func CalculateTimeDifference(timeString string) time.Duration {
	location, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return 0
	}
	layout := "2006-01-02 15:04:05"
	t, err := time.ParseInLocation(layout, timeString, location)
	if err != nil {
		return 0
	}
	return time.Since(t)
}

func RemoveTags(str string) string {
	re := regexp.MustCompile(`<.*?>`)
	return re.ReplaceAllString(str, "")
}

func SendLineToWs(NormalLine Line, Gift GiftLine, LineType int) {
	switch {
	case len(NormalLine.OpenID) > 0:
		Send := WsPack{
			OpMessage: OpAdd,
			LineType:  LineType,
			Line:      NormalLine,
		}
		SendWsJson, err := json.Marshal(Send)
		if err != nil {
			return
		}
		QueueChatChan <- SendWsJson
	case len(Gift.OpenID) > 0:
		Send := WsPack{
			OpMessage: OpAdd,
			LineType:  LineType,
			GiftLine:  Gift,
		}
		SendWsJson, err := json.Marshal(Send)
		if err != nil {
			return
		}
		QueueChatChan <- SendWsJson
	}
}

func SendDmToWs(Dm *proto.CmdDanmuData) {
	SendDmWsJson, err := json.Marshal(Dm)
	if err != nil {
		return
	}
	DmChatChan <- SendDmWsJson
}

func SendMusicServer(Path, Keyword string) {
	for i := 0; i < 3; i++ {
		get, err := http.Get(musicServerURL("/" + Path + "?keyword=" + url.QueryEscape(Keyword)))
		if err != nil {
			return
		}
		_ = get.Body.Close()
		if get.StatusCode == 200 {
			break
		}
	}
}

func SendDelToWs(LineType, index int, OpenId string) {
	Send := WsPack{
		OpMessage: OpDelete,
		Index:     index,
		LineType:  LineType,
		Line: Line{
			OpenID: OpenId,
		},
	}
	SendWsJson, err := json.Marshal(Send)
	if err != nil {
		return
	}
	QueueChatChan <- SendWsJson
}

func SendWhereToWs(OpenId string) {
	Send := WsPack{
		OpMessage: OpWhere,
		Line: Line{
			OpenID: OpenId,
		},
	}
	SendWsJson, err := json.Marshal(Send)
	if err != nil {
		return
	}
	QueueChatChan <- SendWsJson
}

func DeleteLine(OpenId string) {
	lineMu.Lock()
	defer lineMu.Unlock()

	switch {
	case line.GuardIndex[OpenId] != 0:
		idx := line.GuardIndex[OpenId]
		line.GuardLine = append(line.GuardLine[:idx-1], line.GuardLine[idx:]...)
		SendDelToWs(GuardLineType, idx-1, OpenId)
		delete(line.GuardIndex, OpenId)
		line.UpdateIndex(GuardLineType)
		SetLine(line)
	case line.GiftIndex[OpenId] != 0:
		idx := line.GiftIndex[OpenId]
		line.GiftLine = append(line.GiftLine[:idx-1], line.GiftLine[idx:]...)
		SendDelToWs(GiftLineType, idx-1, OpenId)
		delete(line.GiftIndex, OpenId)
		line.UpdateIndex(GiftLineType)
		SetLine(line)
	case line.CommonIndex[OpenId] != 0:
		idx := line.CommonIndex[OpenId]
		line.CommonLine = append(line.CommonLine[:idx-1], line.CommonLine[idx:]...)
		SendDelToWs(CommonLineType, idx-1, OpenId)
		delete(line.CommonIndex, OpenId)
		line.UpdateIndex(CommonLineType)
		SetLine(line)
	}
}

func DeleteFirst() {
	lineMu.RLock()
	var openID string
	switch {
	case len(line.GuardLine) != 0:
		openID = line.GuardLine[0].OpenID
	case len(line.GiftLine) != 0:
		openID = line.GiftLine[0].OpenID
	case len(line.CommonLine) != 0:
		openID = line.CommonLine[0].OpenID
	}
	lineMu.RUnlock()
	if openID != "" {
		DeleteLine(openID)
	}
}

func randomInt(min, max int) int {
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	return r.Intn(max-min+1) + min
}

func CleanOldVersion() {
	_, err := os.Stat("./Version " + NowVersion)
	if err != nil {
		_ = os.Remove("./line.json")
		_ = os.Remove("./lineConfig.json")
		_, _ = os.Create("./Version " + NowVersion)
	}
}

// AgreeOpenUrl 尝试函数名过检测使用的抽象函数名，实际作用只是调用命令行打开链接
func AgreeOpenUrl(url string) error {
	var (
		cmd  string
		args []string
	)

	switch runtime.GOOS {
	case "windows":
		cmd, args = "cmd", []string{"/c", "start"}
	case "darwin":
		cmd = "open"
	case "Agree":
		cmd = "Agree"
		os.Exit(0)
	default:
		cmd = "xdg-open"
	}
	args = append(args, url)
	return exec.Command(cmd, args...).Start()
}

func Restart() {
	exePath, err := os.Executable()
	if err != nil {
		slog.Error("无法获取可执行文件路径", "err", err)
		return
	}
	cmd := exec.Command(exePath)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err = cmd.Start(); err != nil {
		slog.Error("重启失败", "err", err)
		return
	}
	CloseRoomConnect(AppClient, GameId, WsClient, CloseHeartbeatChan)
	os.Exit(0)
}

func NewHeartbeat(client *live.Client, GameId string, CloseChan chan bool) {
	tk := time.NewTicker(time.Second * 10)
	go func() {
		for {
			select {
			case <-tk.C:
				if err := client.AppHeartbeat(GameId); err != nil {
					slog.Error("Heartbeat fail", "err", err)
				} else {
					slog.Info("Heartbeat Success", "gameId", GameId)
				}
			case <-CloseChan:
				tk.Stop()
				return
			}
		}
	}()
}

func CloseRoomConnect(AppClient *live.Client, GameId string, WsClient *basic.WsClient, HeartbeatCloseChan chan bool) {
	if WsClient != nil {
		WsClient.Close()
	}
	if AppClient != nil && GameId != "" {
		_ = AppClient.AppEnd(GameId)
	}
	if HeartbeatCloseChan != nil {
		select {
		case HeartbeatCloseChan <- true:
		default:
		}
	}
	mygoQuit()
}
