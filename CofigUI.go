package main

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	s "github.com/egoist/mygo/style"
)

func configPageView() {
	cfg := getConfigSnapshot()

	idCode := ui.NewSignal(cfg.IdCode)
	lineKeyDefault := cfg.LineKey
	if lineKeyDefault == "" {
		lineKeyDefault = "排队"
	}
	lineKey := ui.NewSignal(lineKeyDefault)
	giftJoinLine := ui.NewSignal(cfg.AutoJoinGiftLine)
	giftPriceDisplay := ui.NewSignal(cfg.GiftPriceDisplay)
	isOnlyGift := ui.NewSignal(cfg.IsOnlyGift)
	transparentBackground := ui.NewSignal(cfg.TransparentBackground)
	displayQueSize := ui.NewSignal(cfg.CurrentQueueSizeDisplay)
	enableMusicServer := ui.NewSignal(cfg.EnableMusicServer && !cfg.EnableNeteaseMusic)
	enableNetease := ui.NewSignal(cfg.EnableNeteaseMusic)
	dmNoSleep := ui.NewSignal(cfg.DmDisplayNoSleep)
	autoScrollLine := ui.NewSignal(cfg.AutoScrollLine)

	guardColor := ui.NewSignal(lineColorToStyle(cfg.GuardPrintColor, s.RGB(255, 255, 255)))
	giftColor := ui.NewSignal(lineColorToStyle(cfg.GiftPrintColor, s.RGB(255, 255, 255)))
	commonColor := ui.NewSignal(lineColorToStyle(cfg.CommonPrintColor, s.RGB(255, 255, 255)))
	dmColor := ui.NewSignal(lineColorToStyle(cfg.DmDisplayColor, s.RGB(255, 255, 255)))

	giftPriceText := ""
	if cfg.GiftLinePrice > 0 {
		giftPriceText = strconv.FormatFloat(cfg.GiftLinePrice, 'f', -1, 64)
	}
	giftPrice := ui.NewSignal(giftPriceText)

	maxLineText := ""
	if cfg.MaxLineCount > 0 {
		maxLineText = strconv.Itoa(cfg.MaxLineCount)
	}
	maxLineCount := ui.NewSignal(maxLineText)

	scrollText := ""
	if cfg.ScrollInterval > 0 {
		scrollText = strconv.Itoa(cfg.ScrollInterval / 2)
	}
	scrollInterval := ui.NewSignal(scrollText)

	onlyGiftConfirm := ui.NewSignal(false)

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(12)).Children(func() {
		ui.Text("配置页面").Style(s.FontSize(20), s.FontWeight(s.Bold))
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				ui.Field("个人身份码", func() {
					ui.TextInput(idCode).Placeholder("个人身份码")
				})
				ui.Button("打开饭饭获取身份码").OnClick(func() {
					_ = AgreeOpenUrl("https://play-live.bilibili.com/")
				})
				ui.Field("排队关键词", func() {
					ui.TextInput(lineKey).Placeholder("请输入排队关键词")
				})

				ui.Checkbox(isOnlyGift, "是否开启   <!->仅限<-!>   付费用户排队(舰长/礼物)").OnChange(func() {
					if isOnlyGift.Peek() {
						onlyGiftConfirm.Set(true)
					}
				})
				ui.Checkbox(giftPriceDisplay, "是否显示礼物价格")
				ui.Checkbox(transparentBackground, "开启排队展示无背景色 UI")

				ui.Divider()
				ui.Text("请选择队列显示颜色\n当然，您可以在配置文件中自定义").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				colorRow("舰长", guardColor)
				colorRow("礼物用户", giftColor)
				colorRow("普通用户", commonColor)
				colorRow("弹幕", dmColor)
				ui.Divider()

				ui.Checkbox(giftJoinLine, "当有用户赠送大于设定值的礼物时自动加入队列")
				ui.Field("加入队列的礼物价格门槛(RMB)", func() {
					ui.TextInput(giftPrice).Placeholder("加入队列的礼物价格门槛(RMB)")
				})
				ui.Checkbox(displayQueSize, "显示当前队列长度")
				ui.Checkbox(enableNetease, "启用内置点歌（网易云 / B 站，弹幕：点歌 歌名）").OnChange(func() {
					if enableNetease.Peek() {
						enableMusicServer.Set(false)
					}
				})
				ui.Checkbox(enableMusicServer, "使用旧版外部音乐插件（端口 99）").OnChange(func() {
					if enableMusicServer.Peek() {
						enableNetease.Set(false)
					}
				})
				ui.Checkbox(dmNoSleep, "弹幕页面显示不休眠(移动端实验性)")
				ui.Field("队列最大容量", func() {
					ui.TextInput(maxLineCount).Placeholder("队列最大容量")
				})
				ui.Checkbox(autoScrollLine, "队列自动滚动展示")
				ui.Field("滚动间隔(秒)", func() {
					ui.TextInput(scrollInterval).Placeholder("滚动间隔(秒)")
				})
			})
		})

		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.PrimaryButton("保存配置并开始").OnClick(func() {
				saveConfig(idCode.Peek(), lineKey.Peek(), giftJoinLine.Peek(), giftPriceDisplay.Peek(),
					isOnlyGift.Peek(), transparentBackground.Peek(), displayQueSize.Peek(), enableMusicServer.Peek(), enableNetease.Peek(),
					dmNoSleep.Peek(), autoScrollLine.Peek(), guardColor.Peek(), giftColor.Peek(), commonColor.Peek(),
					dmColor.Peek(), giftPrice.Peek(), maxLineCount.Peek(), scrollInterval.Peek())
			})
		})

		ui.AlertDialog(onlyGiftConfirm, "警告", "开启后只有舰长和送礼物的用户才能加入队列",
			ui.AlertButton{Label: "取消", OnClick: func() {
				isOnlyGift.Set(false)
			}},
			ui.AlertButton{Label: "确定", OnClick: func() {
				isOnlyGift.Set(true)
			}},
		)
	})
}

