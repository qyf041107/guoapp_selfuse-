// SPDX-License-Identifier: GPL-3.0-only
package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

type hongguoProbeDevice struct {
	model, brand, manufacturer, resolution, dpi, osVersion, osAPI, rom, romVersion string
}

func registerHongguoProbeDevice(t *testing.T, d *Downloader, device hongguoProbeDevice) (hongguoPlaybackIdentity, map[string]any) {
	t.Helper()
	cdid, _ := newHongguoPlaybackUUID()
	clientUDID, _ := newHongguoPlaybackUUID()
	requestID, _ := newHongguoPlaybackUUID()
	openUDID := randomHex(8)
	now := time.Now().UnixMilli()
	header := map[string]any{
		"display_name": "红果免费短剧", "update_version_code": 73932, "manifest_version_code": 73932,
		"app_version_minor": "7.3.9.32", "aid": 8662, "channel": "update_64", "package": "com.phoenix.read",
		"app_version": "7.3.9.32", "version_code": 73932, "sdk_version": "3.7.0-rc.34-fanqie-xiaoshuo",
		"sdk_target_version": 29, "git_hash": "3a88f4e", "os": "Android", "os_version": device.osVersion, "os_api": intValueOf(device.osAPI),
		"device_model": device.model, "device_brand": device.brand, "device_manufacturer": device.manufacturer,
		"cpu_abi": "arm64-v8a", "release_build": "b5e187f", "density_dpi": intValueOf(device.dpi), "display_density": "xxhdpi",
		"resolution": device.resolution, "language": "zh", "timezone": 8, "access": "wifi", "not_request_sender": 0,
		"carrier": "CHINA MOBILE", "mcc_mnc": "46000", "rom": device.rom,
		"rom_version": device.romVersion, "cdid": cdid,
		"sig_hash": "56a962410c494bbaf0b58dba20cae56f", "openudid": openUDID,
		"clientudid": clientUDID, "ipv6_list": []string{}, "region": "CN", "tz_name": "Asia/Shanghai",
		"tz_offset": 28800, "sim_region": "cn", "sim_serial_number": []string{}, "oaid_may_support": false,
		"req_id": requestID, "device_platform": "android",
		"custom":                map[string]any{"account_region_src": "fallback", "account_region": "cn", "host_bit": 64, "dragon_device_type": "phone"},
		"pre_installed_channel": "", "apk_first_install_time": now, "is_system_app": 0, "sdk_flavor": "china", "guest_mode": 0,
	}
	payload, err := json.Marshal(map[string]any{"magic_tag": "ss_app_log", "header": header, "_gen_time": now})
	if err != nil {
		t.Fatal(err)
	}
	body, err := hongguoEncryptDeviceRegistration(payload)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequestWithContext(context.Background(), http.MethodPost, hongguoPlaybackRegisterURL, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("User-Agent", fmt.Sprintf("com.phoenix.read/72232 (Linux; U; Android %s; zh_CN; %s; Build/BP2A.250605.031.A3)", device.osVersion, device.model))
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/octet-stream;tt-data=a")
	request.Header.Set("Log-Encode-Type", "gzip")
	request.Header.Set("X-SS-DP", "8662")
	request.Header.Set("X-SS-Req-Ticket", strconv.FormatInt(now, 10))
	request.Header.Set("X-Vc-Bdturing-Sdk-Version", "4.0.3.cn")
	request.Header.Set("Lc", "101")
	request.Header.Set("Sdk-Version", "2")
	request.Header.Set("Passport-Sdk-Version", "5051452")
	request.Header.Set("X-Neptune", "-8|50:51:59:30:40:47:49:39")
	request.Header.Set("X-SS-STUB", hgMd5HexUpper(body))
	result, err := d.hongguoPlaybackJSON(request, nil)
	if err != nil {
		t.Fatalf("register %s: %v", device.model, err)
	}
	deviceID, installID := hongguoRegisteredID(result, "device_id"), hongguoRegisteredID(result, "install_id")
	if deviceID == "" || installID == "" {
		t.Fatalf("register %s returned no device id", device.model)
	}
	return hongguoPlaybackIdentity{deviceID: deviceID, installID: installID, cdid: cdid, token: mapString(result, "device_token")}, result
}

func intValueOf(value string) int {
	number, _ := strconv.Atoi(value)
	return number
}

// 诊断：换一套设备指纹（真实机型）注册并请求播放接口。
// CHECK_LIVE_HONGGUO=1 go test ./core -run TestHongguoFingerprintPlaybackProbeLive -v
func TestHongguoFingerprintPlaybackProbeLive(t *testing.T) {
	if os.Getenv("CHECK_LIVE_HONGGUO") == "" {
		t.Skip("set CHECK_LIVE_HONGGUO=1 to probe fingerprint variants")
	}
	engine, err := newNativeEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(engine.downloads.close)
	d := engine.downloader
	ctx := context.Background()
	seriesID := "7671966197985856536"
	entry, err := d.hongguoAppDetail(ctx, seriesID)
	if err != nil || len(entry.Chapters) == 0 {
		t.Fatalf("detail: %v", err)
	}
	videos := []struct {
		episode int
		id      string
	}{
		{1, strings.TrimPrefix(entry.Chapters[0].VideoURL, "hongguo-cenc://")},
		{4, strings.TrimPrefix(entry.Chapters[3].VideoURL, "hongguo-cenc://")},
	}
	devices := []hongguoProbeDevice{
		{model: "25053RT47C", brand: "Redmi", manufacturer: "Redmi", resolution: "1280x2772", dpi: "520", osVersion: "16", osAPI: "36", rom: "eng.root.20231116.160340", romVersion: "W528JS release-keys"},
		{model: "2407FRK8EC", brand: "Redmi", manufacturer: "Xiaomi", resolution: "1220x2712", dpi: "480", osVersion: "16", osAPI: "36", rom: "OS2.0.4.0.VOBCNXM", romVersion: "BP2A.250605.031.A3"},
	}
	for _, device := range devices {
		identity, result := registerHongguoProbeDevice(t, d, device)
		t.Logf("FP|device=%s|reg_ok=%v|token=%v|device_keys=%d", device.model, identity.deviceID != "", identity.token != "", len(result))
		for _, video := range videos {
			for _, mode := range []string{"unsigned", "pure"} {
				if d.limiter != nil {
					d.limiter.clearHongguoBackoffs()
				}
				ok, class, detail := runHongguoFingerprintProbe(d, ctx, video.id, identity, device, mode)
				t.Logf("FP|device=%s|mode=%s|ep=%d|ok=%v|class=%s|%s", device.model, mode, video.episode, ok, class, detail)
			}
		}
	}
}

func runHongguoFingerprintProbe(d *Downloader, ctx context.Context, videoID string, identity hongguoPlaybackIdentity, device hongguoProbeDevice, mode string) (bool, string, string) {
	body, _ := json.Marshal(hongguoProbePayload("multi", videoID))
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, hongguoSignedMediaURL, bytes.NewReader(body))
	if err != nil {
		return false, "request", err.Error()
	}
	request.Header.Set("User-Agent", fmt.Sprintf("com.phoenix.read/73932 (Linux; U; Android %s; zh_CN; %s; Build/BP2A.250605.031.A3)", device.osVersion, device.model))
	request.Header.Set("Accept", "application/json; charset=utf-8,application/x-protobuf")
	request.Header.Set("Content-Type", "application/json; charset=UTF-8")
	request.Header.Set("X-XS-From-Web", "0")
	request.Header.Set("X-Tt-Request-Tag", "t=0;n=0")
	request.Header.Set("Sdk-Version", "2")
	request.Header.Set("Passport-Sdk-Version", "50561")
	request.Header.Set("X-Vc-Bdturing-Sdk-Version", "3.7.2.cn")
	request.Header.Set("X-Tt-Dt", "")
	if identity.token != "" {
		request.Header.Set("X-Tt-Token", identity.token)
	}
	prepare := func(prepared *http.Request) error {
		now := time.Now()
		query := hongguoFingerprintQuery(identity, device, now.Unix(), now.UnixMilli())
		if mode == "unsigned" {
			values, err := url.ParseQuery(query)
			if err != nil {
				return err
			}
			values.Del("ts")
			prepared.URL.RawQuery = values.Encode()
			return nil
		}
		prepared.URL.RawQuery = query
		prepared.Header.Set("X-SS-Req-Ticket", strconv.FormatInt(now.UnixMilli(), 10))
		prepared.Header.Set("X-SS-STUB", hgMd5HexUpper(body))
		for name, value := range hongguoPureSign(prepared.URL.String(), body, uint32(now.Unix())) {
			prepared.Header.Set(name, value)
		}
		return nil
	}
	result, err := d.hongguoPlaybackJSON(request, prepare)
	if err != nil {
		return false, hongguoPlaybackFailureClass(err), publicError(err).Error()
	}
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
	return true, "ok", fmt.Sprintf("quality=%d", media.Quality)
}

func hongguoFingerprintQuery(identity hongguoPlaybackIdentity, device hongguoProbeDevice, timestamp, ticket int64) string {
	query := hongguoSignedMediaQuery(identity.deviceID, identity.installID, timestamp, ticket)
	query = strings.ReplaceAll(query, "version_code=71332", "version_code=73932")
	query = strings.ReplaceAll(query, "version_name=7.1.3.32", "version_name=7.3.9.32")
	query = strings.ReplaceAll(query, "manifest_version_code=71332", "manifest_version_code=73932")
	query = strings.ReplaceAll(query, "update_version_code=71332", "update_version_code=73932")
	query = strings.ReplaceAll(query, "pv_player=71332", "pv_player=73932")
	query = strings.ReplaceAll(query, "device_type=25053RT47C", "device_type="+device.model)
	query = strings.ReplaceAll(query, "device_brand=Redmi", "device_brand="+device.brand)
	query = strings.ReplaceAll(query, "resolution=1280*2772", "resolution="+device.resolution)
	query = strings.ReplaceAll(query, "dpi=520", "dpi="+device.dpi)
	return query + "&cdid=" + url.QueryEscape(identity.cdid)
}
