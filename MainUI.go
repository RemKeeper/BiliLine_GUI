package main

import (
	_ "embed"
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed Resource/404.jpg
var Pic404 []byte

//go:embed Resource/Wx.jpg
var WxJpg []byte

//go:embed Resource/Alipay.jpg
var AliPayJpg []byte

//go:embed Resource/AlipayRedPack.jpg
var AliPayRedPack []byte

var (
	sponsorWx, _      = ui.DecodeBitmap(WxJpg)
	sponsorAliPay, _  = ui.DecodeBitmap(AliPayJpg)
	sponsorRedPack, _ = ui.DecodeBitmap(AliPayRedPack)
)

func mainWindowView(win *mygo.Window) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		ui.Show(func() bool { return mainPage.Get() == "config" }, func() {
			configPageView()
		}, func() {
			mainPageView(win)
		})
		ui.Dialog(errorOpen, func(panel ui.Element) {
			panel.Label("错误")
			ui.Text("提示").Style(s.FontWeight(s.Bold), s.FontSize(16))
			ui.Text(errorMsg)
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				ui.PrimaryButton("确定").OnClick(func() { errorOpen.Set(false) })
			})
		})
	})
}

func mainPageView(win *mygo.Window) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(12)).Children(func() {
		ui.Show(roomInfoLoading, func() {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
				ui.Spinner()
				ui.Text("正在连接直播间...")
			})
		}, func() {
			ui.Show(mainFailed, func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
					ui.Text("连接直播间失败").Style(s.FontSize(18), s.FontWeight(s.Bold))
					ui.Button("返回配置").OnClick(func() { mainPage.Set("config") })
				})
			}, func() {
				mainContent(win)
			})
		})
	})
}

func mainContent(win *mygo.Window) {
	ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Baseline)).Children(func() {
				ui.Text("标题:").Style(s.TextColor(s.Palette.TextMuted))
				ui.Text(func() string { return roomInfo.Get().Data.Title }).Style(s.FontWeight(s.Bold))
			})
			ui.Row().Style(s.Gap(8), s.Align(s.Baseline)).Children(func() {
				ui.Text("当前状态:").Style(s.TextColor(s.Palette.TextMuted))
				ui.Text(func() string {
					status := roomInfo.Get().Data.LiveStatus
					switch status {
					case 0:
						return "未开播"
					case 1:
						return "直播中"
					case 2:
						return "轮播中"
					default:
						return "未知"
					}
				}).Style(s.Dynamic(func() s.Attr {
					switch roomInfo.Get().Data.LiveStatus {
					case 1:
						return s.TextColor(s.RGB(100, 221, 221))
					case 2:
						return s.TextColor(s.RGB(58, 150, 221))
					default:
						return s.TextColor(s.Palette.Text)
					}
				}))
			})
			ui.Row().Style(s.Gap(8), s.Align(s.Start)).Children(func() {
				ui.Text("描述:").Style(s.TextColor(s.Palette.TextMuted))
				ui.Text(func() string { return RemoveTags(roomInfo.Get().Data.Description) }).Style(s.Grow(1))
			})

			ui.Box().Style(s.Width(s.Fill), s.MaxHeight(260), s.Radius(8), s.Overflow(s.Clip), s.Background(s.Palette.Surface)).Children(func() {
				ui.Image(coverImage).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(240))
			})

			ui.Show(func() bool { return roomInfo.Get().Data.LiveStatus == 1 }, func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Baseline)).Children(func() {
					ui.Text("直播开始时间:").Style(s.TextColor(s.Palette.TextMuted))
					ui.Text(func() string { return roomInfo.Get().Data.LiveTime })
				})
				ui.Row().Style(s.Gap(8), s.Align(s.Baseline)).Children(func() {
					ui.Text("已直播:").Style(s.TextColor(s.Palette.TextMuted))
					ui.Text(func() string {
						clockTick.Get()
						liveTime := roomInfo.Get().Data.LiveTime
						if liveTime == "" {
							return "0s"
						}
						return CalculateTimeDifference(liveTime).Round(time.Second).String()
					})
				})
			})

			ui.Divider()

			ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
				ui.Button("复制排队组件Url").OnClick(func() {
					copyToClipboard(win, httpDisplayURL("/web"))
				})
				ui.Button("复制弹幕组件Url").OnClick(func() {
					copyToClipboard(win, httpDisplayURL("/dm"))
				})
				if cfg := getConfigSnapshot(); cfg.EnableNeteaseMusic {
					ui.Button("直播点歌").OnClick(openMusicWindow)
					ui.Button("复制点歌组件Url").OnClick(func() {
						copyToClipboard(win, httpDisplayURL("/music"))
					})
				} else if cfg.EnableMusicServer {
					ui.Button("复制音乐组件Url[仅在开启音乐插件后有效]").OnClick(func() {
						copyToClipboard(win, musicServerURL("/music"))
					})
				}
			})

			ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
				ui.Button("重新设置").OnClick(func() { mainPage.Set("config") })
				ui.Button("特殊用户设置").OnClick(func() { openSpecialUserWindow(win) })
				ui.Button("重连弹幕服务器").OnClick(func() { Restart() })
				ui.Show(func() bool { return randomInt(0, 10) >= 6 }, func() {
					ui.Button("赞助作者").OnClick(func() { sponsorOpen.Set(true) })
				})
			})
		})
	})

	ui.Dialog(sponsorOpen, func(panel ui.Element) {
		panel.Label("感谢您的赞助")
		panel.Style(s.Width(520))
		ui.Text("感谢您的赞助").Style(s.FontSize(18), s.FontWeight(s.Bold))
		ui.Text("赞助只会让我恰烂钱，并不会提供比别人更多的技术支持")
		ui.Text("未成年人请勿赞助").Style(s.TextColor(s.Palette.Danger))
		ui.Row().Style(s.Gap(12), s.Justify(s.Center), s.Wrap(true)).Children(func() {
			sponsorImage(sponsorWx, "微信")
			sponsorImage(sponsorAliPay, "支付宝")
			sponsorImage(sponsorRedPack, "支付宝红包")
		})
		ui.Row().Style(s.Justify(s.End)).Children(func() {
			ui.PrimaryButton("关闭").OnClick(func() { sponsorOpen.Set(false) })
		})
	})
}

