# 更新日志

每个版本一节，标题为 `pubspec.yaml` 中的完整版本号。发布工作流会把对应一节写入 GitHub Release 说明。

## 0.3.6+95

本版加入“换源播放”，用于红果第 6 集起因匿名网页 5 集上限无法取流的情况。

- 播放失败页新增“换源播放”（全源版可见）：按当前剧名在其它已启用站源中并发搜索，列出同名/相近剧集；选中后自动打开该站源的同集号播放。
- 换源搜索优先短剧源（黄果视频/AI/旧版、黄豆、剧果、野果、帝果、芽果/猫果/饭果/观果/河果/星果等），并包含自定义源；单个站源 25 秒超时，整体搜索超时从 70 秒放宽到 150 秒，失败可在弹窗内重试。
- 该功能依赖副源确实有这部剧且当前网络能访问；如果全部副源超时/无结果，会提示“其它站源没有找到这部剧”，不会影响前 5 集网页播放。
- 版本 `0.3.6+95`；Android arm64 全源 APK：`dist/android/quanjushijie-0.3.6+95-arm64-v8a.apk`（签名 `CN=quanjushijie`），已覆盖安装到 Xiaomi 2407FRK8EC。测试时手机处于锁屏，需解锁后手动点第 6 集验证“换源播放”入口。

## 0.3.5+94

本版修复“红果第 4 集起网页提示仅开放试看集”的问题。

- 网页公开取流的 UA 从 Android 移动 Chrome 改为桌面 Chrome。实测同一部剧匿名可访问分集从 3 集提高到 5 集；第 1–5 集均能通过 `/api/video/protected/play-info`（720P）或 `fallback-play-info`（普通 MP4）取流，`Range` 返回 `206 video/mp4`，完整 `resolveHongguoMedia` + 本机代理冒烟通过。
- 用户实测的第 4 集此前报 `红果网页仅开放试看集`，现在会正常进入网页公开接口；第 5 集同样可播。
- 继续确认 App 播放接口：匿名/兼容/目录身份、未签名/六签名/旧签名、单集/预加载、7.1.3.32/7.3.5.32/7.3.9.32、注册响应里的 `device_token` 多种 header/query 位置、真实机型指纹（2407FRK8EC）以及 Wi-Fi/移动数据，均返回 HTTP 200 空正文；判断为服务端按接口/风控拦截，未改签名算法。
- 网页匿名窗口仍有上限（桌面版实测 5 集）；第 6 集起会提示 `红果网页仅开放前 5 集试看`。诊断报告会记录 `web_locked` 和实际可访问集数，便于后续继续研究 App 令牌或换源方案。
- 测试：`CHECK_LIVE_HONGGUO=1 go test ./core -run 'TestHongguo(WebPlayLive|ResolveMediaLive)'` 覆盖第 1–5 集；第 4 集完整 resolve + 本机代理通过。`go test ./core -run 'TestHongguoWeb|TestHongguoRepair'` 通过。
- 版本 `0.3.5+94`；Android arm64 全源 APK：`dist/android/quanjushijie-0.3.5+94-arm64-v8a.apk`（签名 `CN=quanjushijie`）。已覆盖安装到 Xiaomi 2407FRK8EC 真机并实测第 4 集正常播放（桌面 UA 网页接口）。第 6 集起仍提示“网页仅开放前 5 集试看”。

## 0.3.4+93

本版修复“红果列表正常、点播取流失败”，并加入 App 内红果取流自检/修复页。

