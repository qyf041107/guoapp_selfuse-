// SPDX-License-Identifier: GPL-3.0-only
package core

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"
)

const hongguoRepairCooldown = 5 * time.Second

type nativeHongguoRepairState struct {
	Backend                    string    `json:"backend"`
	Profile                    string    `json:"profile"`
	Registered                 bool      `json:"registered"`
	RegistrationInFlight       bool      `json:"registrationInFlight"`
	RegistrationCooldownSecond int       `json:"registrationCooldownSeconds"`
	RotationSuppressed         bool      `json:"rotationSuppressed"`
	BackoffHosts               []string  `json:"backoffHosts,omitempty"`
	CDNEdges                   int       `json:"cdnEdges"`
	SourceRetrySeconds         int       `json:"sourceRetrySeconds"`
	CatalogIdentitySaved       bool      `json:"catalogIdentitySaved"`
	DetailsCached              int       `json:"detailsCached"`
	PlaybackSessions           int       `json:"playbackSessions"`
	CheckedAt                  time.Time `json:"checkedAt"`
}

type nativeHongguoRepairResult struct {
	Backend string                   `json:"backend"`
	Command string                   `json:"command"`
	OK      bool                     `json:"ok"`
	State   nativeHongguoRepairState `json:"state"`
	Cleared []string                 `json:"cleared,omitempty"`
	Skipped []string                 `json:"skipped,omitempty"`
	Started bool                     `json:"started,omitempty"`
	Status  *nativeSourceStatus      `json:"status,omitempty"`
	Message string                   `json:"message,omitempty"`
}

func (engine *nativeEngine) nativeHongguoRepair(ctx context.Context, input nativeInput) (any, error) {
	_ = ctx
	if !nativeSourceAvailable(sourceHongguo) {
		return nil, errNativeBuildSource
	}
	command := strings.TrimSpace(input.Command)
	if command == "" {
		command = "status"
	}
	switch command {
	case "status":
		return engine.hongguoRepairResult(command, nil, nil, nil), nil
	case "check":
		status, err := engine.startSourceTask(sourceHongguo, "check", input.Drama)
		if err != nil {
			return nil, err
		}
		result := engine.hongguoRepairResult(command, nil, nil, &status)
		result.Started = true
		return result, nil
	case "reset", "deepReset":
		if !engine.reserveHongguoRepair() {
			return nil, errors.New("修复操作过于频繁，请稍后再试")
		}
		cleared, skipped, err := engine.resetHongguoState(command == "deepReset")
		if err != nil {
			return nil, err
		}
		result := engine.hongguoRepairResult(command, cleared, skipped, nil)
		if command == "deepReset" {
			result.Message = "已重置红果播放与目录设备身份；目录游标和剧库保留。"
		} else {
			result.Message = "已清理红果播放身份、退避和本机连接缓存。"
		}
		return result, nil
	default:
		return nil, errors.New("无效的红果修复操作")
	}
}

func (engine *nativeEngine) reserveHongguoRepair() bool {
	engine.hongguoRepairMu.Lock()
	defer engine.hongguoRepairMu.Unlock()
	now := time.Now()
	if !engine.hongguoRepairAt.IsZero() && now.Sub(engine.hongguoRepairAt) < hongguoRepairCooldown {
		return false
	}
	engine.hongguoRepairAt = now
	return true
}

func (engine *nativeEngine) hongguoRepairResult(command string, cleared, skipped []string, status *nativeSourceStatus) nativeHongguoRepairResult {
	return nativeHongguoRepairResult{
		Backend: "native", Command: command, OK: true,
		State: engine.hongguoRepairState(), Cleared: cleared, Skipped: skipped, Status: status,
	}
}

