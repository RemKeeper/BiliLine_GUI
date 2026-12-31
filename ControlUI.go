package main

import (
	"time"

	"github.com/egoist/mygo/ui"
	s "github.com/egoist/mygo/style"
)

func controlView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text("队列控制").Style(s.FontSize(18), s.FontWeight(s.Bold))
			if getConfigSnapshot().EnableNeteaseMusic {
				ui.Button("直播点歌").OnClick(openMusicWindow)
			}
			ui.Textf("共 %d 人", ui.NewMemo(func() int {
				snap := queueSnapshot.Get()
				return len(snap.GuardLine) + len(snap.GiftLine) + len(snap.CommonLine)
			})).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})
		ui.Divider()
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Show(func() bool { return queueSnapshot.Get().IsEmpty() }, func() {
					ui.Text("当前队列为空").Style(s.TextColor(s.Palette.TextMuted))
				})
				ui.For(func() []queueItem { return buildQueueItems(queueSnapshot.Get()) }, func(item queueItem) string { return item.Key }, func(item queueItem) {
					queueRow(item)
				})
			})
		})
		ui.DialogFor(markTargetSig, func(t *markTarget, panel ui.Element) {
			panel.Label("选择截止日期")
			ui.Text("选择截止日期").Style(s.FontWeight(s.Bold))
			ui.Text(t.UserName).Style(s.TextColor(s.Palette.TextMuted))
			date := ui.NewSignal(time.Now())
			ui.Field("截止日期", func() {
				ui.DateInput(date)
			})
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button("取消").OnClick(func() { markTargetSig.Set(nil) })
				ui.PrimaryButton("确定").OnClick(func() {
					chosen := date.Peek()
					end := time.Date(chosen.Year(), chosen.Month(), chosen.Day(), 23, 59, 59, 0, time.Local).Unix()
					setSpecialUser(t.OpenID, SpecialUserStruct{EndTime: end, UserName: t.UserName})
					markTargetSig.Set(nil)
				})
			})
		})
	})
}

func buildQueueItems(snap LineRow) []queueItem {
	items := make([]queueItem, 0, len(snap.GuardLine)+len(snap.GiftLine)+len(snap.CommonLine))
	for _, l := range snap.GuardLine {
		items = append(items, queueItem{
			Key:      "guard:" + l.OpenID,
			OpenID:   l.OpenID,
			UserName: l.UserName,
			Color:    lineColorToStyle(l.PrintColor, s.RGB(255, 255, 255)),
			Kind:     GuardLineType,
		})
	}
	for _, g := range snap.GiftLine {
		items = append(items, queueItem{
			Key:       "gift:" + g.OpenID,
			OpenID:    g.OpenID,
			UserName:  g.UserName,
			Color:     lineColorToStyle(g.PrintColor, s.RGB(255, 255, 255)),
			Kind:      GiftLineType,
			GiftPrice: g.GiftPrice,
		})
	}
	for _, l := range snap.CommonLine {
		items = append(items, queueItem{
			Key:      "common:" + l.OpenID,
			OpenID:   l.OpenID,
			UserName: l.UserName,
			Color:    lineColorToStyle(l.PrintColor, s.RGB(255, 255, 255)),
			Kind:     CommonLineType,
		})
	}
	return items
}

func queueRow(item queueItem) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(8), s.Radius(6), s.Background(s.Palette.Surface)).Children(func() {
		ui.Text(item.UserName).Style(s.TextColor(item.Color), s.FontWeight(s.Medium), s.Grow(1))
		if item.Kind == GiftLineType {
			ui.Textf("¥%.2f", item.GiftPrice).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		}
		ui.Button("删除").OnClick(func() {
			DeleteLine(item.OpenID)
		})
		ui.Button("标记为特殊用户").Disabled(func() bool {
			return containsSpecialUser(specialUsers.Get(), item.OpenID)
		}).OnClick(func() {
			markTargetSig.Set(&markTarget{OpenID: item.OpenID, UserName: item.UserName})
		})
	})
}
