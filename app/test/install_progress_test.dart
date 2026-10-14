import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:naga_restore/app_state.dart';
import 'package:naga_restore/core/models.dart';
import 'package:naga_restore/widgets/restore_progress.dart';

import 'support/fake_rpc.dart';

void main() {
  testWidgets('install offers cancel without download pause or identifiers', (
    tester,
  ) async {
    final rpc = FakeRpc();
    final state = AppState(rpc, installPollInterval: const Duration(hours: 1));
    addTearDown(() async {
      state.dispose();
      await rpc.close();
    });
    state.active = Phone(udid: 'private-test-identifier', model: 'iPhone test');
    await state.restoreFromLibrary(
      DownloadItem(path: '/test/app.ipa', fileName: 'app.ipa', version: '1.2'),
    );
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(body: RestoreProgress(state: state)),
      ),
    );
    expect(find.text('Отменить'), findsOneWidget);
    expect(find.text('Пауза'), findsNothing);
    expect(find.textContaining('private-test-identifier'), findsNothing);
    expect(find.textContaining('На iPhone test'), findsOneWidget);
    expect(find.textContaining('USB'), findsOneWidget);
    await tester.tap(find.text('Отменить'));
    await tester.pump();
    expect(find.text('Останавливаем…'), findsOneWidget);
    expect(state.job!.stage, JobStage.installing);
    expect(rpc.paramsFor('install.cancel'), hasLength(1));
    expect(rpc.paramsFor('download.cancel'), isEmpty);
    rpc.emit(
      'install.state',
      installState(
        state.job!.installJobId,
        'cancelled',
        3,
        cancelRequested: true,
      ),
    );
    await tester.pump();
    expect(find.text('Операция отменена'), findsOneWidget);
  });

  testWidgets('ambiguous install offers read-only check before a new intent', (
    tester,
  ) async {
    final rpc = FakeRpc();
    final state = AppState(rpc, installPollInterval: const Duration(hours: 1));
    addTearDown(() async {
      state.dispose();
      await rpc.close();
    });
    state.active = Phone(udid: 'test-phone');
    await state.restoreFromLibrary(
      DownloadItem(path: '/test/app.ipa', fileName: 'app.ipa'),
    );
    final id = state.job!.installJobId;
    rpc.emit(
      'install.state',
      installState(id, 'interrupted', 5, effect: 'intent'),
    );
    rpc.handler = (m, p) {
      if (m == 'install.reconcile') {
        return installState(
          id,
          'interrupted',
          6,
          effect: 'intent',
          observation: {
            'present': true,
            'version': '1.2',
            'matches_expected': true,
          },
        );
      }
      return rpc.reply(m, p);
    };
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(body: RestoreProgress(state: state)),
      ),
    );
    expect(find.text('Результат установки не подтверждён'), findsOneWidget);
    expect(find.text('Проверить на iPhone'), findsOneWidget);
    expect(find.text('Установить заново'), findsNothing);
    expect(find.text('Продолжить'), findsNothing);
    await tester.tap(find.text('Проверить на iPhone'));
    await tester.pump();
    expect(find.text('Установить заново'), findsOneWidget);
    expect(
      find.textContaining('Проверьте запуск и свои данные.'),
      findsOneWidget,
    );
    expect(find.text('Установка завершена'), findsNothing);
    expect(rpc.paramsFor('install.begin'), hasLength(1));
  });
}