- 新增红果公开网页取流兜底（`provider_hongguo_web_play.go`）：App 链路失败后，用站点自己的 `/api/video/protected/play-info` 与 `/api/video/protected/fallback-play-info` 取普通 MP4；`item_id` 来自详情页 `vid_list`，仅使用网页明确开放的分集，不用试看集冒充目标集。2026-12-03 实测两个剧集的媒体 `Range` 请求均返回 `206 video/mp4`，完整 `resolveHongguoMedia` 冒烟通过。
- App 链路：线上探测显示，当前匿名注册/六签名/旧签名/单集/预加载/目录身份，以及 7.1.3.32、7.3.5.32、7.3.9.32 三套版本组合，均得到 `HTTP 200` 空正文；判断为服务端新增风控/令牌校验，未盲目修改签名算法或版本常量，避免破坏仍可用的目录/详情。新增 `hongguo.playback.response` 诊断（status/bytes/code，不含响应内容），并新增 `web_locked` 分类。
- 新增原生 `hongguoRepair` action：`status`、`check`、`reset`、`deepReset`。安全重置清理匿名播放设备、注册冷却、host 退避、CDN 边缘偏好、站源 RetryAt 与空闲连接；深度重置额外更换目录设备身份（管理员二次确认，保留剧库/游标）。
- 新增 Flutter“红果取流修复”页：五步健康检测、安全重置后复测、Android 换物理网络重试、深度重置、复制/导出脱敏诊断报告；入口在设置、站源管理和播放器错误面板。健康步骤新增 `class`/`errorCode`，播放日记过滤加入 `hongguo.repair.*`。
- 已知限制：网页对匿名用户只开放部分分集；中后段集数若 App 接口仍被风控，页面会显示 `web_locked` 或 App 失败 class，报告可用于后续定位。本版不声称所有分集均已恢复。
- 测试：新增网页取流单元/真实网络测试（`CHECK_LIVE_HONGGUO=1`，含完整 resolve 与 1KB Range）、`hongguoRepair` 清理测试、修复页 widget 测试与报告脱敏测试。
- 版本 `0.3.4+93`；Android arm64 全源 APK 已构建：`dist/android/quanjushijie-0.3.4+93-arm64-v8a.apk`（34.3MB，签名 `CN=quanjushijie`），待真机验证。本机构建设置 `FLUTTER_STORAGE_BASE_URL=https://storage.flutter-io.cn` 可避免 Flutter 引擎依赖从 Google 下载卡住；Gradle 卡住时可用 `GRADLE_OPTS='-Dorg.gradle.daemon=false -Dorg.gradle.workers.max=1'`。

## 0.3.3+92

本版继续加固红果取流，重点解决「匿名设备注册失败后必须重启」「空响应只重试一次」「TLS 协商失败不恢复」「播放中单条 CDN 边缘失败」等断连场景。

- 匿名播放设备注册失败不再永久缓存：15 秒起、按连续失败翻倍、最长 2 分钟冷却后自动重试；新增可安全遗忘身份的 `forgetHongguoPlaybackDevice`，只清除调用方实际使用过的那份身份，30 秒内最多轮换一次，避免多集并发失败触发注册风暴。
- 六签名重试面扩大：空正文、HTTP 401、接口业务码非 0、播放信息格式异常、缺少 `video_model` 会先重签；仍失败时最多更换一次匿名设备号再签一次。403/429（limiter backoff）、5xx、TLS/EOF、缺失分集不会误触发换号。单次取流上限为 3 次播放请求、2 次注册、1 次轮换。
- 红果失败增加结构化分类与统一用户文案（注册失败 / 鉴权被拒 / 当前网络被拒 / 连接中断 / 该集无片源 / 片源不可用），界面和日志不暴露设备号、签名头、媒体地址或 query。
- 接通 `retryHongguoALPN`：`cdnTransport` 对 `fqnovel.com` / `snssdk.com` 的 TLS `no application protocol`、握手重置类错误依次用 HTTP/1.1、h2 重试，并复用 `GetBody` 重放 POST；DNS、证书、取消和普通超时不重试。同步移除已下线 `djapi` host 的 ALPN 白名单。
- 本地播放代理新增 `tp1`–`tp8` 媒体边缘轮换：原 host 优先，403/429/500/502/503/504 或连接失败时按 `1,4,7,8,2,3,5,6` 有界换边，失败边退避 30 秒、成功边记忆 10 分钟；非 `tpN` 地址行为不变。
- Android 实现 `vpnActive` / `bindPhysicalNetwork`：播放取流遇到可重试的出口错误时临时绑定物理网络，调用新增的原生 `resetNetwork`（关闭空闲连接、只清红果 host 的 backoff），重试一次后恢复；浏览器验证/Cloudflare 挑战不触发。
- 播放日记新增 `hongguo.playback.*`、`network.alpn_retry`、`stream.cdn_edge` 事件，便于在 release 包内直接排查。
- 测试：新增注册冷却/单飞/换身份、重试分类、ALPN、CDN 边缘、backoff 清理、NetworkExit 与 `PlaybackLoader` 单次重试等用例。
- 验证（2026-10-31）：`go build ./core ./server`、`go vet ./core` 通过；`go test ./core` 的新增用例全部通过，仅剩两个既有失败（`TestDanmakuTruncationKeepsEmojiIntact`、`TestDuanjuRejectsMismatchedSourceIDsAndCategories`）。`flutter analyze` 仅剩 4 条既有 info；`flutter test test/network_exit_test.dart test/playback_loader_test.dart` 9/9 通过；完整 `flutter test` 仅剩 `rankings_screen_test.dart` 的既有封面异步异常（与本次改动文件无关）。
- Android arm64 全源版 APK 构建通过（`dist/android/quanjushijie-0.3.3+92-arm64-v8a.apk`，包名 `com.duanju.duanju_app`，应用名“全剧视界”，签名证书 `CN=quanjushijie`）。
- Android 真机实测（Xiaomi 2407FRK8EC，Android 16）：安装后应用正常启动，红果列表加载成功；第 1 集和第 48 集均能播放（1080×1920，本地代理 `http://127.0.0.1:...`）。播放日记记录 `hongguo.playback.register_started` → `register_ready` → `attempt`（`mode=unsigned`，171ms，1080P）→ `registered_resolved`，媒体 host 为 `dj-reading-video-x.qznovelvod.com`，证明匿名设备注册与注册设备取流链路生效。实测媒体 host 不是 `tpN` 形式，因此本次未触发 CDN 边缘轮换。
- 构建环境补充：`android/gradle.properties` 关闭 Kotlin 增量编译，避免 pub 缓存在 C:、工程在 E: 时 Kotlin 增量缓存跨盘符报错；Windows 构建需从镜像补齐 media_kit 的 libmpv jar 与 Gradle 9.3.1 发行包。

