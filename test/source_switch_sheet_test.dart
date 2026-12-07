import 'package:duanju_app/models.dart';
import 'package:duanju_app/source_switch_sheet.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'fixtures.dart';

class _PeerRepository extends FixtureRepository {
  @override
  Future<CatalogPage> searchAcross(List<String> sources, String query) async =>
      CatalogPage(const [
        Drama(
          id: 'yeguo:peer',
          source: 'yeguo',
          title: '测试短剧',
          episodes: 2,
          category: '合成数据',
        ),
      ]);

  @override
  Future<DramaDetail> detail(Drama drama) async => DramaDetail(drama, [
    Episode({'id': '1', 'title': '第1集', 'currentEpisode': 1}, 1),
    Episode({'id': '2', 'title': '第2集', 'currentEpisode': 2}, 2),
  ]);
}

void main() {
  testWidgets('换源弹窗搜索并返回同集号', (tester) async {
    final repository = _PeerRepository();
    SourceSwitchResult? result;
    await tester.pumpWidget(
      MaterialApp(
        home: Builder(
          builder: (context) => Scaffold(
            body: Center(
              child: ElevatedButton(
                onPressed: () async {
                  result = await showSourceSwitchSheet(
                    context,
                    repository: repository,
                    title: '测试短剧',
                    episodeNumber: 2,
                  );
                },
                child: const Text('打开'),
              ),
            ),
          ),
        ),
      ),
    );
    await tester.tap(find.text('打开'));
    await tester.pumpAndSettle();
    expect(find.text('换源播放'), findsOneWidget);
    expect(find.text('野果 · 共 2 集'), findsOneWidget);
    await tester.tap(find.text('野果 · 共 2 集'));
    await tester.pumpAndSettle();
    expect(result, isNotNull);
    expect(result!.index, 1);
    expect(result!.detail.drama.source, 'yeguo');
  });
}
