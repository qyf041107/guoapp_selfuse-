import 'package:flutter/material.dart';

import 'core_bridge.dart';
import 'models.dart';

class SourceSwitchResult {
  const SourceSwitchResult(this.detail, this.index);

  final DramaDetail detail;
  final int index;
}

/// 在其他已启用站源里搜索同名剧，用户选中后返回该站源的详情与同集号下标。
Future<SourceSwitchResult?> showSourceSwitchSheet(
  BuildContext context, {
  required AppRepository repository,
  required String title,
  required int episodeNumber,
}) => showModalBottomSheet<SourceSwitchResult>(
  context: context,
  isScrollControlled: true,
  useSafeArea: true,
  builder: (context) => _SourceSwitchSheet(
    repository: repository,
    title: title,
    episodeNumber: episodeNumber,
  ),
);

class _SourceSwitchSheet extends StatefulWidget {
  const _SourceSwitchSheet({
    required this.repository,
    required this.title,
    required this.episodeNumber,
  });

  final AppRepository repository;
  final String title;
  final int episodeNumber;

  @override
  State<_SourceSwitchSheet> createState() => _SourceSwitchSheetState();
}

class _SourceSwitchSheetState extends State<_SourceSwitchSheet> {
  List<Drama> _results = const [];
  String _warning = '';
  String? _error;
  bool _loading = true;
  String? _pickingId;

  @override
  void initState() {
    super.initState();
    _search();
  }

  List<String> get _sources {
    final ids = <String>[
      for (final site in SourceSite.duanjuValues) site.id,
      for (final site in SourceSite.restrictedValues) site.id,
      for (final site in SourceSite.primaryValues) site.id,
      ...SourceSite.customIds,
    ];
    return ids.where((id) => id != 'hongguo').toSet().toList();
  }

  Future<void> _search() async {
    setState(() {
      _loading = true;
      _error = null;
      _warning = '';
      _results = const [];
    });
    try {
      final page = await widget.repository.searchAcross(_sources, widget.title);
      final items = page.items
          .where((item) => item.source != 'hongguo')
          .toList();
      items.sort((left, right) {
        final score = _matchScore(right).compareTo(_matchScore(left));
        if (score != 0) return score;
        return left.title.compareTo(right.title);
      });
      if (!mounted) return;
      setState(() {
        _results = items;
        _warning = page.warning;
      });
    } catch (error) {
      if (mounted) setState(() => _error = '$error');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  int _matchScore(Drama drama) {
    final wanted = _normalize(widget.title);
    final actual = _normalize(drama.title);
    if (actual == wanted) return 3;
    if (actual.contains(wanted) || wanted.contains(actual)) return 2;
    return 1;
  }

  static String _normalize(String value) => value.toLowerCase().replaceAll(
    RegExp(r'[\s\-_:：，。！？、,.!?（）()【】\[\]《》]'),
    '',
  );

  Future<void> _pick(Drama drama) async {
    if (_pickingId != null) return;
    setState(() {
      _pickingId = drama.id;
      _error = null;
    });
    try {
      final detail = await widget.repository.detail(drama);
      if (detail.episodes.isEmpty) {
        throw AppFailure('该站源没有返回分集');
      }
      var index = detail.episodes.indexWhere(
        (episode) => episode.number == widget.episodeNumber,
      );
      if (index < 0) {
        index = widget.episodeNumber.clamp(1, detail.episodes.length) - 1;
      }
      if (!mounted) return;
      Navigator.pop(context, SourceSwitchResult(detail, index));
    } catch (error) {
      if (mounted) setState(() => _error = '$error');
    } finally {
      if (mounted) setState(() => _pickingId = null);
    }
  }

  String _sourceName(String id) {
    for (final site in SourceSite.allValues) {
      if (site.id == id) return site.name;
    }
    return SourceSite.customName(id);
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return SizedBox(
      height: MediaQuery.sizeOf(context).height * 0.72,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(20, 18, 12, 8),
            child: Row(
              children: [
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text('换源播放', style: theme.textTheme.titleLarge),
                      const SizedBox(height: 4),
                      Text(
                        widget.title,
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: theme.textTheme.bodyMedium,
                      ),
                    ],
                  ),
                ),
                IconButton(
                  tooltip: '关闭',
                  onPressed: () => Navigator.pop(context),
                  icon: const Icon(Icons.close),
                ),
              ],
            ),
          ),
          if (_loading) const LinearProgressIndicator(minHeight: 2),
          Expanded(child: _buildBody(theme)),
        ],
      ),
    );
  }

  Widget _buildBody(ThemeData theme) {
    if (_loading) {
      return Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            const CircularProgressIndicator(),
            const SizedBox(height: 14),
            const Text('正在其他站源搜索同名剧…'),
            const SizedBox(height: 6),
            Text(
              '第 ${widget.episodeNumber} 集',
              style: theme.textTheme.bodySmall,
            ),
          ],
        ),
      );
    }
    if (_error != null) {
      return _message(
        icon: Icons.error_outline,
        color: theme.colorScheme.error,
        text: _error!,
      );
    }
    if (_results.isEmpty) {
      return _message(
        icon: Icons.search_off,
        color: theme.colorScheme.onSurfaceVariant,
        text: _warning.isEmpty
            ? '其他站源没有找到这部剧，或者当前网络无法访问这些站源。'
            : '没有找到可播放的同名剧。$_warning',
      );
    }
    return ListView.separated(
      padding: const EdgeInsets.fromLTRB(12, 8, 12, 20),
      itemCount: _results.length,
      separatorBuilder: (_, _) => const Divider(height: 1),
      itemBuilder: (context, index) {
        final drama = _results[index];
        final picking = _pickingId == drama.id;
        return ListTile(
          leading: const Icon(Icons.swap_horiz),
          title: Text(
            drama.title,
            maxLines: 2,
            overflow: TextOverflow.ellipsis,
          ),
          subtitle: Text(
            '${_sourceName(drama.source)}'
            '${drama.episodes > 0 ? ' · 共 ${drama.episodes} 集' : ''}',
          ),
          trailing: picking
              ? const SizedBox(
                  width: 20,
                  height: 20,
                  child: CircularProgressIndicator(strokeWidth: 2),
                )
              : const Icon(Icons.play_arrow_rounded),
          onTap: picking ? null : () => _pick(drama),
        );
      },
    );
  }

  Widget _message({
    required IconData icon,
    required Color color,
    required String text,
  }) => Center(
    child: Padding(
      padding: const EdgeInsets.all(28),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 42, color: color),
          const SizedBox(height: 12),
          Text(text, textAlign: TextAlign.center),
          const SizedBox(height: 16),
          OutlinedButton.icon(
            onPressed: _search,
            icon: const Icon(Icons.refresh),
            label: const Text('重新搜索'),
          ),
        ],
      ),
    ),
  );
}
