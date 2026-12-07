// SPDX-License-Identifier: GPL-3.0-only
package core

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

type cookieCaptureTransport struct {
	base http.RoundTripper
	jar  http.CookieJar
}

func (transport *cookieCaptureTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := transport.base.RoundTrip(request)
	if response != nil && transport.jar != nil {
		if cookies := response.Cookies(); len(cookies) > 0 {
			transport.jar.SetCookies(request.URL, cookies)
		}
	}
	return response, err
}

// 诊断：设备注册返回的 Set-Cookie 是否被播放接口要求。
// CHECK_LIVE_HONGGUO=1 go test ./core -run TestHongguoCookiePlaybackProbeLive -v
func TestHongguoCookiePlaybackProbeLive(t *testing.T) {
	if os.Getenv("CHECK_LIVE_HONGGUO") == "" {
		t.Skip("set CHECK_LIVE_HONGGUO=1 to probe registration cookies")
	}
	engine, err := newNativeEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(engine.downloads.close)
	d := engine.downloader
	jar, _ := cookiejar.New(nil)
	baseTransport := d.client.Transport
	if baseTransport == nil {
		baseTransport = http.DefaultTransport
	}
	d.client.Transport = &cookieCaptureTransport{base: baseTransport, jar: jar}
	d.client.Jar = jar
	t.Cleanup(func() {
		d.client.Transport = baseTransport
		d.client.Jar = nil
	})

	ctx := context.Background()
	identity, err := d.hongguoPlaybackDevice(ctx)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	registerURL, _ := url.Parse(hongguoPlaybackRegisterURL)
	cookies := jar.Cookies(registerURL)
	t.Logf("cookies for register host: %d", len(cookies))
	for _, cookie := range cookies {
		t.Logf("COOKIE|%s|domain=%s|path=%s", cookie.Name, cookie.Domain, cookie.Path)
	}
	apiURL, _ := url.Parse(hongguoSignedMediaURL)
	t.Logf("cookies for playback host: %d", len(jar.Cookies(apiURL)))
	for _, cookie := range jar.Cookies(apiURL) {
		t.Logf("PLAYBACK_COOKIE|%s", cookie.Name)
	}

	entry, err := d.hongguoAppDetail(ctx, "7671966197985856536")
	if err != nil || len(entry.Chapters) == 0 {
		t.Fatalf("detail: %v", err)
	}
	videoID := strings.TrimPrefix(entry.Chapters[0].VideoURL, "hongguo-cenc://")
	for _, mode := range []string{"unsigned", "pure"} {
		if d.limiter != nil {
			d.limiter.clearHongguoBackoffs()
		}
		ok, class, detail := runHongguoCookieProbe(d, ctx, videoID, identity, mode)
		t.Logf("COOKIE_PROBE|mode=%s|ok=%v|class=%s|detail=%s", mode, ok, class, detail)
	}
}

func runHongguoCookieProbe(d *Downloader, ctx context.Context, videoID string, identity hongguoPlaybackIdentity, mode string) (bool, string, string) {
	body, _ := json.Marshal(hongguoProbePayload("multi", videoID))
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, hongguoSignedMediaURL, bytes.NewReader(body))
	if err != nil {
		return false, "request", err.Error()
	}
	request.Header.Set("User-Agent", hongguoVersionUA("73932"))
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
		ticket := now.UnixMilli()
		query := hongguoProbeQuery(identity, "7.3.9.32", "73932", ticket)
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
		prepared.Header.Set("X-SS-Req-Ticket", strconv.FormatInt(ticket, 10))
		prepared.Header.Set("X-SS-STUB", hgMd5HexUpper(body))
		for name, value := range hongguoPureSign(prepared.URL.String(), body, uint32(now.Unix())) {
			prepared.Header.Set(name, value)
		}
		return nil
	}
	prepareRequest := func(prepared *http.Request) { _ = prepare(prepared) }
	response, err := d.doPreparedCatalogRequest(request, 8*time.Second, prepareRequest)
	if err != nil {
		return false, hongguoPlaybackFailureClass(err), publicError(err).Error()
	}
	content, readErr := io.ReadAll(io.LimitReader(response.Body, providerMaxBodyBytes+1))
	response.Body.Close()
	if readErr != nil {
		return false, "read", readErr.Error()
	}
	if response.StatusCode != http.StatusOK {
		return false, "http", "status=" + strconv.Itoa(response.StatusCode)
	}
	if len(bytes.TrimSpace(content)) == 0 {
		return false, "empty", "bytes=0"
	}
	var result map[string]any
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()
	if decoder.Decode(&result) != nil {
		return false, "malformed", "bytes=" + strconv.Itoa(len(content))
	}
	entry := nestedMap(nestedMap(result, "data"), videoID)
	if len(entry) == 0 {
		return false, "missing_episode", "bytes=" + strconv.Itoa(len(content)) + " code=" + mapString(result, "code", "Code", "status_code")
	}
	model, err := hongguoVideoModel(entry)
	if err != nil {
		return false, hongguoPlaybackFailureClass(err), publicError(err).Error()
	}
	media, err := selectHongguoAppMedia(model)
	if err != nil {
		return false, hongguoPlaybackFailureClass(err), publicError(err).Error()
	}
	return true, "ok", "quality=" + strconv.Itoa(media.Quality)
}
