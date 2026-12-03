// SPDX-License-Identifier: GPL-3.0-only
package core

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"testing"
)

// 诊断用：确认 App 详情响应的 video_list 是否带网页 item id（v1_）。
// CHECK_LIVE_HONGGUO=1 go test ./core -run TestHongguoAppDetailKeysLive -v
func TestHongguoAppDetailKeysLive(t *testing.T) {
	if os.Getenv("CHECK_LIVE_HONGGUO") == "" {
		t.Skip("set CHECK_LIVE_HONGGUO=1 to inspect live Hongguo detail keys")
	}
	engine, err := newNativeEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(engine.downloads.close)
	seriesID := os.Getenv("CHECK_LIVE_HONGGUO_SERIES")
	if seriesID == "" {
		seriesID = "7671966197985856536"
	}
	result, err := engine.downloader.hongguoAppRequest(context.Background(), http.MethodPost, "/novel/player/video_detail/v1/", nil, map[string]any{"series_id": seriesID})
	if err != nil {
		t.Fatalf("detail request: %v", err)
	}
	detail := nestedMap(result, "data", "video_data")
	rows := anyList(detail["video_list"])
	t.Logf("detail keys=%v rows=%d", mapKeys(detail), len(rows))
	for _, name := range []string{"download_config", "pay_info", "secondary_infos", "video_tag_info", "share_info"} {
		value, found := detail[name]
		if !found {
			continue
		}
		switch typed := value.(type) {
		case map[string]any:
			t.Logf("%s keys=%v", name, mapKeys(typed))
			for _, key := range mapKeys(typed) {
				logProbeValue(t, name+"."+key, typed[key])
			}
		case []any:
			t.Logf("%s list len=%d", name, len(typed))
			for index, item := range typed {
				if index >= 2 {
					break
				}
				logProbeValue(t, fmt.Sprintf("%s[%d]", name, index), item)
			}
		default:
			logProbeValue(t, name, value)
		}
	}
	for index, row := range rows {
		item, _ := row.(map[string]any)
		if index >= 3 {
			break
		}
		keys := mapKeys(item)
		t.Logf("row%d keys=%v", index, keys)
		for _, key := range keys {
			text := mapString(item, key)
			if text == "" {
				continue
			}
			kind := "other"
			switch {
			case strings.HasPrefix(text, "v1_"):
				kind = "v1"
			case hongguoNumericID.MatchString(text):
				kind = "numeric"
			}
			if kind != "other" {
				t.Logf("row%d %s=%s(len=%d)", index, key, kind, len(text))
			}
		}
	}
}

func logProbeValue(t *testing.T, path string, value any) {
	t.Helper()
	switch typed := value.(type) {
	case map[string]any:
		t.Logf("%s keys=%v", path, mapKeys(typed))
	case []any:
		t.Logf("%s list len=%d", path, len(typed))
		for index, item := range typed {
			if index >= 2 {
				break
			}
			logProbeValue(t, fmt.Sprintf("%s[%d]", path, index), item)
		}
	case string:
		kind := "string"
		switch {
		case strings.HasPrefix(typed, "v1_"):
			kind = "v1"
		case hongguoNumericID.MatchString(typed):
			kind = "numeric"
		case strings.HasPrefix(typed, "http"):
			kind = "url"
		}
		t.Logf("%s=%s(len=%d)", path, kind, len(typed))
	default:
		t.Logf("%s=%T", path, value)
	}
}

func mapKeys(values map[string]any) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
