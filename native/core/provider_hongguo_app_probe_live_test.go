// SPDX-License-Identifier: GPL-3.0-only
package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

type hongguoProbeTransport struct {
	base   http.RoundTripper
	status int
}

func (transport *hongguoProbeTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := transport.base.RoundTrip(request)
	if response != nil {
		transport.status = response.StatusCode
	}
	return response, err
}

type hongguoProbeCase struct {
	name        string
	versionName string
	versionCode string
	userAgent   string
	mode        string // unsigned, pure, legacy
	endpoint    string // multi, single, preload
	tokenMode   string // x_tt, x_tt_type, x_ss, x_device, query_device, query_token, bearer, auth
	identity    hongguoPlaybackIdentity
}

// 诊断用：在真实网络上对比红果 App 播放接口的版本/签名组合。
// CHECK_LIVE_HONGGUO=1 go test ./core -run TestHongguoAppPlaybackProbeLive -v
func TestHongguoAppPlaybackProbeLive(t *testing.T) {
	if os.Getenv("CHECK_LIVE_HONGGUO") == "" {
		t.Skip("set CHECK_LIVE_HONGGUO=1 to probe live Hongguo playback variants")
	}
	engine, err := newNativeEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(engine.downloads.close)
	d := engine.downloader
	ctx := context.Background()
	seriesID := os.Getenv("CHECK_LIVE_HONGGUO_SERIES")
	if seriesID == "" {
		seriesID = "7671966197985856536"
	}
	entry, err := d.hongguoAppDetail(ctx, seriesID)
	if err != nil || len(entry.Chapters) == 0 {
		t.Fatalf("detail: %v", err)
	}
	videoID := strings.TrimPrefix(entry.Chapters[0].VideoURL, "hongguo-cenc://")
	if !hongguoNumericID.MatchString(videoID) {
		t.Fatalf("unexpected video id")
	}
	anonymous, err := d.hongguoPlaybackDevice(ctx)
	if err != nil {
		t.Logf("anonymous playback registration failed: %v", err)
	}
	client := d.hongguoClient()
	client.mu.Lock()
	catalogIdentity := hongguoPlaybackIdentity{deviceID: client.state.DeviceID, installID: client.state.InstallID, cdid: newHongguoDeviceID()}
	client.mu.Unlock()

	cases := []hongguoProbeCase{
		{name: "unsigned_current", versionName: "7.1.3.32", versionCode: "71332", userAgent: hongguoRegisteredMediaUA, mode: "unsigned", endpoint: "multi", identity: anonymous},
		{name: "pure_71332", versionName: "7.1.3.32", versionCode: "71332", userAgent: hongguoVersionUA("71332"), mode: "pure", endpoint: "multi", identity: anonymous},
		{name: "pure_73532", versionName: "7.3.5.32", versionCode: "73532", userAgent: hongguoVersionUA("73532"), mode: "pure", endpoint: "multi", identity: anonymous},
		{name: "pure_73932", versionName: "7.3.9.32", versionCode: "73932", userAgent: hongguoVersionUA("73932"), mode: "pure", endpoint: "multi", identity: anonymous},
		{name: "legacy_71332", versionName: "7.1.3.32", versionCode: "71332", userAgent: hongguoVersionUA("71332"), mode: "legacy", endpoint: "multi", identity: anonymous},
		{name: "legacy_73532", versionName: "7.3.5.32", versionCode: "73532", userAgent: hongguoVersionUA("73532"), mode: "legacy", endpoint: "multi", identity: anonymous},
		{name: "legacy_73932", versionName: "7.3.9.32", versionCode: "73932", userAgent: hongguoVersionUA("73932"), mode: "legacy", endpoint: "multi", identity: anonymous},
		{name: "single_73532", versionName: "7.3.5.32", versionCode: "73532", userAgent: hongguoVersionUA("73532"), mode: "legacy", endpoint: "single", identity: anonymous},
		{name: "single_73932", versionName: "7.3.9.32", versionCode: "73932", userAgent: hongguoVersionUA("73932"), mode: "legacy", endpoint: "single", identity: anonymous},
		{name: "preload_73532", versionName: "7.3.5.32", versionCode: "73532", userAgent: hongguoVersionUA("73532"), mode: "legacy", endpoint: "preload", identity: anonymous},
		{name: "preload_73932", versionName: "7.3.9.32", versionCode: "73932", userAgent: hongguoVersionUA("73932"), mode: "legacy", endpoint: "preload", identity: anonymous},
		{name: "catalog_pure_73932", versionName: "7.3.9.32", versionCode: "73932", userAgent: hongguoVersionUA("73932"), mode: "pure", endpoint: "multi", identity: catalogIdentity},
		{name: "combined_73932", versionName: "7.3.9.32", versionCode: "73932", userAgent: hongguoVersionUA("73932"), mode: "combined", endpoint: "multi", identity: anonymous},
		{name: "combined_73532", versionName: "7.3.5.32", versionCode: "73532", userAgent: hongguoVersionUA("73532"), mode: "combined", endpoint: "multi", identity: anonymous},
		{name: "catalog_combined_73932", versionName: "7.3.9.32", versionCode: "73932", userAgent: hongguoVersionUA("73932"), mode: "combined", endpoint: "multi", identity: catalogIdentity},
	}
	catalogCase := cases[len(cases)-1]
	if anonymous.deviceID == "" {
		cases = []hongguoProbeCase{catalogCase}
	} else {
		for _, tokenMode := range []struct {
			name string
			mode string
		}{
			{"x_tt", "x_tt"},
			{"x_tt_type", "x_tt_type"},
			{"x_ss", "x_ss"},
			{"x_device", "x_device"},
			{"query_device", "query_device"},
			{"query_token", "query_token"},
			{"bearer", "bearer"},
			{"auth", "auth"},
		} {
			cases = append(cases, hongguoProbeCase{
				name: "token_" + tokenMode.name, versionName: "7.3.9.32", versionCode: "73932",
				userAgent: hongguoVersionUA("73932"), mode: "pure", endpoint: "multi",
				tokenMode: tokenMode.mode, identity: anonymous,
			})
		}
	}

	transport := &hongguoProbeTransport{base: d.client.Transport}
	if transport.base == nil {
		transport.base = http.DefaultTransport
	}
	d.client.Transport = transport
	t.Cleanup(func() { d.client.Transport = transport.base })

	for _, item := range cases {
		if err := ctx.Err(); err != nil {
			t.Fatal(err)
		}
		if d.limiter != nil {
			d.limiter.clearHongguoBackoffs()
		}
		transport.status = 0
		ok, class, detail := d.runHongguoProbeCase(ctx, videoID, item)
		t.Logf("PROBE|name=%s|http=%d|ok=%v|class=%s|detail=%s", item.name, transport.status, ok, class, detail)
		time.Sleep(300 * time.Millisecond)
	}
}

