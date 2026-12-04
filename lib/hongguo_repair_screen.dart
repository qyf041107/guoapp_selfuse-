import 'dart:async';
import 'dart:convert';

import 'package:file_picker/file_picker.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import 'app_layout.dart';
import 'core_bridge.dart';
import 'diary_service.dart';
import 'hongguo_repair.dart';
import 'local_store.dart';
import 'models.dart';
import 'source_health_view.dart';
import 'source_status.dart';
import 'xigua/network_exit.dart';

/// 红果取流自检与修复：五步健康检测、安全重置、深度重置和报告导出。
class HongguoRepairScreen extends StatefulWidget {
  const HongguoRepairScreen({
    super.key,
    required this.repository,
    required this.store,
    this.drama,
  });

  final AppRepository repository;
  final LocalStore store;
  final Drama? drama;

  @override
  State<HongguoRepairScreen> createState() => _HongguoRepairScreenState();
}

class _HongguoRepairScreenState extends State<HongguoRepairScreen> {
  HongguoRepairState? _state;
  SourceStatus? _status;
  final List<HongguoRepairReport> _actions = [];
  bool _busy = false;
  bool _polling = false;
  bool _networkExitActive = false;
  String? _message;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _refresh());
  }

  @override
  void dispose() {
    _polling = false;
    if (_networkExitActive) {
      NetworkExit.release();
    }
    super.dispose();
  }

  Future<void> _refresh() async {
    if (_busy) return;
    setState(() => _busy = true);
    try {
      final report = await widget.repository.hongguoRepair('status');
      final status = await widget.repository.sourceStatus('hongguo');
      await DiaryService.refreshNativeLogs();
      if (!mounted) return;
      setState(() {
        _state = report.state;
        _status = status;
      });
    } catch (error) {
      if (mounted) setState(() => _message = '$error');
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<bool> _confirm({
    required String title,
    required String body,
    String confirmLabel = '确认',
    bool destructive = false,
  }) async {
    final result = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(title),
        content: Text(body),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: const Text('取消'),
          ),
          FilledButton(
            style: destructive
                ? FilledButton.styleFrom(
                    backgroundColor: Theme.of(context).colorScheme.error,
                  )
                : null,
            onPressed: () => Navigator.pop(context, true),
            child: Text(confirmLabel),
          ),
        ],
      ),
    );
    return result == true;
  }

  Future<bool> _reset({bool deep = false}) async {
    if (_busy) return false;
    if (deep && !widget.store.profile.admin) {
      setState(() => _message = '仅管理员可以执行深度重置');
      return false;
    }
    final confirmed = await _confirm(
      title: deep ? '深度重置红果设备身份？' : '安全重置红果取流状态？',
      body: deep
          ? '会更换红果目录与播放的匿名设备身份，并清理退避和本机连接。'
                '目录游标、剧库、下载和观看记录会保留；下次打开目录可能需要重新加载。'
          : '会清理红果播放设备身份、注册冷却、请求退避、CDN 边缘偏好和本机空闲连接。'
                '不会删除剧库、下载、观看记录或正在播放的会话。',
      confirmLabel: deep ? '深度重置' : '安全重置',
      destructive: deep,
    );
    if (!confirmed || !mounted) return false;
    setState(() {
      _busy = true;
      _message = null;
    });
    try {
      final report = await widget.repository.hongguoRepair(
        deep ? 'deepReset' : 'reset',
        confirm: deep,
      );
      SourceStatus? status;
      try {
        status = await widget.repository.sourceStatus('hongguo');
      } catch (_) {}
      if (!mounted) return false;
      setState(() {
        _actions.insert(0, report);
        _state = report.state;
        if (status != null) _status = status;
        _message = report.message;
      });
      return true;
    } catch (error) {
      if (mounted) setState(() => _message = '$error');
      return false;
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _check({
    bool resetFirst = false,
    bool useNetworkExit = false,
  }) async {
    if (_busy) return;
    if (resetFirst) {
      final reset = await _reset();
      if (!reset || !mounted || _busy) return;
      try {
        _status = await widget.repository.sourceStatus('hongguo');
      } catch (_) {}
    }
    if ((_status?.retrySeconds ?? 0) > 0) {
      setState(() => _message = '红果站源正在退避，请先执行“安全重置”再检测');
      return;
    }
    setState(() {
      _busy = true;
      _message = null;
    });
    var borrowed = false;
    try {
      if (useNetworkExit && NetworkExit.supported) {
        borrowed = await NetworkExit.borrow();
        _networkExitActive = borrowed;
        if (!borrowed && mounted) {
          setState(() => _message = '未能切换到物理网络（可能未开启 VPN 或刚切换过），继续使用当前网络');
        }
      }
      await widget.repository.startSourceJob(
        'hongguo',
        'check',
        drama: widget.drama,
      );
      _polling = true;
      for (var index = 0; index < 180 && _polling; index++) {
        await Future<void>.delayed(const Duration(seconds: 1));
        if (!mounted || !_polling) break;
        final status = await widget.repository.sourceStatus('hongguo');
        if (!mounted) break;
        setState(() => _status = status);
        if (!status.running) break;
      }
      final status = await widget.repository.sourceStatus('hongguo');
      await DiaryService.refreshNativeLogs();
      if (!mounted) return;
      setState(() {
        _status = status;
        _message = status.health?.label ?? status.stage;
      });
    } catch (error) {
      if (mounted) setState(() => _message = '$error');
    } finally {
      _polling = false;
      if (borrowed) {
        await NetworkExit.release();
        _networkExitActive = false;
      }
      if (mounted) setState(() => _busy = false);
      await _refresh();
    }
  }

  Future<String> _reportText() async {
    final version = AppLayout.versionOf(context);
    await DiaryService.refreshNativeLogs();
    return buildHongguoRepairReport(
      appVersion: version,
      state: _state,
      status: _status,
      actions: _actions,
      diary: DiaryService.fullText,
    );
  }

  Future<void> _copyReport() async {
    try {
      final text = await _reportText();
      await Clipboard.setData(ClipboardData(text: text));
      if (mounted) {
        ScaffoldMessenger.maybeOf(
          context,
        )?.showSnackBar(const SnackBar(content: Text('红果诊断报告已复制到剪贴板')));
      }
    } catch (error) {
      if (mounted) setState(() => _message = '$error');
    }
  }

  Future<void> _exportReport() async {
    try {
      final text = await _reportText();
      final stamp = DateTime.now()
          .toIso8601String()
          .substring(0, 19)
          .replaceAll(':', '-');
      final saved = await FilePicker.saveFile(
        fileName: 'hongguo-repair-$stamp.txt',
        bytes: Uint8List.fromList(utf8.encode(text)),
        mimeType: 'text/plain',
      );
      if (saved != null && mounted) {
        setState(() => _message = '诊断报告已保存');
      }
    } catch (error) {
      if (mounted) setState(() => _message = '$error');
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final health = _status?.health;
    final retrySeconds = _status?.retrySeconds ?? 0;
    return Scaffold(
      appBar: AppBar(title: const Text('红果取流修复')),
      body: ListView(
        padding: const EdgeInsets.fromLTRB(16, 12, 16, 32),
        children: [
          if (_busy) const LinearProgressIndicator(minHeight: 2),
          Card(
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text('当前状态', style: theme.textTheme.titleMedium),
                  const SizedBox(height: 8),
                  _StatusLine(
                    label: '站源',
                    value: _status == null
                        ? '读取中'
                        : '${_status!.operation.isEmpty ? "空闲" : _status!.operation} · ${_status!.stage}',
                  ),
                  _StatusLine(label: '健康', value: health?.label ?? '尚未检测'),
                  _StatusLine(
                    label: '匿名设备',
                    value: _state?.registrationLabel ?? '未知',
                  ),
                  _StatusLine(
                    label: '退避',
                    value: retrySeconds > 0
                        ? '站源 ${retrySeconds}s'
                        : (_state?.backoffHosts.isEmpty ?? true)
                        ? '无'
                        : _state!.backoffHosts.join(', '),
                  ),
                  _StatusLine(
                    label: 'CDN 边缘',
                    value: '${_state?.cdnEdges ?? 0}',
                  ),
                  if (_state?.profile.isNotEmpty == true)
                    _StatusLine(label: '后端', value: _state!.profile),
                ],
              ),
            ),
          ),
          const SizedBox(height: 12),
          Card(
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text('一键自检与修复', style: theme.textTheme.titleMedium),
                  const SizedBox(height: 4),
                  Text(
                    '自检会真实走完目录、分集、播放地址、密钥和媒体首包。'
                    '修复会清理匿名设备、退避和本机连接，不会删除剧库或下载。',
                    style: theme.textTheme.bodySmall,
                  ),
                  const SizedBox(height: 12),
                  Wrap(
                    spacing: 10,
                    runSpacing: 8,
                    children: [
                      FilledButton.icon(
                        onPressed: _busy ? null : () => _check(),
                        icon: const Icon(Icons.network_check),
                        label: const Text('检测连接与播放'),
                      ),
                      OutlinedButton.icon(
                        onPressed: _busy
                            ? null
                            : () => _check(resetFirst: true),
                        icon: const Icon(Icons.build_outlined),
                        label: const Text('安全重置后复测'),
                      ),
                      if (NetworkExit.supported)
                        OutlinedButton.icon(
                          onPressed: _busy
                              ? null
                              : () => _check(useNetworkExit: true),
                          icon: const Icon(Icons.swap_horiz),
                          label: const Text('换物理网络重试'),
                        ),
                      OutlinedButton.icon(
                        onPressed: _busy ? null : _copyReport,
                        icon: const Icon(Icons.copy_rounded),
                        label: const Text('复制报告'),
                      ),
                      OutlinedButton.icon(
                        onPressed: _busy ? null : _exportReport,
                        icon: const Icon(Icons.save_alt_rounded),
                        label: const Text('导出报告'),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
          if (_message != null) ...[
            const SizedBox(height: 12),
            Card(
              color: theme.colorScheme.secondaryContainer,
              child: Padding(
                padding: const EdgeInsets.all(14),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Icon(
                      Icons.info_outline,
                      color: theme.colorScheme.onSecondaryContainer,
                    ),
                    const SizedBox(width: 10),
                    Expanded(child: Text(_message!)),
                  ],
                ),
              ),
            ),
          ],
          if (health != null) ...[
            const SizedBox(height: 12),
            Card(
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text('检测详情', style: theme.textTheme.titleMedium),
                    const SizedBox(height: 8),
                    SourceHealthView(health: health),
                  ],
                ),
              ),
            ),
          ],
          const SizedBox(height: 12),
          Card(
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text('高级', style: theme.textTheme.titleMedium),
                  const SizedBox(height: 4),
                  Text(
                    '深度重置会更换红果目录设备身份，可能让目录/推荐重新加载；'
                    '仅在安全重置无效时使用。',
                    style: theme.textTheme.bodySmall,
                  ),
                  const SizedBox(height: 10),
                  OutlinedButton.icon(
                    style: OutlinedButton.styleFrom(
                      foregroundColor: theme.colorScheme.error,
                    ),
                    onPressed: _busy || !widget.store.profile.admin
                        ? null
                        : () => _reset(deep: true),
                    icon: const Icon(Icons.warning_amber_rounded),
                    label: const Text('深度重置设备身份（管理员）'),
                  ),
                ],
              ),
            ),
          ),
          if (_actions.isNotEmpty) ...[
            const SizedBox(height: 12),
            Card(
              child: Padding(
                padding: const EdgeInsets.all(16),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text('本次修复记录', style: theme.textTheme.titleMedium),
                    const SizedBox(height: 6),
                    for (final action in _actions.take(10))
                      Padding(
                        padding: const EdgeInsets.only(top: 4),
                        child: Text(
                          '${action.command} · ok=${action.ok}'
                          '${action.cleared.isEmpty ? '' : ' · 已清 ${action.cleared.join(", ")}'}'
                          '${action.skipped.isEmpty ? '' : ' · 跳过 ${action.skipped.join(", ")}'}',
                          style: theme.textTheme.bodySmall,
                        ),
                      ),
                  ],
                ),
              ),
            ),
          ],
        ],
      ),
    );
  }
}

class _StatusLine extends StatelessWidget {
  const _StatusLine({required this.label, required this.value});

  final String label, value;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(top: 4),
    child: Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        SizedBox(
          width: 76,
          child: Text(label, style: Theme.of(context).textTheme.bodySmall),
        ),
        Expanded(child: Text(value)),
      ],
    ),
  );
}
