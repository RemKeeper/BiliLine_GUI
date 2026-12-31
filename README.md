# 哔哩哔哩排队姬 GUI版本

可运行版本，请前往哔哩哔哩饭饭下载

https://play-live.bilibili.com/details/1662382413323



### 使用教程

感谢@幻芯al 制作教程
https://space.bilibili.com/431919235


如有使用问题，请进群 659559309

### 内置直播点歌（Windows）

1. 在配置页面勾选「启用内置点歌」，保存并重启。原网易云配置继续生效。旧版端口 99 外部插件仍可单独使用，两个模式互斥。
2. 从主页面或队列控制窗口打开「直播点歌」，在顶栏选择网易云音乐或 B 站，用对应 App 扫码确认。两个账号的登录信息分别保存在本机用户目录（Windows 使用 DPAPI 加密），退出登录只清除当前平台。请勿分享登录文件。
3. 选择歌单和起播歌曲，也可搜索并加入队列。B 站「我的歌单」下可横向切换收藏夹、订阅合集、稍后再看、关注的 UP 主投稿、分 P 视频。点击视频旁的「分 P」，或输入 BV 号、视频链接后加载分 P。关闭窗口不停止播放。
4. 观众发送 `点歌 歌名 歌手`（例如 `点歌 晴天 周杰伦`）。程序按顺序取搜索首条结果，空闲时立即播放，否则等当前曲目结束。待播点歌最多 100 首；点歌结束后自动续播歌单下一首，不重复已经播放的曲目。不可播放的歌曲会跳过。
5. 主页面可复制「点歌组件Url」，在 OBS 中添加浏览器源即可展示当前歌曲、单行歌词和点歌列表。页面背景透明。网易云按歌曲 ID 获取歌词；B 站会先读取视频识别到的曲名，再按网易云 / QQ 音乐 / 酷狗匹配。没有歌词时显示「暂无歌词」。

运行中切换只影响新搜索和新点歌，不打断播放，已排队歌曲和原歌单保留各自音源。B 站按视频搜索默认排序取第一条，默认播放第一分 P 的音频。切换后请等对应账号登录完成再点歌。

B 站音频默认由程序内部解码，并与网易云一样做响度均衡。若内部解码失败，且本机 PATH 中能运行 `ffmpeg -version`，会自动回退到 FFmpeg。单条音频下载上限为 64 MiB，下载超时为 90 秒，长视频可能无法播放。内置模式使用本机音频输出，不提供旧插件的 `/music` 页面。仅播放账号有权访问的音频，直播使用前请确认授权。程序会预加载下一首，实际衔接时间受网络与音频设备影响。

### 构建与发布

界面使用 [MyGo](https://github.com/egoist/mygo) 原生 UI 重写，不再依赖 Fyne / CGO。

正式发布产物以 **Windows GUI `.exe`** 为主（`go build -ldflags "-w -s -H=windowsgui"`）。

开放平台密钥（`AccessKey` / `AccessSecret` / `AppID`）在源码中保持空占位，**不要写入仓库**。GitHub Actions 在构建时用仓库 Secrets 注入：

- `ACCESSKEY`
- `ACCESSSECRET`
- `APPID`

推送 `v*.*.*` 标签，或在 Actions 里手动 `workflow_dispatch`，会构建 Windows 可执行文件并用 `GITHUB_TOKEN` 创建 GitHub Release（无需再配置个人 `ACCESS_TOKEN`）。Linux amd64 为可选附加产物，失败不会挡住 Windows 发布。

窗口图标 `Icon.png` 已随源码提供，普通构建无需 Node.js。修改 `Resource/bilibili-line.svg` 后，在项目根目录运行 `go generate main.go`（需 Node.js 和 npx），重新生成 256×256 透明 PNG，再编译即可更新所有窗口图标。

本地自行编译（需 Go 1.27+，MyGo 不需要 CGO）：

```bash
go build -ldflags "-w -s"
# Windows GUI 发布构建：
# go build -ldflags "-w -s -H=windowsgui" -tags mygo_nowebview
```

队列 / 弹幕 / 点歌 HTTP 展示默认先监听 `100` 端口（兼容现有 Windows / OBS 浏览器源）。在 Linux 等非 root 环境若绑定失败，会回退到 `10100`。可用环境变量 `BILILINE_HTTP_PORT` 指定端口。主界面复制的排队 / 弹幕 / 点歌 URL 会使用实际监听端口。点歌展示页为 `/music`。音乐插件仍使用 `99` 端口。




![fe32c688d8d4f1b434c61c9643ea57ab_0](https://github.com/RemKeeper/BiliLine_GUI/assets/78486275/d30e6b9e-93b6-460c-842e-9ca837f61d1a)

![6cd47a93e62e4cd1f5f8dcb067c35233_0](https://github.com/RemKeeper/BiliLine_GUI/assets/78486275/d9c4ee2a-6b13-42bf-9cdb-ec79f79634b2)

![c249310d3dc1433b0234cbdff36d4ff4_0](https://github.com/RemKeeper/BiliLine_GUI/assets/78486275/4ce009bc-90dc-45ea-90ed-9a02135a9210)

![257b09711aa677031abcc371e20c7f25_0](https://github.com/RemKeeper/BiliLine_GUI/assets/78486275/c603ee5e-835d-480b-ab3c-570d29dac164)

![5ddd4c17e3052ae3f2a84309144892e1_0](https://github.com/RemKeeper/BiliLine_GUI/assets/78486275/103deb70-3759-4aa3-88a6-99b9a4c6297b)