## 0.3.2+91

- 修复红果播放「红果 App 接口未返回有效数据」：旧 `/novel/player/video_model/v1/` 单集接口现在返回空正文（设备未注册 / 签名不被接受）。取流改为「匿名播放设备注册 + 六签名批量接口」：先调用 `log5-applog-lf.fqnovel.com/service/2/device_register/` 注册匿名设备（gzip + SHA-512 + AES-128-CBC 编码），再以该设备号、安装号、cdid 请求 `/novel/player/multi_video_model/v1/`，按需生成 X-Gorgon / X-Khronos / X-Ladon / X-Argus / X-Helios / X-Medusa 六种签名；返回的 `video_model` 若只给 `fallback_api`，再取 `video_info.data` 并用 `key_seed` 派生 AES-128-CBC 密钥解出媒体地址。原单集接口保留为兼容回退，注册失败或空响应时仍按「匿名注册 → 兼容注册 → 旧接口 → 预加载 → 官网网页」顺序降级。
- 实测（2026-10-30，本机直连红果）：剧集 `7690961604636052505` 的第 1、2 集均返回 1080P 媒体地址、16 字节 CENC 密钥与 2 条线路，耗时约 0.4–0.7 秒；修复前同一请求返回「红果 App 接口未返回有效数据」。
- 新增文件沿用上游 `xiaoguan521/guoapp` 的 GPL-3.0-only 实现（`provider_hongguo_pure_sign.go`、`provider_hongguo_playback_device.go`、`provider_hongguo_signed_media.go`、`provider_hongguo_fallback_media.go`、`provider_hongguo_spade.go`、`network_hongguo_alpn.go`），文件头保留 SPDX 标识与来源说明。
- 验证：`go build ./core/` 通过，`go test ./core -run Hongguo` 全部通过，`go test ./...` 仅剩两个与本次改动无关的既有失败（`TestDanmakuTruncationKeepsEmojiIntact`、`TestDuanjuRejectsMismatchedSourceIDsAndCategories`，在未修改的 HEAD 上同样失败）。
- 移除红果备用取流接口：`djapi.999888456.xyz` 已长期返回 HTTP 525（源站 TLS 握手失败），确认下线。相关常量、请求/响应结构、`resolveHongguoPlaybackAPI` 与响应解密代码一并删除，红果取流不再在失败后白等这一轮超时，错误文案也不再夹带无关的 525。
- 红果 host 判定同步收敛为 `hongguoduanju.com` / `www.hongguoduanju.com`，已下线的备用接口不再被当作红果源排除在 CF 中继之外；`TestIsHongguoProviderURL` 补上该用例。
- 旧改动的验证：`go build ./core/ ./bridge/ ./server/` 通过，`go test ./core/ -run TestIsHongguoProviderURL` 通过。

## 0.3.1+90

本版重点是**修掉 Windows 上的闪退**，三类根因已全部定位并修复（详见 README「Windows 稳定性」）。

