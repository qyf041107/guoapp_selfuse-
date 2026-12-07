// SPDX-License-Identifier: GPL-3.0-only
package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// 红果网页播放的公开接口。网页播放器在浏览器里不依赖 App 的匿名设备
// 注册和六签名，而是走 /api/video/protected/*。这条链路只对站方公开的
// 可访问分集有效；对需要 App 授权的分集会返回 web_locked，仍交给 App
// 取流。所有请求都沿用站点自己的 Origin/Referer，不携带账号或 Cookie。
const (
	// 桌面版网页对匿名用户开放的可访问分集比移动版多（实测 5 vs 3）。
	// 详情页、播放接口和媒体请求都使用同一个桌面 Chrome UA。
	hongguoWebPlayerUA    = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	hongguoWebVideosTTL   = 10 * time.Minute
	hongguoWebPostTimeout = 10 * time.Second
)

var hongguoWebItemID = regexp.MustCompile(`^v1_[A-Za-z0-9_-]{1,80}$`)

type hongguoWebVideosEntry struct {
	Title      string
	VIDs       []string
	Accessible int
	ExpiresAt  time.Time
}

// fetchHongguoWebVideos 读取详情页里的可访问分集列表。网页对匿名用户
// 只暴露 accessible_episode_cnt 个 v1_ item id；这既用于章节兜底，也用
// 于公开播放接口的集数映射。
func (d *Downloader) fetchHongguoWebVideos(ctx context.Context, seriesID string) (string, []string, int, error) {
	seriesID = strings.TrimSpace(seriesID)
	if seriesID == "" {
		return "", nil, 0, errors.New("红果剧集 ID 无效")
	}
	client := d.hongguoClient()
	now := time.Now()
	client.mu.Lock()
	if cached, found := client.webVideos[seriesID]; found && now.Before(cached.ExpiresAt) {
		client.mu.Unlock()
		return cached.Title, append([]string(nil), cached.VIDs...), cached.Accessible, nil
	}
	client.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return "", nil, 0, err
	}
	requestCtx := context.WithValue(ctx, providerTextUserAgentKey{}, hongguoWebPlayerUA)
	body, err := d.fetchProviderText(requestCtx, hongguoBaseURL+"/detail?series_id="+url.QueryEscape(seriesID), hongguoBaseURL+"/")
	if err != nil {
		return "", nil, 0, err
	}
	page := routerLoaderMap(parseRouterData(body), "detail_page", "detail_")
	detail, _ := page["seriesDetail"].(map[string]any)
	if len(detail) == 0 {
		return "", nil, 0, errors.New("红果详情页没有返回剧集信息")
	}
	title := firstNonEmpty(mapString(detail, "series_name", "series_title", "name"), seriesID)
	var vids []string
	for _, value := range anyList(detail["vid_list"]) {
		vid := strings.TrimSpace(fmt.Sprint(value))
		if vid == "" || vid == "<nil>" {
			continue
		}
		vids = append(vids, vid)
	}
	if len(vids) == 0 {
		return title, nil, 0, errors.New("红果详情页没有返回分集 ID")
	}
	accessible, _ := strconv.Atoi(mapString(detail, "accessible_episode_cnt"))
	entry := hongguoWebVideosEntry{Title: title, VIDs: append([]string(nil), vids...), Accessible: accessible, ExpiresAt: now.Add(hongguoWebVideosTTL)}
	client.mu.Lock()
	if len(client.webVideos) >= 32 {
		for key, cached := range client.webVideos {
			if now.After(cached.ExpiresAt) {
				delete(client.webVideos, key)
			}
		}
		if len(client.webVideos) >= 32 {
			client.webVideos = map[string]hongguoWebVideosEntry{}
		}
	}
	client.webVideos[seriesID] = entry
	client.mu.Unlock()
	return title, vids, accessible, nil
}

