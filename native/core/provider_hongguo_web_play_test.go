// SPDX-License-Identifier: GPL-3.0-only
package core

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestHongguoWebMediaUnavailableResponses(t *testing.T) {
	for _, body := range []map[string]any{
		{},
		{"error": "protected_playback_unavailable"},
		{"main_url": "https://evil.example/video.mp4"},
		{"main_url": "http://v26-hgweb.qznovelvod.com/video.mp4"},
	} {
		if _, ok := hongguoWebLegacyMedia(body); ok {
			t.Fatalf("legacy media accepted invalid response: %#v", body)
		}
		if _, ok := hongguoWebFallbackMedia(body); ok {
			t.Fatalf("fallback media accepted invalid response: %#v", body)
		}
	}
}

func TestHongguoWebMediaAcceptsLegacyAndFallback(t *testing.T) {
	legacy, ok := hongguoWebLegacyMedia(map[string]any{
		"legacy_play_info": map[string]any{
			"main_url": "https://v26-hgweb.qznovelvod.com/a.mp4", "width": "720", "height": "1280", "duration": "105.5",
		},
	})
	if !ok || legacy.Quality != 720 || legacy.Referer != hongguoBaseURL+"/" {
		t.Fatalf("unexpected legacy media: %#v ok=%v", legacy, ok)
	}
	fallback, ok := hongguoWebFallbackMedia(map[string]any{
		"main_url": "https://v3-hgweb.qznovelvod.com/b.mp4", "url_expire": "9999999999",
	})
	if !ok || fallback.URL == "" || fallback.Referer != hongguoBaseURL+"/" {
		t.Fatalf("unexpected fallback media: %#v ok=%v", fallback, ok)
	}
}

// 需要真实网络的冒烟测试：CHECK_LIVE_HONGGUO=1 go test ./core -run HongguoWebPlayLive -v
func TestHongguoResolveMediaLive(t *testing.T) {
	if os.Getenv("CHECK_LIVE_HONGGUO") == "" {
		t.Skip("set CHECK_LIVE_HONGGUO=1 to run live Hongguo resolve test")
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
	entry, err := engine.downloader.hongguoAppDetail(context.Background(), seriesID)
	if err != nil || len(entry.Chapters) == 0 {
		t.Fatalf("detail: %v", err)
	}
	chapter := entry.Chapters[0]
	episode := 1
	if len(entry.Chapters) >= 4 {
		chapter, episode = entry.Chapters[3], 4
	}
	media, err := engine.downloader.resolveHongguoMedia(context.Background(), Task{DramaID: providerDramaID(sourceHongguo, seriesID), Chapter: chapter, Index: episode})
	if err != nil {
		t.Fatalf("resolve media: %v", err)
	}
	if !hongguoAllowedMediaURL(media.URL) {
		t.Fatalf("unexpected media host")
	}
	plan, err := engine.nativeOpenPlayback(context.Background(), nativePlaybackChoices(media, 0))
	if err != nil {
		t.Fatalf("open playback: %v", err)
	}
	t.Cleanup(func() {
		engine.mu.Lock()
		stream := engine.stream
		engine.mu.Unlock()
		if stream != nil {
			_ = stream.server.Close()
		}
	})
	request, err := http.NewRequest(http.MethodGet, plan.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Range", "bytes=0-1023")
	response, err := (&http.Client{Timeout: 20 * time.Second}).Do(request)
	if err != nil {
		t.Fatalf("local proxy request: %v", err)
	}
	defer response.Body.Close()
	head, _ := io.ReadAll(io.LimitReader(response.Body, 64))
	if response.StatusCode != http.StatusPartialContent && response.StatusCode != http.StatusOK {
		t.Fatalf("unexpected local proxy status %d", response.StatusCode)
	}
	if !strings.Contains(strings.ToLower(string(head)), "ftyp") {
		t.Fatalf("unexpected local media header: %q", head)
	}
}

func TestHongguoWebPlayLive(t *testing.T) {
	if os.Getenv("CHECK_LIVE_HONGGUO") == "" {
		t.Skip("set CHECK_LIVE_HONGGUO=1 to run live Hongguo web playback test")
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
	for _, episode := range []int{1, 2, 3, 4, 5} {
		media, err := engine.downloader.resolveHongguoWebPlayInfo(context.Background(), seriesID, episode, "")
		if err != nil {
			t.Fatalf("episode %d resolve web playback: %v", episode, err)
		}
		if !hongguoAllowedMediaURL(media.URL) {
			t.Fatalf("episode %d media URL host is not allowed: %s", episode, media.URL)
		}
		request, err := http.NewRequest(http.MethodGet, media.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Range", "bytes=0-1023")
		request.Header.Set("User-Agent", hongguoWebPlayerUA)
		request.Header.Set("Referer", media.Referer)
		response, err := engine.downloader.client.Do(request)
		if err != nil {
			t.Fatalf("episode %d range request: %v", episode, err)
		}
		head, _ := io.ReadAll(io.LimitReader(response.Body, 64))
		response.Body.Close()
		if response.StatusCode != http.StatusPartialContent && response.StatusCode != http.StatusOK {
			t.Fatalf("episode %d unexpected media status %d", episode, response.StatusCode)
		}
		if !strings.HasPrefix(string(head), "\x00\x00\x00") && !strings.Contains(strings.ToLower(string(head)), "ftyp") {
			t.Fatalf("episode %d unexpected media header: %q", episode, head)
		}
		t.Logf("episode %d ok quality=%d", episode, media.Quality)
	}
}
