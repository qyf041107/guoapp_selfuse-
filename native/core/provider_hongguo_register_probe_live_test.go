// SPDX-License-Identifier: GPL-3.0-only
package core

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// 诊断注册响应里是否有播放接口需要的设备令牌。
// CHECK_LIVE_HONGGUO=1 go test ./core -run TestHongguoRegisterResponseProbeLive -v
func TestHongguoRegisterResponseProbeLive(t *testing.T) {
	if os.Getenv("CHECK_LIVE_HONGGUO") == "" {
		t.Skip("set CHECK_LIVE_HONGGUO=1 to inspect the live device register response")
	}
	engine, err := newNativeEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(engine.downloads.close)
	d := engine.downloader
	cdid, _ := newHongguoPlaybackUUID()
	clientUDID, _ := newHongguoPlaybackUUID()
	requestID, _ := newHongguoPlaybackUUID()
	openUDID := randomHex(8)
	now := time.Now().UnixMilli()
	header := map[string]any{
		"display_name": "红果免费短剧", "update_version_code": 73932, "manifest_version_code": 73932,
		"app_version_minor": "7.3.9.32", "aid": 8662, "channel": "update_64", "package": "com.phoenix.read",
		"app_version": "7.3.9.32", "version_code": 73932, "sdk_version": "3.7.0-rc.34-fanqie-xiaoshuo",
		"sdk_target_version": 29, "git_hash": "3a88f4e", "os": "Android", "os_version": "16", "os_api": 36,
		"device_model": "25053RT47C", "device_brand": "Redmi", "device_manufacturer": "Redmi",
		"cpu_abi": "arm64-v8a", "release_build": "b5e187f", "density_dpi": 520, "display_density": "mdpi",
		"resolution": "1280x2772", "language": "zh", "timezone": 8, "access": "wifi", "not_request_sender": 0,
		"carrier": "CHINA MOBILE", "mcc_mnc": "46000", "rom": "eng.root.20231116.160340",
		"rom_version": "W528JS release-keys", "cdid": cdid,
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
	request.Header.Set("User-Agent", "com.phoenix.read/72232 (Linux; U; Android 16; zh_CN; 25053RT47C; Build/BP2A.250605.031.A3)")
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
		t.Fatalf("register: %v", err)
	}
	keys := make([]string, 0, len(result))
	for key := range result {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		value := result[key]
		kind := "other"
		switch typed := value.(type) {
		case string:
			kind = "string(len=" + strconv.Itoa(len(typed)) + ")"
		case json.Number:
			kind = "number"
		case bool:
			kind = "bool"
		case map[string]any:
			nested := make([]string, 0, len(typed))
			for nestedKey := range typed {
				nested = append(nested, nestedKey)
			}
			sort.Strings(nested)
			kind = "map(" + strings.Join(nested, ",") + ")"
		case []any:
			kind = "list"
		}
		t.Logf("REG|%s|%s", key, kind)
	}
}
