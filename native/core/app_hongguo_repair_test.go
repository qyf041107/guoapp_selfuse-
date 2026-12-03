// SPDX-License-Identifier: GPL-3.0-only
package core

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestHongguoRepairResetClearsPlaybackState(t *testing.T) {
	engine := sourceFixtureEngine(t, func(request *http.Request) (*http.Response, error) {
		t.Fatalf("reset should not make network requests: %s", request.URL)
		return nil, nil
	})
	client := engine.downloader.hongguoClient()
	done := make(chan struct{})
	close(done)
	client.mu.Lock()
	client.playbackDevice = &hongguoPlaybackDeviceCall{done: done, identity: hongguoPlaybackIdentity{deviceID: "1001", installID: "1002", cdid: "cdid"}}
	client.playbackFailures = 2
	client.playbackRotatedAt = time.Now()
	client.mu.Unlock()
	engine.downloader.limiter.mu.Lock()
	engine.downloader.limiter.backoffs["api5-normal-sinfonlineb.fqnovel.com"] = &requestBackoff{host: "api5-normal-sinfonlineb.fqnovel.com", status: 429}
	engine.downloader.limiter.mu.Unlock()
	stream, err := newNativeStreamServer(engine.downloader)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stream.server.Close() })
	engine.stream = stream
	engine.stream.edgeMu.Lock()
	engine.stream.edgePreferred["tp3.douyinvod.com"] = hongguoEdgeRoute{host: "tp3.douyinvod.com", expires: time.Now().Add(time.Minute)}
	engine.stream.edgeMu.Unlock()
	engine.mu.Lock()
	engine.sourceRecords[sourceHongguo] = nativeSourceRecord{RetryAt: time.Now().Add(time.Minute)}
	engine.mu.Unlock()

	result, err := engine.nativeHongguoRepair(context.Background(), nativeInput{Action: "hongguoRepair", Source: sourceHongguo, Command: "reset"})
	if err != nil {
		t.Fatal(err)
	}
	report, ok := result.(nativeHongguoRepairResult)
	if !ok || !report.OK {
		t.Fatalf("unexpected result %#v", result)
	}
	client.mu.Lock()
	if client.playbackDevice != nil || client.playbackFailures != 0 || !client.playbackRotatedAt.IsZero() {
		t.Fatalf("playback identity not cleared: %#v", client.playbackDevice)
	}
	client.mu.Unlock()
	engine.downloader.limiter.mu.Lock()
	if len(engine.downloader.limiter.backoffs) != 0 {
		t.Fatalf("backoff not cleared: %#v", engine.downloader.limiter.backoffs)
	}
	engine.downloader.limiter.mu.Unlock()
	engine.stream.edgeMu.Lock()
	if len(engine.stream.edgePreferred) != 0 {
		t.Fatalf("edge preference not cleared")
	}
	engine.stream.edgeMu.Unlock()
	engine.mu.Lock()
	if !engine.sourceRecords[sourceHongguo].RetryAt.IsZero() {
		t.Fatalf("source retry not cleared")
	}
	engine.mu.Unlock()
	client.mu.Lock()
	oldID := client.state.DeviceID
	client.mu.Unlock()

	if _, err := engine.nativeHongguoRepair(context.Background(), nativeInput{Action: "hongguoRepair", Source: sourceHongguo, Command: "deepReset", Force: true}); err == nil {
		t.Fatal("second repair inside cooldown was allowed")
	}

	engine.hongguoRepairMu.Lock()
	engine.hongguoRepairAt = time.Time{}
	engine.hongguoRepairMu.Unlock()
	result, err = engine.nativeHongguoRepair(context.Background(), nativeInput{Action: "hongguoRepair", Source: sourceHongguo, Command: "deepReset", Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := result.(nativeHongguoRepairResult); !ok {
		t.Fatalf("unexpected deep reset result %#v", result)
	}
	client.mu.Lock()
	newID := client.state.DeviceID
	client.mu.Unlock()
	if oldID == newID || !hongguoNumericID.MatchString(newID) {
		t.Fatalf("deep reset did not rotate catalog identity: %q -> %q", oldID, newID)
	}
}