// resolveHongguoWebPlayInfo 通过网页公开播放接口取一条可直接播放的 MP4。
// webItemID 非空时（网页章节 ID）直接使用；否则按集数从 vid_list 映射。
// 这条链路不返回 CENC 密钥，媒体是普通 MP4，交给本机代理直传即可。
func (d *Downloader) resolveHongguoWebPlayInfo(ctx context.Context, seriesID string, episode int, webItemID string) (providerMedia, error) {
	started := time.Now()
	seriesID = strings.TrimSpace(seriesID)
	if !hongguoNumericID.MatchString(seriesID) {
		return providerMedia{}, errors.New("红果剧集 ID 无效")
	}
	webItemID = strings.TrimSpace(webItemID)
	if webItemID == "" {
		if episode < 1 {
			return providerMedia{}, hongguoPlaybackClassify(errHongguoPlaybackWebUnavailable, "红果网页播放集数无效")
		}
		_, vids, accessible, err := d.fetchHongguoWebVideos(ctx, seriesID)
		if err != nil {
			return providerMedia{}, hongguoPlaybackClassify(errHongguoPlaybackWebUnavailable, "红果网页详情暂不可用")
		}
		if episode > len(vids) || accessible > 0 && episode > accessible {
			message := "红果网页仅开放试看集"
			if accessible > 0 {
				message = fmt.Sprintf("红果网页仅开放前 %d 集试看", accessible)
			}
			return providerMedia{}, hongguoPlaybackClassify(errHongguoPlaybackWebLocked, message)
		}
		webItemID = vids[episode-1]
	}
	if !hongguoWebItemID.MatchString(webItemID) {
		return providerMedia{}, hongguoPlaybackClassify(errHongguoPlaybackWebUnavailable, "红果网页分集 ID 无效")
	}
	referer := hongguoBaseURL + "/player/" + url.PathEscape(seriesID) + "/" + url.PathEscape(webItemID)

	// 优先尝试 play-info：部分分集会直接返回 legacy_play_info 的 720P MP4。
	if result, err := d.postHongguoWebJSON(ctx, "/api/video/protected/play-info", referer, map[string]any{
		"series_id": seriesID, "item_id": webItemID, "definition": "720p",
	}); err == nil {
		if media, ok := hongguoWebLegacyMedia(result); ok {
			d.recordHongguoWebResolved(media, "legacy", started)
			return media, nil
		}
	}

	// play-info 返回 DASH（play_info/kid）或不可用时，退到普通 MP4 接口。
	var lastErr error
	for _, force := range []bool{false, true} {
		if err := ctx.Err(); err != nil {
			return providerMedia{}, err
		}
		result, err := d.postHongguoWebJSON(ctx, "/api/video/protected/fallback-play-info", referer, map[string]any{
			"item_id": webItemID, "force_refresh": force,
		})
		if err != nil {
			lastErr = err
			continue
		}
		if media, ok := hongguoWebFallbackMedia(result); ok {
			d.recordHongguoWebResolved(media, "fallback", started)
			return media, nil
		}
		lastErr = hongguoPlaybackClassify(errHongguoPlaybackWebUnavailable, "红果网页公开播放接口未返回可用地址")
	}
	if lastErr == nil {
		lastErr = hongguoPlaybackClassify(errHongguoPlaybackWebUnavailable, "红果网页公开播放接口暂不可用")
	}
	d.recordDiagnostic(diagnosticEvent{Event: "hongguo.playback.web_failed", Level: "warning", Source: sourceHongguo, Message: "class=" + hongguoPlaybackFailureClass(lastErr)})
	return providerMedia{}, lastErr
}

func hongguoWebLegacyMedia(result map[string]any) (providerMedia, bool) {
	legacy := nestedMap(result, "legacy_play_info")
	address := hongguoCleanPlaybackURL(mapString(legacy, "main_url"))
	if address == "" || !hongguoAllowedMediaURL(address) {
		return providerMedia{}, false
	}
	duration, _ := strconv.ParseFloat(mapString(legacy, "duration"), 64)
	return providerMedia{
		URL:         address,
		Referer:     hongguoBaseURL + "/",
		Duration:    time.Duration(duration * float64(time.Second)),
		Quality:     hongguoWebQuality(legacy),
		credentials: &providerMediaCredentials{userAgent: hongguoWebPlayerUA},
	}, true
}

func hongguoWebFallbackMedia(result map[string]any) (providerMedia, bool) {
	address := hongguoCleanPlaybackURL(mapString(result, "main_url"))
	if address == "" || !hongguoAllowedMediaURL(address) {
		return providerMedia{}, false
	}
	if expire, _ := strconv.ParseInt(mapString(result, "url_expire"), 10, 64); expire > 0 && expire <= time.Now().Unix() {
		return providerMedia{}, false
	}
	return providerMedia{
		URL:         address,
		Referer:     hongguoBaseURL + "/",
		credentials: &providerMediaCredentials{userAgent: hongguoWebPlayerUA},
	}, true
}

func hongguoWebQuality(values map[string]any) int {
	width, _ := strconv.Atoi(mapString(values, "width", "vwidth"))
	height, _ := strconv.Atoi(mapString(values, "height", "vheight"))
	if width > 0 && height > 0 {
		return min(width, height)
	}
	if height > 0 {
		return height
	}
	if width > 0 {
		return width
	}
	return 0
}

func (d *Downloader) recordHongguoWebResolved(media providerMedia, format string, started time.Time) {
	host := ""
	if parsed, err := url.Parse(media.URL); err == nil {
		host = parsed.Hostname()
	}
	d.recordDiagnostic(diagnosticEvent{
		Event: "hongguo.playback.web_resolved", Level: "info", Source: sourceHongguo,
		Host: host, Quality: media.Quality,
		Message: "format=" + format + " elapsed=" + time.Since(started).Round(time.Millisecond).String(),
	})
}

func (d *Downloader) postHongguoWebJSON(ctx context.Context, path, referer string, payload any) (map[string]any, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, hongguoBaseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", hongguoWebPlayerUA)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", hongguoBaseURL)
	request.Header.Set("Referer", referer)
	response, err := d.doPreparedCatalogRequest(request, hongguoWebPostTimeout, nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	content, err := io.ReadAll(io.LimitReader(response.Body, providerMaxBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(content) > providerMaxBodyBytes {
		return nil, errors.New("红果网页播放接口响应过大")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, d.catalogResponseError(request, response, content)
	}
	var result map[string]any
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()
	if decoder.Decode(&result) != nil || len(result) == 0 {
		return nil, errors.New("红果网页播放接口返回格式异常")
	}
	if code := mapString(nestedMap(result, "base_resp"), "StatusCode"); code != "" && code != "0" {
		return nil, hongguoPlaybackClassify(errHongguoPlaybackWebUnavailable, fmt.Sprintf("红果网页播放接口暂不可用（%s）", truncate(code, 20)))
	}
	return result, nil
}
