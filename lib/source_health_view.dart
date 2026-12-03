import 'package:flutter/material.dart';

import 'source_status.dart';

/// 站源五步健康检测的共用展示：站源管理页与红果取流修复页共用。
class SourceHealthView extends StatelessWidget {
  const SourceHealthView({super.key, required this.health, this.dense = false});

  final SourceHealth health;
  final bool dense;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final detailStyle = Theme.of(context).textTheme.bodySmall;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (health.sample.isNotEmpty)
          Padding(
            padding: EdgeInsets.only(bottom: dense ? 4 : 8),
            child: Text('检测剧集：${health.sample}', style: detailStyle),
          ),
        for (final step in health.steps)
          Padding(
            padding: EdgeInsets.only(top: dense ? 6 : 10),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Icon(
                  step.state == 'ok'
                      ? Icons.check_circle_outline
                      : Icons.error_outline,
                  size: 20,
                  color: step.state == 'ok' ? colors.primary : colors.error,
                ),
                const SizedBox(width: 8),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text('${step.name}：${step.message}'),
                      if (step.host.isNotEmpty ||
                          step.httpStatus > 0 ||
                          step.errorClass.isNotEmpty ||
                          step.errorCode.isNotEmpty)
                        Text(
                          [
                            if (step.host.isNotEmpty) step.host,
                            if (step.httpStatus > 0) 'HTTP ${step.httpStatus}',
                            if (step.errorClass.isNotEmpty)
                              'class=${step.errorClass}',
                            if (step.errorCode.isNotEmpty)
                              'code=${step.errorCode}',
                            '${step.elapsedMs} ms',
                          ].join(' · '),
                          style: detailStyle,
                        ),
                    ],
                  ),
                ),
              ],
            ),
          ),
      ],
    );
  }
}
