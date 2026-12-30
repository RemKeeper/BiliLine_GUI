package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestMainWindowViewRenders(t *testing.T) {
	roomInfoLoading.Set(false)
	mainFailed.Set(false)
	mainPage.Set("main")
	roomInfo.Set(RoomInfo{})
	coverImage.Set(nil)

	tester := ui.NewTester(func() { mainWindowView(nil) }, 720, 640)
	defer tester.Close()
	if !tester.HasText("标题:") {
		t.Fatalf("main view missing title label, texts=%v", tester.Texts())
	}
	if !tester.HasText("重新设置") {
		t.Fatalf("main view missing config button, texts=%v", tester.Texts())
	}
}

func TestConfigViewRenders(t *testing.T) {
	mainPage.Set("config")
	tester := ui.NewTester(func() { mainWindowView(nil) }, 720, 640)
	defer tester.Close()
	if !tester.HasText("配置页面") {
		t.Fatalf("config view missing heading, texts=%v", tester.Texts())
	}
	if !tester.HasText("保存配置并开始") {
		t.Fatalf("config view missing save button, texts=%v", tester.Texts())
	}
}

func TestControlViewRenders(t *testing.T) {
	queueSnapshot.Set(LineRow{
		GuardLine: []Line{{OpenID: "u1", UserName: "舰长用户"}},
	})
	tester := ui.NewTester(controlView, 400, 600)
	defer tester.Close()
	if !tester.HasText("舰长用户") {
		t.Fatalf("control view missing queue user, texts=%v", tester.Texts())
	}
	if !tester.HasText("标记为特殊用户") {
		t.Fatalf("control view missing mark button, texts=%v", tester.Texts())
	}
}

func TestUpdateViewRenders(t *testing.T) {
	v := VersionSct{Version: "9.9.9", VersionCount: 99, UpdateDate: "2026-01-01", Changelog: []string{"修复问题"}, UpdateUrl: "https://example.com"}
	tester := ui.NewTester(updateView(v), 300, 300)
	defer tester.Close()
	if !tester.HasText("检测到新版本") {
		t.Fatalf("update view missing heading, texts=%v", tester.Texts())
	}
	if !tester.HasText("修复问题") {
		t.Fatalf("update view missing changelog, texts=%v", tester.Texts())
	}
}
