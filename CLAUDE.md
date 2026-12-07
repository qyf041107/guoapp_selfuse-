# CLAUDE.md

本文件是本仓库的常驻工作说明。每次改动核心链路后，回看并更新对应章节（尤其是“当前工作状态”和“红果取流”）。

## 项目概览

- 产品：全剧视界 / 短剧视界（同一代码库两个构建变体）。
- 技术栈：Flutter/Dart UI + Go 原生核心，通过 C FFI 调用（`native/bridge/main.go` ↔ `lib/core_bridge.dart`）。
- 平台：Android、Windows、iOS；另有本地 Web/服务器版 `native/server`。
- 主要目录：
  - `lib/`：Flutter 页面、播放器、下载、局域网、站源 UI。
  - `native/core/`：站源请求、解析、签名、取流、播放代理、下载。
  - `native/bridge/`：`c-shared` FFI 桥。
  - `native/server/`：本地服务器/Web 版。
  - `packages/`：打过补丁的 media_kit 相关包。
  - `scripts/`：各平台构建与打包脚本。
- 版本号在 `pubspec.yaml`；每个版本必须在 `CHANGELOG.md` 增加同名小节（标题如 `## 0.3.2+91`）。

## 构建与测试

本机工具链（2026-10-31）：

- Go 1.25.9：`E:\tools\go\bin`
- Flutter 3.47.9：`E:\tools\flutter\bin`
- JDK 17；Android SDK：`C:\Users\DELL\AppData\Local\Android\Sdk`（含 NDK、platform-tools）
- 这些目录不在默认 PATH，运行命令前先 `export PATH="/e/tools/go/bin:/e/tools/flutter/bin:$PATH"`。
- 本机 Flutter SDK 的 `flutter_tools` 有一段“无开发者模式时复制插件目录”的本地补丁。2026-10-31 已把它误用的 `Directory.copySync` 改为递归复制；重装 Flutter 后若 `flutter` 报同样错误，需要重新打这个补丁，否则工具快照无法生成。
- 本机访问 pub.dev / services.gradle.org / storage.googleapis.com 不稳定。依赖已缓存时可跳过 `pub get`，直接：
  `/c/Python311/python.exe scripts/build_android.py` 会先跑 `flutter pub get`；网络失败时改用手动命令
  `flutter build apk --release --split-per-abi --no-pub --dart-define=ALL_SOURCES=true --target-platform android-arm64`。
  Flutter 引擎依赖卡在 Google 时设置 `FLUTTER_STORAGE_BASE_URL=https://storage.flutter-io.cn`（必要时同时设
  `PUB_HOSTED_URL=https://pub.flutter-io.cn`）；Gradle 卡住时加
  `GRADLE_OPTS='-Dorg.gradle.daemon=false -Dorg.gradle.workers.max=1'`，并先 `./gradlew --stop`。2026-12-04
  用这套组合成功构建 0.3.4+93。
  Gradle 9.3.1 发行包可从 `https://repo.huaweicloud.com/gradle/gradle-9.3.1-all.zip` 补到
  `~/.gradle/wrapper/dists/gradle-9.3.1-all/<hash>/`（同时创建 `.zip.ok`）。
- `android/gradle.properties` 已设置 `kotlin.incremental=false`：本机 pub 缓存在 C:、工程在 E:，
  Kotlin 增量缓存无法跨盘符相对化源文件（`different roots`），不关闭会构建失败。md 依赖缓存也常需
  从 `ghproxy.net` 补下载 media_kit 的 libmpv jar 到 `build/media_kit_libs_android_video/v1.1.7/`。

```bash
# Android（全源版 = 全剧视界；默认版是短剧视界）
# 默认 python 是 3.6.5，脚本需要 3.7+；本机用 C:\Python311\python.exe
/c/Python311/python.exe scripts/build_android.py --abi arm64-v8a --all-sources

# Go 测试（在 native/ 下）
go test ./core ./bridge ./server
go vet ./core
gofmt -l core

# Flutter
flutter analyze
flutter test
```

- Android 签名：`android/key.properties` + `android/app/quanjushijie-release.jks`（不入库）；`applicationId = com.duanju.duanju_app`。
- 覆盖升级必须同证书；否则先导出配置备份，再卸载/安装/恢复。
- 不要手工提交 `dist/` 或生成的 `jniLibs`。

## 代码约定

- 红果相关文件多为 `// SPDX-License-Identifier: GPL-3.0-only`，保留该头。
- 用户可见错误由各 provider 的 `publicError`/专用文案生成；诊断日志会脱敏 URL 查询参数。**不得**在日志或 UI 泄露 `device_id`、`install_id`、`cdid`、签名头、完整媒体 URL/query。
- 原生错误尽量带 `errors.Is` 可判定的 sentinel/typed error；重试必须有界。
- 改动签名算法、请求体、查询参数顺序、注册包加密格式属于高风险，非必要不要动。
- 站源/播放改动要同时考虑后台下载、预加载、局域网播放，不要只修播放页。

## 红果取流（重点）

链路（`native/core/`）：

