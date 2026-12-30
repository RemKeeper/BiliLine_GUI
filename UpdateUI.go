package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	s "github.com/egoist/mygo/style"
)

func updateView(v VersionSct) func() {
	return func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(10)).Children(func() {
			ui.Text("检测到新版本").Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(s.RGB(100, 221, 221)))
			ui.Text(v.Version).Style(s.FontWeight(s.Medium))
			ui.Text(fmt.Sprintf("版本号:%d", v.VersionCount)).Style(s.TextColor(s.Palette.TextMuted))
			ui.Text(v.UpdateDate).Style(s.TextColor(s.Palette.TextMuted))
			ui.Text("变更记录:").Style(s.FontWeight(s.Medium))
			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					for _, msg := range v.Changelog {
						ui.Text("• " + msg).Style(s.FontSize(12))
					}
				})
			})
			ui.PrimaryButton("下载更新").OnClick(func() {
				_ = AgreeOpenUrl(v.UpdateUrl)
			})
		})
	}
}