func sponsorImage(bmp *ui.Bitmap, label string) {
	ui.Column().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
		if bmp != nil {
			ui.Image(bmp).Fit(ui.Contain).Style(s.Width(150), s.Height(150), s.Radius(6))
		}
		ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
}

func copyToClipboard(win *mygo.Window, text string) {
	if win != nil {
		win.Update(func() {
			ui.Current().WriteClipboard(text)
			ui.Current().Toast("已复制到剪贴板")
		})
		return
	}
	mygo.Clipboard.WriteText(text)
}

func openSpecialUserWindow(parent *mygo.Window) {
	notifySpecialUsersChanged()
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:     "特殊用户设置",
		Width:     460,
		Height:    600,
		MinWidth:  360,
		MinHeight: 400,
		Parent:    parent,
		Content:   ui.View(specialUserView),
	})
	_ = w
}

func specialUserView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(12)).Children(func() {
		ui.Text("特殊用户列表").Style(s.FontSize(18), s.FontWeight(s.Bold))
		ui.Text("特殊用户不受关键词限制，可直接加入舰长队列").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Show(func() bool { return len(specialUsers.Get()) == 0 }, func() {
					ui.Text("暂无特殊用户").Style(s.TextColor(s.Palette.TextMuted))
				})
				ui.For(specialUsers, func(e SpecialUserEntry) string { return e.OpenID }, func(e SpecialUserEntry) {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(8), s.Radius(6), s.Background(s.Palette.Surface)).Children(func() {
						ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
							ui.Text(e.UserName).Style(s.FontWeight(s.Medium))
							ui.Text(time.Unix(e.EndTime, 0).Format("2006-01-02 15:04:05")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						})
						ui.Button("修改截止时间").OnClick(func() {
							editSpecialSig.Set(&editSpecialTarget{OpenID: e.OpenID, UserName: e.UserName, EndTime: e.EndTime})
						})
						ui.Button("删除").OnClick(func() {
							deleteSpecialUser(e.OpenID)
						})
					})
				})
			})
		})
		ui.DialogFor(editSpecialSig, func(t *editSpecialTarget, panel ui.Element) {
			panel.Label("修改截止时间")
			ui.Text("修改截止时间").Style(s.FontWeight(s.Bold))
			ui.Text(t.UserName).Style(s.TextColor(s.Palette.TextMuted))
			date := ui.NewSignal(time.Unix(t.EndTime, 0))
			ui.Field("截止日期", func() {
				ui.DateInput(date)
			})
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button("取消").OnClick(func() { editSpecialSig.Set(nil) })
				ui.PrimaryButton("确定").OnClick(func() {
					chosen := date.Peek()
					end := time.Date(chosen.Year(), chosen.Month(), chosen.Day(), 23, 59, 59, 0, time.Local).Unix()
					setSpecialUser(t.OpenID, SpecialUserStruct{EndTime: end, UserName: t.UserName})
					editSpecialSig.Set(nil)
				})
			})
		})
	})
}

func GetRoomInfo(RoomId string) (RoomInfo, error) {
	get, err := http.Get("https://api.live.bilibili.com/room/v1/Room/get_info?id=" + RoomId)
	if err != nil {
		return RoomInfo{}, err
	}
	defer get.Body.Close()
	all, err := io.ReadAll(get.Body)
	if err != nil {
		return RoomInfo{}, err
	}
	var GetRoomInfo RoomInfo
	err = json.Unmarshal(all, &GetRoomInfo)
	if err != nil {
		return RoomInfo{}, err
	}
	return GetRoomInfo, nil
}

func TimestampToTime(timestamp int64) (FormatTime time.Time) {
	return time.Unix(timestamp, 0)
}