func (engine *nativeEngine) hongguoRepairState() nativeHongguoRepairState {
	state := nativeHongguoRepairState{
		Backend: "native", Profile: "app-native+web-public", CheckedAt: time.Now(),
	}
	client := engine.downloader.hongguoClient()
	now := client.currentTime()
	client.mu.Lock()
	for _, call := range []*hongguoPlaybackDeviceCall{client.playbackDevice, client.compatPlaybackDevice} {
		if call == nil {
			continue
		}
		select {
		case <-call.done:
			if call.err == nil {
				state.Registered = true
			} else if now.Before(call.retryAt) {
				state.RegistrationCooldownSecond = max(1, int(call.retryAt.Sub(now).Seconds()+.999))
			}
		default:
			state.RegistrationInFlight = true
		}
	}
	if !client.playbackRotatedAt.IsZero() && now.Sub(client.playbackRotatedAt) < hongguoPlaybackRotationInterval {
		state.RotationSuppressed = true
	}
	state.DetailsCached = len(client.details)
	state.CatalogIdentitySaved = hongguoNumericID.MatchString(client.state.DeviceID) && hongguoNumericID.MatchString(client.state.InstallID)
	client.mu.Unlock()

	if limiter := engine.downloader.limiter; limiter != nil {
		limiter.mu.Lock()
		for _, backoffs := range []map[string]*requestBackoff{limiter.backoffs, limiter.backgroundBackoffs} {
			for host := range backoffs {
				if hongguoNetworkHost(host) {
					state.BackoffHosts = append(state.BackoffHosts, host)
				}
			}
		}
		limiter.mu.Unlock()
	}
	sort.Strings(state.BackoffHosts)

	if stream := engine.stream; stream != nil {
		stream.edgeMu.Lock()
		state.CDNEdges = len(stream.edgePreferred) + len(stream.edgeBackoff)
		stream.edgeMu.Unlock()
		stream.mu.Lock()
		state.PlaybackSessions = len(stream.sessions)
		stream.mu.Unlock()
	}

	engine.mu.Lock()
	record := engine.sourceRecords[sourceHongguo]
	if retry := time.Until(record.RetryAt); retry > 0 {
		state.SourceRetrySeconds = max(1, int(retry.Seconds()+.999))
	}
	engine.mu.Unlock()
	return state
}

func (engine *nativeEngine) resetHongguoState(deep bool) ([]string, []string, error) {
	engine.mu.Lock()
	running := engine.sourceTasks[sourceHongguo] != nil
	engine.mu.Unlock()
	if running {
		return nil, nil, errors.New("红果站源任务进行中，请先停止后再修复")
	}
	if deep {
		engine.playbackMu.Lock()
		active := engine.playbackCancel != nil
		engine.playbackMu.Unlock()
		if active {
			return nil, nil, errors.New("正在取流，请稍后再试")
		}
	}

	var cleared, skipped []string
	engine.downloader.client.CloseIdleConnections()
	cleared = append(cleared, "idle_connections")
	if limiter := engine.downloader.limiter; limiter != nil {
		limiter.clearHongguoBackoffs()
		cleared = append(cleared, "hongguo_backoffs")
	}
	if stream := engine.stream; stream != nil {
		stream.clearHongguoEdges()
		cleared = append(cleared, "cdn_edge_preferences")
	}
	engine.changeSourceRecord(sourceHongguo, func(record *nativeSourceRecord) {
		record.RetryAt = time.Time{}
	})
	cleared = append(cleared, "source_retry_at")

	client := engine.downloader.hongguoClient()
	client.mu.Lock()
	for name, call := range map[string]**hongguoPlaybackDeviceCall{
		"playback_device":        &client.playbackDevice,
		"compat_playback_device": &client.compatPlaybackDevice,
	} {
		if *call == nil {
			continue
		}
		select {
		case <-(*call).done:
			*call = nil
			cleared = append(cleared, name)
		default:
			skipped = append(skipped, name+":registration_in_flight")
		}
	}
	client.playbackFailures = 0
	client.compatPlaybackFailures = 0
	client.playbackRotatedAt = time.Time{}
	client.registerPausedUntil = time.Time{}
	client.mu.Unlock()
	cleared = append(cleared, "playback_failures", "registration_cooldown")

	if deep {
		client.mu.Lock()
		client.state.DeviceID = newHongguoDeviceID()
		client.state.InstallID = newHongguoDeviceID()
		client.state.Registered = false
		client.mu.Unlock()
		engine.mu.Lock()
		engine.hongguoCatalog = engine.downloader.hongguoCatalogSnapshot()
		err := engine.writeCatalogDiskLocked()
		engine.mu.Unlock()
		cleared = append(cleared, "catalog_device_identity")
		if err != nil {
			return cleared, skipped, err
		}
	}
	engine.downloader.recordDiagnostic(diagnosticEvent{
		Event: "hongguo.repair." + map[bool]string{true: "deep_reset", false: "reset"}[deep],
		Level: "info", Source: sourceHongguo,
		Message: "cleared=" + strings.Join(cleared, ",") + " skipped=" + strings.Join(skipped, ","),
	})
	return cleared, skipped, nil
}

// clearHongguoEdges 清掉红果媒体 CDN 的成功偏好与失败退避，让下一次播放
// 重新从原 host 开始探测。
func (stream *nativeStreamServer) clearHongguoEdges() {
	if stream == nil {
		return
	}
	stream.edgeMu.Lock()
	stream.edgePreferred = map[string]hongguoEdgeRoute{}
	stream.edgeBackoff = map[string]time.Time{}
	stream.edgeMu.Unlock()
}