1. 匿名播放设备注册：`provider_hongguo_playback_device.go`（`log5-applog-lf.fqnovel.com`，gzip + SHA-512 + AES-128-CBC；身份仅进程内缓存）。
2. 批量取流：`provider_hongguo_signed_media.go`（`/novel/player/multi_video_model/v1/`，六签名）。
3. 加密/解密：`provider_hongguo_spade.go`、`provider_hongguo_fallback_media.go`（`key_seed`、`spade_a`、CENC key）。
4. 降级：匿名注册 → 兼容注册 → 旧单集接口 → 预加载 → 官网网页。
5. 播放：本地 `127.0.0.1` 代理（`app_stream.go`），再由 libmpv 拉流。

关键约束：

- 没有账号/Cookie/session，不要引入登录或持久化设备号。
- 不要恢复已下线的 `djapi.999888456.xyz`。
- 失败分类在 `provider_hongguo_playback_errors.go`：
  - 可重签：空正文、401、非 0 code、格式异常、无 `video_model`。
  - 换新设备号：上述失败在重签后仍失败时，最多一次、30 秒冷却。
  - 不重签/不换号：403/429（limiter backoff）、5xx、TLS/EOF、缺分集。
- ALPN 重试在 `network_hongguo_alpn.go`，由 `network_cdn.go` 的 Hongguo 分支调用。
- 播放代理的 `tpN` CDN 边缘轮换只在实测媒体 host 确认为 `tpN.*novelvod.com` 形式后启用，原 host 永远优先。

## 当前工作状态（2026-10-31）

用户：Android 旧版全剧视界，红果“取流失败打不开”。已批准计划：
`C:\Users\DELL\.claude\plans\c-users-dell-documents-xwechat-files-wx-glistening-kettle.md`。

已完成（Phase 1）：

- 注册失败改为 15s 起、上限 2min 的冷却重试；`forgetHongguoPlaybackDevice` 可安全换身份。
- 六签名触发面扩大 + 失败后最多换一次设备号（有界：3 次播放请求、2 次注册）。
- 错误分类/用户文案集中到 `provider_hongguo_playback_errors.go`。
- ALPN 重试接入 `cdnTransport`；移除已下线的 `djapi` host。
- 新增本文件。

已完成（Phase 2）：

- `tpN` CDN 边缘轮换（`network_hongguo_media_edge.go` + `app_stream.go`）：原 host 优先，失败边 30s 退避，成功边记忆 10min；非 `tpN` 地址行为不变。
- Android `vpnActive`/`bindPhysicalNetwork` 已在 `MainActivity.kt` 实现；`PlaybackLoader` 对可重试出口错误借用物理网络并重试一次；Go 新增 `resetNetwork`（关闭空闲连接 + 清红果 backoff）。
- 日记过滤加入 `hongguo.playback.*` 与 `network.alpn_retry`；`stream.cdn_edge` 记录边缘轮换。
- Go/Dart 测试已补（注册冷却/单飞/换身份、重试分类、ALPN、边缘、backoff、NetworkExit）。

已完成（Phase 3）：

- `go test ./core` 新增用例全过（仅剩两个既有失败）；`go vet ./core` 干净。
- `flutter analyze` 仅剩 4 条既有 info；新增 Dart 测试 9/9 通过；完整 `flutter test` 仅剩 `rankings_screen_test.dart` 既有失败。
- 版本 `0.3.3+92`、README/CHANGELOG 已更新。
- Android arm64 全源版 APK 构建成功：`dist/android/quanjushijie-0.3.3+92-arm64-v8a.apk`（签名 `CN=quanjushijie`）。
- 真机实测（Xiaomi 2407FRK8EC，Android 16）：红果列表正常，第 1、48 集可播放；日记显示 `register_started` → `register_ready` → `attempt`（unsigned，171ms，1080P）→ `registered_resolved`，媒体 host `dj-reading-video-x.qznovelvod.com`。实测 host 非 `tpN`，边缘轮换未触发。

当前状态（2026-10-31）：

- 已提交 `f48780c` 并 push 到 `origin/main`（`https://github.com/qyf041107/guoapp_selfuse-.git`）。
- 已创建 GitHub Release `app-v0.3.3-92`，附 Android arm64 APK：
  `https://github.com/qyf041107/guoapp_selfuse-/releases/tag/app-v0.3.3-92`
- 真机实测通过：红果列表、第 1/48 集播放、注册/取流日记均正常。

注：`CLAUDE.md` 在 `.gitignore` 中（第 43 行），默认不会随代码提交；如需入库要先调整 `.gitignore`。

## 当前工作状态（2026-12-03，0.3.4+93）