func hongguoVersionUA(code string) string {
	return fmt.Sprintf("com.phoenix.read/%s (Linux; U; Android 16; zh_CN; 25053RT47C; Build/BP2A.250605.031.A3; Cronet/TTNetVersion:04657795 2026-01-23 QuicVersion:c67e9834 2025-09-08)", code)
}

func (d *Downloader) runHongguoProbeCase(ctx context.Context, videoID string, item hongguoProbeCase) (bool, string, string) {
	body, err := json.Marshal(hongguoProbePayload(item.endpoint, videoID))
	if err != nil {
		return false, "payload", err.Error()
	}
	endpoint := hongguoSignedMediaURL
	if item.endpoint == "single" {
		endpoint = hongguoAppBaseURL + "/novel/player/video_model/v1/"
	} else if item.endpoint == "preload" {
		endpoint = hongguoAppBaseURL + "/novel/player/multi_video_model/preload/v1"
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(string(body)))
	if err != nil {
		return false, "request", err.Error()
	}
	request.Header.Set("User-Agent", item.userAgent)
	request.Header.Set("Accept", "application/json; charset=utf-8,application/x-protobuf")
	request.Header.Set("Content-Type", "application/json; charset=UTF-8")
	token := item.identity.token
	switch item.tokenMode {
	case "x_tt":
		request.Header.Set("X-Tt-Token", token)
	case "x_tt_type":
		request.Header.Set("X-Tt-Token", token)
		request.Header.Set("X-Tt-Token-Type", "1")
	case "x_ss":
		request.Header.Set("X-SS-Token", token)
	case "x_device":
		request.Header.Set("X-Device-Token", token)
	case "bearer":
		request.Header.Set("X-Tt-Token", "Bearer "+token)
	case "auth":
		request.Header.Set("Authorization", "Bearer "+token)
	}
	request.Header.Set("X-XS-From-Web", "0")
	request.Header.Set("X-Tt-Request-Tag", "t=0;n=0")
	request.Header.Set("Sdk-Version", "2")
	request.Header.Set("Passport-Sdk-Version", "50561")
	request.Header.Set("X-Vc-Bdturing-Sdk-Version", "3.7.2.cn")
	request.Header.Set("X-Tt-Dt", "")
	prepare := func(prepared *http.Request) error {
		now := time.Now()
		ticket := now.UnixMilli()
		if item.endpoint == "multi" {
			query := hongguoProbeQuery(item.identity, item.versionName, item.versionCode, ticket)
			switch item.tokenMode {
			case "query_device":
				query += "&device_token=" + url.QueryEscape(token)
			case "query_token":
				query += "&token=" + url.QueryEscape(token)
			}
			if item.mode == "unsigned" {
				values, err := url.ParseQuery(query)
				if err != nil {
					return err
				}
				values.Del("ts")
				prepared.URL.RawQuery = values.Encode()
				return nil
			}
			prepared.URL.RawQuery = query
			if item.mode == "pure" || item.mode == "combined" {
				prepared.Header.Set("X-SS-Req-Ticket", fmt.Sprint(ticket))
				prepared.Header.Set("X-SS-STUB", hgMd5HexUpper(body))
				for name, value := range hongguoPureSign(prepared.URL.String(), body, uint32(now.Unix())) {
					prepared.Header.Set(name, value)
				}
			}
			if item.mode == "legacy" || item.mode == "combined" {
				signHongguoPlayerRequest(prepared, body, now)
			}
			return nil
		}
		query := hongguoAppQuery(item.identity.deviceID, item.identity.installID)
		query.Set("_rticket", fmt.Sprint(ticket))
		prepared.URL.RawQuery = query.Encode()
		if item.mode == "legacy" {
			signHongguoPlayerRequest(prepared, body, now)
		}
		return nil
	}
	result, err := d.hongguoPlaybackJSON(request, prepare)
	if err != nil {
		return false, hongguoPlaybackFailureClass(err), publicError(err).Error()
	}
	if item.endpoint == "multi" {
		entry := nestedMap(nestedMap(result, "data"), videoID)
		if len(entry) == 0 {
			return false, "missing_episode", "data has no target"
		}
		model, err := hongguoVideoModel(entry)
		if err != nil {
			return false, hongguoPlaybackFailureClass(err), publicError(err).Error()
		}
		media, err := selectHongguoAppMedia(model)
		if err != nil {
			return false, hongguoPlaybackFailureClass(err), publicError(err).Error()
		}
		return true, "ok", fmt.Sprintf("quality=%d variants=%d", media.Quality, len(media.Variants))
	}
	if item.endpoint == "single" {
		model, err := hongguoVideoModel(nestedMap(result, "data"))
		if err != nil {
			return false, hongguoPlaybackFailureClass(err), publicError(err).Error()
		}
		media, err := selectHongguoAppMedia(model)
		if err != nil {
			return false, hongguoPlaybackFailureClass(err), publicError(err).Error()
		}
		return true, "ok", fmt.Sprintf("quality=%d variants=%d", media.Quality, len(media.Variants))
	}
	entry := nestedMap(nestedMap(result, "data"), videoID)
	model, err := hongguoVideoModel(entry)
	if err != nil {
		return false, hongguoPlaybackFailureClass(err), publicError(err).Error()
	}
	media, err := selectHongguoAppMedia(model)
	if err != nil {
		return false, hongguoPlaybackFailureClass(err), publicError(err).Error()
	}
	return true, "ok", fmt.Sprintf("quality=%d variants=%d", media.Quality, len(media.Variants))
}