- 修复 Windows「播几个视频就闪退」：媒体引擎 `media_kit_video` 2.0.1 的 Windows 插件在切换视频或清晰度时存在并发缺陷，纹理句柄与纹理表不是原子更新，渲染线程会读到中间态并抛 C++ 异常，进程被系统直接杀掉（`0xC0000409`），所以既没有崩溃转储也没有崩溃日志。已把该插件本地化并打补丁（异常只丢一帧、纹理先入表再发布、渲染侧查不到就跳过），上游 2.0.1 未修。
- 修复 Windows「双击后直接闪退、连启动界面都没有」：上一版新增的原生崩溃日志重定向在 Windows 上把系统句柄当作 C 运行时文件描述符传入，触发运行时参数校验并强制结束进程。改为纯 Go 实现后不再触碰 C 运行时。
- 修复站源配置并发读写导致的原生层静默退出（并发 map 读写属于不可恢复错误，重定向日志里能看到完整堆栈）。
- 原生层 8 处后台任务补上异常兜底，单个任务出错不再带崩整个应用；Dart 侧新增全局未捕获异常兜底，崩溃写 `crash.log`，原生致命错误写 `logs/native_stderr.log`。
- 播放器手势对齐 `guoapp3`：左右滑动改为快进 / 快退（固定步长，抬手才跳转，途中只给预览），短促上下滑切集，左侧长按临时调亮度；点击左侧不再直接弹亮度条。步长与长按倍速取自「滑动快进步长」「长按倍速」设置。
- 修复手势提示在亮主题下看不清：深色提示框的文字固定为白色。
- 修复自定义源添加后不出现在源列表、也无法单独开关显示。
- 修复电视端全屏播放按返回键直接退出应用，改为回到选集。
- 搜索新增拼音首字母联想，并支持跨全部可见站源搜索。
- 修复爱看机器人 / A123 站源提示没有内容、以及部分海报 403 不显示。
- 播放器新增播放线路（线路切换）入口。
- 修复「去广告」开关从未生效。
- 修复 Android 出包失败（原生核心在 C 运行时参数解析上报错、Gradle 依赖仓库与 NDK 路径问题）。

## 0.3.0+89

- 移植并合并 `guoapp3` 的 5 项能力：xbpq 自定义源（`provider_xbpq*` / `provider_maccms_*` / `provider_duanju_*` / `provider_custom_maccms.go`）、直播（`live_*.dart` + `native/server/livestream.go`）、站源管理（源显示 + 自定义源管理 `custom_sources_screen.dart`）、播放器去广告（`app_adfilter.go` + 原生回放 m3u8 广告清洗）、本地服务版（`native/server` Go 服务 + web 前端，`scripts/build_web.py`）。
- 版本命名沿用 `guoapp3`：默认版 `duanjushijie`（短剧视界，仅红果）/ 全站源版 `quanjushijie`（全剧视界）；内部标识同步改名，保留既有数据与覆盖升级。
- 构建脚本、平台工程与 B 独有功能（sorani、luna_exo_player、follow_updater、流诊断等）保持不变。
- Android / iOS / macOS / Windows / 本地服务版构建脚本保留。

## 0.2.78+88

- 修复红果播放、下载、剧集详情和推荐翻页全部提示「红果 App 接口未返回有效数据」，0.2.77 的换号也无效。原因是红果开始校验请求签名，播放签名现已补全设备号、授权号和机型信息。0.2.77 加入的设备号注册和被拒换号不再使用。

## 0.2.77+87

- 修复部分设备上红果播放、下载、剧集详情和推荐翻页一直提示「红果 App 接口未返回有效数据」：红果改用向官方注册的设备号，被拒绝时自动换一个新设备号重试（最多 3 次），能用的设备号会保留下来；注册失败时沿用原设备号，10 分钟内不再重复注册。接口偶发的空响应也会自动重试，不再直接报错。

## 0.2.76+86

- 修复剧集封面上的追剧标记挡住「共 N 集」、看不出是否更新：标记移到集数上方，两者同时可见。
- 修复电视端榜单页遥控器移到列表后焦点卡在第一项、无法继续上下移动或返回。
- 电视端播放页播控条显示时按返回键先收起播控条，播控条隐藏后再按返回才退出播放页。
- 修复电视端观看记录、追剧和下载页的搜索框获得焦点后无法移出、不弹输入法：遥控器上下键可移出搜索框，按确认键重新唤起输入法，按返回键收起输入法并移出搜索框。

## 0.2.75+85

- Android 最低系统版本从 8.0 降到 7.0，Android 7.x 设备可以安装。7.x 系统不支持画中画，该入口不会出现。（未实测）
- 电视端播放设置新增「兼容渲染模式」：开启后改用 Skia 渲染（关闭 Impeller），用于排查切换解码方式后仍有声音没画面的电视盒子；切换需确认后自动重启应用生效，播放日记首行记录当前渲染方式。
- 修复系统关闭动画（过渡动画缩放为 0）的设备上弹幕飞得极快、看不清：弹幕滚动不再受系统动画缩放影响，始终按 8 秒穿过画面。