- 用户反馈红果列表正常但点播取流失败。2026-12-03 线上探测：App 播放接口对匿名注册/兼容注册/目录身份、未签名/六签名/旧签名、单集/预加载和 7.1.3.32/7.3.5.32/7.3.9.32 三套版本组合均返回 HTTP 200 空正文，判断为服务端新增风控/令牌校验；未改签名算法与版本常量。
- **主修复**：新增公开网页取流兜底 `native/core/provider_hongguo_web_play.go`。读取 `hongguoduanju.com/detail?series_id=` 的 `vid_list`，调用 `/api/video/protected/play-info`（720P legacy MP4）或 `/api/video/protected/fallback-play-info`（普通 MP4）。实测 2026-12-03 两个剧集 Range 206/video/mp4；完整 `resolveHongguoMedia` 冒烟约 1.8s 通过。注意网页匿名只开放 `accessible_episode_cnt` 个分集，中后段集数返回 `web_locked`。
- **自检/修复**：新增 `hongguoRepair` action（status/check/reset/deepReset）与 `lib/hongguo_repair_screen.dart`；安全重置清播放身份/注册冷却/退避/CDN 边缘/站源 RetryAt/空闲连接，深度重置更换目录设备身份（管理员确认）。入口：设置、站源管理红果分组、播放器错误面板。
- **诊断**：`hongguo.playback.response` 记录 status/bytes/code（不含内容）；`hongguo.playback.web_resolved/web_failed`；健康步骤新增 `class`/`errorCode`；日记过滤加入 `hongguo.repair.*`；报告导出前脱敏。
- **测试**：`go test ./core -run 'TestHongguoWeb|TestHongguoRepair'` 通过；门控真实网络 `CHECK_LIVE_HONGGUO=1 go test ./core -run 'TestHongguo(Web|Resolve)'` 通过；完整 `go test ./core` 仅剩两个既有失败。`dart analyze` 修改文件无问题。
- 新增探针（门控、默认跳过）：`provider_hongguo_detail_live_test.go`、`provider_hongguo_app_probe_live_test.go`，用于下次确认 App 接口/详情字段是否变化。
- 构建（2026-12-04）：`dist/android/quanjushijie-0.3.4+93-arm64-v8a.apk`（34.3MB，`versionName 0.3.4`，签名 `CN=quanjushijie`）。Flutter 引擎依赖需用 `FLUTTER_STORAGE_BASE_URL=https://storage.flutter-io.cn`，Gradle 需 `--no-daemon`/`--max-workers=1` 才稳定。
- 待办：真机验证前几集与修复页；中后段集数若 App 接口仍被风控，需继续研究新令牌/换源方案。

## 当前工作状态（2026-12-07，0.3.5+94）

- 用户实测第 4 集仍报 `红果网页仅开放试看集`。定位：网页详情页按 UA 给出不同匿名窗口——移动 UA 3 集，桌面 Chrome UA 5 集；第 4 集在桌面窗口内。
- `hongguoWebPlayerUA` 改为桌面 Chrome；详情、`/api/video/protected/*` 和媒体请求统一使用。实测第 1–5 集均可解析并 Range 206/video/mp4，第 4 集完整 `resolveHongguoMedia` + 本机代理通过。
- App 播放接口继续探测：注册响应 `device_token` 的 `X-Tt-Token`/`X-SS-Token`/`X-Device-Token`/query/Bearer 等位置、真实机型 `2407FRK8EC` 指纹、Wi-Fi/移动数据，全部 HTTP 200 空正文；未改签名算法。
- 第 6 集起仍 `web_locked`，错误文案会显示“红果网页仅开放前 N 集试看”。继续方向：App 新令牌/账号解锁/换源。
- 新增探针（门控、默认跳过）：`provider_hongguo_register_probe_live_test.go`、`provider_hongguo_fingerprint_probe_live_test.go`。
- 构建 0.3.5+94：仍需 `FLUTTER_STORAGE_BASE_URL=https://storage.flutter-io.cn` + `GRADLE_OPTS='-Dorg.gradle.daemon=false -Dorg.gradle.workers.max=1'`。
- 构建/安装（2026-12-07）：`dist/android/quanjushijie-0.3.5+94-arm64-v8a.apk` 已覆盖安装到 Xiaomi 2407FRK8EC，实测第 4 集正常播放。
- 待办：第 6 集起仍受匿名网页 5 集上限限制；需继续研究 App 新令牌/账号解锁/换源。

## 当前工作状态（2026-12-07，0.3.6+95）

- 用户选择“换源播放”路线。新增 `lib/source_switch_sheet.dart`：播放失败页“换源播放”按剧名调用 `searchAcross`，列出其它站源的同名/相近剧，选中后 `detail` 取同集号并 `pushReplacement` 到新 `PlayerScreen`。
- 搜索源优先短剧源与自定义源；单源 25s 超时，`searchAcross` 的 Dart 超时从 70s 放宽到 150s；弹窗内可重试。
- 入口仅在 `SourceSite.values.length > 1`（全源版）显示；默认短剧视界不显示。
- 换源是否成功取决于副源有该剧且网络可达；前 5 集仍走网页公开接口，不受影响。
- 构建/安装（2026-12-07）：`dist/android/quanjushijie-0.3.6+95-arm64-v8a.apk` 已覆盖安装到 Xiaomi 2407FRK8EC；测试时手机锁屏，入口/搜索需解锁后手动点第 6 集验证。
- 待办：真机验证“换源播放”入口与搜索结果；若副源全超时，需继续找可用源或换号/账号方案。