func hongguoProbePayload(endpoint, videoID string) map[string]any {
	if endpoint == "single" {
		return map[string]any{
			"video_id": videoID, "content_type": 1,
			"biz_param": map[string]any{"need_all_video_definition": true, "video_platform": 3},
		}
	}
	if endpoint == "preload" {
		return map[string]any{
			"biz_param": map[string]any{
				"detail_page_version": 0, "device_level": 3, "disable_digg_stat": false,
				"need_all_video_definition": true, "need_mp4_align": false,
				"use_os_player": false, "use_server_dns": false, "video_platform": 1024,
			},
			"dr_scene": "preload", "mixed_video_id_map": map[string]any{"1004": []string{videoID}},
		}
	}
	return map[string]any{
		"biz_param": map[string]any{
			"detail_page_version": 0, "device_level": 3, "disable_digg_stat": false,
			"need_all_video_definition": true, "need_mp4_align": false,
			"use_os_player": false, "use_server_dns": false, "video_platform": 1024,
		},
		"mixed_video_id_map": map[string]any{"1004": []string{videoID}},
	}
}

func hongguoProbeQuery(identity hongguoPlaybackIdentity, versionName, versionCode string, ticket int64) string {
	query := hongguoSignedMediaQuery(identity.deviceID, identity.installID, ticket/1000, ticket)
	replacements := [][2]string{
		{"version_code=71332", "version_code=" + versionCode},
		{"version_name=7.1.3.32", "version_name=" + url.QueryEscape(versionName)},
		{"manifest_version_code=71332", "manifest_version_code=" + versionCode},
		{"update_version_code=71332", "update_version_code=" + versionCode},
		{"pv_player=71332", "pv_player=" + versionCode},
	}
	for _, replacement := range replacements {
		query = strings.ReplaceAll(query, replacement[0], replacement[1])
	}
	return query + "&cdid=" + url.QueryEscape(identity.cdid)
}
