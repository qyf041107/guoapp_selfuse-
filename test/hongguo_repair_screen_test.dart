import 'package:duanju_app/hongguo_repair.dart';
import 'package:duanju_app/hongguo_repair_screen.dart';
import 'package:duanju_app/models.dart';
import 'package:duanju_app/source_status.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'fixtures.dart';

Map<String, dynamic> _stateJson() => {
  'backend': 'native',
  'profile': 'app-native+web-public',
  'registered': true,
  'registrationInFlight': false,
  'registrationCooldownSeconds': 0,
  'rotationSuppressed': false,
  'backoffHosts': <String>[],
  'cdnEdges': 0,
  'sourceRetrySeconds': 0,
  'catalogIdentitySaved': true,
  'detailsCached': 1,
  'playbackSessions': 0,
  'checkedAt': DateTime.now().toIso8601String(),
};

Map<String, dynamic> _statusJson() => {
  'source': 'hongguo',
  'running': false,
  'stage': '已完成',
  'operation': 'check',
  'health': {
    'state': 'ok',
    'sample': '测试短剧',
    'checkedAt': DateTime.now().toIso8601String(),
    'steps': [
      {'name': '入口与目录', 'state': 'ok', 'message': '已解析 10 部剧', 'elapsedMs': 12},
    ],
  },
};

class _RepairRepository extends FixtureRepository {
  final commands = <String>[];
  final operations = <String>[];

  @override
  Future<HongguoRepairReport> hongguoRepair(
    String command, {
    Drama? drama,
    bool confirm = false,
  }) async {
    commands.add(command);
    return HongguoRepairReport.fromJson({
      'ok': true,
      'command': command,
      'state': _stateJson(),
      'cleared': command == 'reset' ? ['playback_device'] : <String>[],
      'skipped': <String>[],
      'message': command == 'reset' ? '已清理红果播放身份' : '',
    });
  }

  @override
  Future<SourceStatus> sourceStatus(String source) async =>
      SourceStatus.fromJson(_statusJson());

  @override
  Future<SourceStatus> startSourceJob(
    String source,
    String operation, {
    Drama? drama,
  }) async {
    operations.add(operation);
    return SourceStatus.fromJson(_statusJson());
  }
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test('诊断报告移除完整 URL、设备号和签名头', () {
    final text = redactHongguoReport(
      'device_id=123456 install_id=9988 cdid=abc '
      'x-gorgon=deadbeef https://v26-hgweb.qznovelvod.com/a.mp4?token=secret '
      'Authorization: Bearer abcdef',
    );
    expect(text, contains('device_id=***'));
    expect(text, contains('<url>'));
    expect(text, isNot(contains('123456')));
    expect(text, isNot(contains('deadbeef')));
    expect(text, isNot(contains('v26-hgweb')));
  });

  testWidgets('修复页展示状态并可执行安全重置后复测', (tester) async {
    SharedPreferences.setMockInitialValues({});
    final store = testStore(await SharedPreferences.getInstance());
    final repository = _RepairRepository();
    await tester.pumpWidget(
      MaterialApp(
        home: HongguoRepairScreen(repository: repository, store: store),
      ),
    );
    await tester.pumpAndSettle();

    expect(find.text('红果取流修复'), findsOneWidget);
    expect(find.text('检测连接与播放'), findsOneWidget);
    expect(find.text('安全重置后复测'), findsOneWidget);
    expect(find.text('入口与目录：已解析 10 部剧'), findsOneWidget);

    await tester.tap(find.text('安全重置后复测'));
    await tester.pumpAndSettle();
    expect(find.text('安全重置红果取流状态？'), findsOneWidget);
    await tester.tap(find.text('安全重置'));
    await tester.pump();
    await tester.pump(const Duration(seconds: 1));
    await tester.pumpAndSettle();

    expect(repository.commands, contains('reset'));
    expect(repository.operations, contains('check'));
  });
}