## 0.2.74+84

- 电视端播放设置新增「解码方式」：硬解（默认）保持原有设置；硬解（兼容）和软解（兼容）关闭电视端的 PBO 上传与跳过去块滤波 / IDCT 等加速项，用于排查部分电视盒子有声音没画面的问题，切换后从当前位置重新加载。
- 播放日记新增视频输出诊断，记录实际使用的解码方式、视频输出和像素格式。

## 0.2.73+83

- 剧库启动更快：同一份站源缓存只读取一次，启动时不再因上一次已完成的更新而重复加载整个剧库，剧集数据的 JSON 解析移到后台 isolate，本地追剧数据也不再重复刷新。
- 海报加载更快：HEIC 海报改为最多 3 张同时转码，并优先处理当前屏幕上的海报；缓存清理改为后台节流执行，转码缓存上限调整为 1000 张 / 96MB；已加载过的海报再次出现时直接使用本地文件。
- 首页剧库改为每次展示 60 部，滚到底部再展开下一批；快速滑动或拖动滚动条时，只为停留在屏幕上的海报发起加载，划过的海报会撤销尚未开始的请求。
- 红果剧库首次加载（或清空缓存后）不再一次翻完几十页才显示，首屏只取约 160 部，其余随滚动继续加载；后台更新剧库仍按原来的页数补全。
- 红果剧库和推荐页每次请求从 18 部提高到 54 部，加载同样多的剧，请求数减为原来的三分之一。
- 追剧提醒不再依赖剧库是否完整：启动 30 秒后开始，每 30 分钟在后台检查一批在看或已看的追剧（每轮最多 10 部，同一部剧 6 小时内不重复检查，失败后间隔逐次加倍），发现新集会更新「N 集更新」提醒；想看、手动标记为已看和已完结的剧不检查，已关闭的站源不检查。（开发快照，未经真机验证）
- 播放页选集标题显示剧集状态（已完结 / 连载中），状态未知时不显示。
- 修复野果站源改版后无法加载（「野果页面未提供有效的接口入口」）：页面不再提供接口地址时，改从站点脚本中读取。
- 野果更新中转站地址并识别新的备用线路，主线路不可用时可自动切换。
- 修复版本号显示过时：诊断日志不再写死旧版本号，Windows 和 iOS 的「关于」页面也改为读取安装包里的实际版本。

## 0.2.72+82

- 修复红果源无法播放：红果 App 接口改用 Argus551 + Ladon 签名，并兼容新版播放信息的返回格式。
- Windows 切换到其他窗口时不再暂停播放、弹幕和画质增强，只有最小化或隐藏窗口时才暂停。

## 0.2.72+81

- 修复黄果 AI 剧集不对版：分集列表误把详情页的热门、推荐链接当作分集，导致不同剧的开头几集都是同一个视频、集数也与首页显示不一致。

## 0.2.72+80

- 修复发现页滑动加载更多时偶发的明显卡顿：剧集过滤不再对每一项重复计算站源分组，HEIC 海报缓存清理移到后台 isolate 执行。
- 修复 Windows 端部分剧集播放时画面右侧和底部出现绿边：硬件解码改为 d3d11va-copy 模式。
- 播放控制栏出现时不再整体压暗画面，只在顶栏和底栏处保留边缘渐变。
- 播放 / 暂停、上一集、下一集按钮从画面中间移到底部工具栏左侧（手机与桌面，TV 不变）。
- 修复 Windows 端画质增强始终保持原画：渲染环境判定不再依赖拿不到的 mpv 信息，增强着色器资源不再因换行符转换校验失败，着色器档在无法读取渲染 pass 时改用挂载状态确认生效。
- 修复关闭或切换画质增强时色度缩放设置无法还原导致增强被停用的问题。
- 移除 Windows 端「硬件增强」（d3d11vpp）档：硬解改为 d3d11va-copy 后该档已无法使用。

## 0.2.72+79

- 移除站源密码锁，以及连点「最近观看」打开密码锁的隐藏入口。
- 全站源版可在站源管理中逐个开关站源：黄豆、剧果、野果、帝果、黄果视频 / 黄果 AI / 黄果旧版默认关闭，其余站源默认开启。开关全局生效，仅管理员可以切换；关闭后等同当前用户没有该站源权限。
- 升级后原密码锁设置不迁移，敏感站源回到默认关闭；站源开关不包含在备份中。
- 修复站源管理页黄果分组内显示错误信息时页面构建失败的问题。
- 站源全部关闭时，发现页隐藏切换站源按钮，排序与筛选、多选下载、搜索按钮置灰。
