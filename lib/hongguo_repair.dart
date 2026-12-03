import 'source_status.dart';

class HongguoRepairState {
  HongguoRepairState.fromJson(Map<String, dynamic> json)
    : backend = json['backend'] as String? ?? '',
      profile = json['profile'] as String? ?? '',
      registered = json['registered'] == true,
      registrationInFlight = json['registrationInFlight'] == true,
      registrationCooldownSeconds = _intValue(
        json['registrationCooldownSeconds'],
      ),
      rotationSuppressed = json['rotationSuppressed'] == true,
      backoffHosts = [
        for (final host in json['backoffHosts'] as List? ?? []) '$host',
      ],
      cdnEdges = _intValue(json['cdnEdges']),
      sourceRetrySeconds = _intValue(json['sourceRetrySeconds']),
      catalogIdentitySaved = json['catalogIdentitySaved'] == true,
      detailsCached = _intValue(json['detailsCached']),
      playbackSessions = _intValue(json['playbackSessions']),
      checkedAt = sourceTime(json['checkedAt']);

  final String backend, profile;
  final bool registered, registrationInFlight, rotationSuppressed;
  final List<String> backoffHosts;
  final int registrationCooldownSeconds, cdnEdges, sourceRetrySeconds;
  final bool catalogIdentitySaved;
  final int detailsCached, playbackSessions;
  final DateTime? checkedAt;

  String get registrationLabel {
    if (registrationInFlight) return '注册中';
    if (registrationCooldownSeconds > 0) {
      return '冷却 ${registrationCooldownSeconds}s';
    }
    return registered ? '已注册' : '未注册';
  }
}

class HongguoRepairReport {
  HongguoRepairReport.fromJson(Map<String, dynamic> json)
    : backend = json['backend'] as String? ?? '',
      command = json['command'] as String? ?? '',
      ok = json['ok'] == true,
      message = json['message'] as String? ?? '',
      started = json['started'] == true,
      cleared = [for (final item in json['cleared'] as List? ?? []) '$item'],
      skipped = [for (final item in json['skipped'] as List? ?? []) '$item'],
      state = json['state'] is Map
          ? HongguoRepairState.fromJson(
              Map<String, dynamic>.from(json['state'] as Map),
            )
          : null,
      status = json['status'] is Map
          ? SourceStatus.fromJson(
              Map<String, dynamic>.from(json['status'] as Map),
            )
          : null;

  final String backend, command, message;
  final bool ok, started;
  final List<String> cleared, skipped;
  final HongguoRepairState? state;
  final SourceStatus? status;
}

/// 生成可复制/导出的诊断报告。报告只保留 host、状态、class 和清理项，
/// 完整 URL、设备号、签名头和超长令牌会被替换。
String buildHongguoRepairReport({
  required String appVersion,
  required HongguoRepairState? state,
  required SourceStatus? status,
  required List<HongguoRepairReport> actions,
  required String diary,
}) {
  final buffer = StringBuffer()
    ..writeln('全剧视界 · 红果取流诊断报告')
    ..writeln('时间：${DateTime.now().toIso8601String()}')
    ..writeln('应用版本：$appVersion')
    ..writeln('取流后端：native（App 链路 + 网页公开接口）');
  if (state != null) {
    buffer
      ..writeln()
      ..writeln('== 修复状态 ==')
      ..writeln('profile：${state.profile}')
      ..writeln('匿名设备：${state.registrationLabel}')
      ..writeln('轮换抑制：${state.rotationSuppressed ? "是" : "否"}')
      ..writeln(
        '退避 host：${state.backoffHosts.isEmpty ? "无" : state.backoffHosts.join(", ")}',
      )
      ..writeln('CDN 边缘偏好/退避：${state.cdnEdges}')
      ..writeln('站源重试剩余：${state.sourceRetrySeconds}s')
      ..writeln('目录设备身份已保存：${state.catalogIdentitySaved ? "是" : "否"}')
      ..writeln('详情缓存：${state.detailsCached} · 播放会话：${state.playbackSessions}');
  }
  if (status?.health != null) {
    final health = status!.health!;
    buffer
      ..writeln()
      ..writeln('== 五步检测 ==')
      ..writeln('状态：${health.label} · 样本：${health.sample}');
    for (final step in health.steps) {
      buffer.writeln(
        '- ${step.name}：${step.state} · ${step.message}'
        '${step.host.isEmpty ? "" : " · ${step.host}"}'
        '${step.httpStatus > 0 ? " · HTTP ${step.httpStatus}" : ""}'
        '${step.errorClass.isEmpty ? "" : " · class=${step.errorClass}"}'
        '${step.errorCode.isEmpty ? "" : " · code=${step.errorCode}"}'
        ' · ${step.elapsedMs}ms',
      );
    }
  }
  if (actions.isNotEmpty) {
    buffer
      ..writeln()
      ..writeln('== 修复动作 ==');
    for (final action in actions) {
      buffer.writeln(
        '- ${action.command}：ok=${action.ok}'
        '${action.cleared.isEmpty ? "" : " · cleared=${action.cleared.join(",")}"}'
        '${action.skipped.isEmpty ? "" : " · skipped=${action.skipped.join(",")}"}'
        '${action.message.isEmpty ? "" : " · ${action.message}"}',
      );
    }
  }
  final lines = diary.split('\n');
  final recent = lines.length > 200 ? lines.sublist(lines.length - 200) : lines;
  buffer
    ..writeln()
    ..writeln('== 最近日记（已脱敏） ==')
    ..writeln(recent.join('\n'));
  return redactHongguoReport(buffer.toString());
}

String redactHongguoReport(String text) {
  var result = text.replaceAll(RegExp(r'https?://[^\s"<>]+'), '<url>');
  result = result.replaceAllMapped(
    RegExp(
      r'\b(device_id|install_id|cdid|iid|x-ss-stub|x-ss-req-ticket|x-gorgon|x-argus|x-ladon|x-helios|x-medusa|authorization|cookie)\b\s*[=:]\s*[^\s,&";]+',
      caseSensitive: false,
    ),
    (match) => '${match.group(1)}=***',
  );
  result = result.replaceAll(RegExp(r'[A-Za-z0-9+/=]{96,}'), '<redacted>');
  return result;
}

int _intValue(Object? value) {
  if (value is int) return value;
  if (value is num) return value.toInt();
  return int.tryParse('$value') ?? 0;
}