func colorRow(label string, color *ui.Signal[s.Color]) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(label).Style(s.FontWeight(s.Medium), s.TextColor(color))
			ui.ColorWell(color).Label(label + "颜色")
		})
		ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
			for _, preset := range colorPresets {
				p := preset
				ui.Button(p.Name).OnClick(func() { color.Set(p.Color) })
			}
		})
	})
}

func saveConfig(idCode, lineKey string, giftJoinLine, giftPriceDisplay, isOnlyGift, transparentBackground, displayQueSize, enableMusicServer, enableNetease, dmNoSleep, autoScrollLine bool, guardColor, giftColor, commonColor, dmColor s.Color, giftPriceText, maxLineText, scrollText string) {
	if strings.TrimSpace(idCode) == "" {
		showError("身份码不能为空")
		return
	}

	cfg := getConfigSnapshot()
	giftLinePrice := cfg.GiftLinePrice
	if giftJoinLine {
		parsedPrice, parseErr := strconv.ParseFloat(strings.TrimSpace(giftPriceText), 64)
		if parseErr != nil || parsedPrice <= 0 {
			showError("礼物价格应该大于0")
			return
		}
		giftLinePrice = parsedPrice
	} else if strings.TrimSpace(giftPriceText) != "" {
		parsedPrice, parseErr := strconv.ParseFloat(strings.TrimSpace(giftPriceText), 64)
		if parseErr != nil {
			showError("礼物价格格式错误")
			return
		}
		giftLinePrice = parsedPrice
	}

	lineMaxLength, err := strconv.Atoi(strings.TrimSpace(maxLineText))
	if err != nil || lineMaxLength <= 0 {
		showError("队列最大容量应该大于0")
		return
	}

	scrollIntervalSec := cfg.ScrollInterval / 2
	if strings.TrimSpace(scrollText) != "" {
		scrollIntervalSec, err = strconv.Atoi(strings.TrimSpace(scrollText))
		if err != nil || scrollIntervalSec <= 0 {
			showError("滚动间隔应该大于0")
			return
		}
	}
	if scrollIntervalSec <= 0 {
		scrollIntervalSec = 1
	}

	if lineKey == "" {
		lineKey = "排队"
	}

	specialUsers := snapshotSpecialUsers()
	if len(specialUsers) == 0 {
		specialUsers = cfg.SpecialUserList
	}

	saveCfg := RunConfig{
		IdCode:                  idCode,
		GuardPrintColor:         styleToLineColor(guardColor),
		GiftPriceDisplay:        giftPriceDisplay,
		GiftPrintColor:          styleToLineColor(giftColor),
		GiftLinePrice:           giftLinePrice,
		CommonPrintColor:        styleToLineColor(commonColor),
		DmDisplayColor:          styleToLineColor(dmColor),
		LineKey:                 lineKey,
		IsOnlyGift:              isOnlyGift,
		AutoJoinGiftLine:        giftJoinLine,
		TransparentBackground:   transparentBackground,
		MaxLineCount:            lineMaxLength,
		CurrentQueueSizeDisplay: displayQueSize,
		EnableMusicServer:       enableMusicServer && !enableNetease,
		EnableNeteaseMusic:      enableNetease,
		DmDisplayNoSleep:        dmNoSleep,
		ScrollInterval:          scrollIntervalSec * 2,
		AutoScrollLine:          autoScrollLine,
		SpecialUserList:         specialUsers,
	}

	resetKeyWordMatch(saveCfg.LineKey)
	setGlobalConfig(saveCfg)
	SetConfig(saveCfg)
	Restart()
}

