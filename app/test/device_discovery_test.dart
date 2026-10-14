import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:naga_restore/app_state.dart';
import 'package:naga_restore/core/models.dart';
import 'package:naga_restore/core/rpc_client.dart';
import 'package:naga_restore/widgets/error_card.dart';
import 'package:naga_restore/screens/apps_screen.dart';

import 'support/fake_rpc.dart';

void main() {
  late FakeRpc rpc;
  late AppState state;
  setUp(() {
    rpc = FakeRpc();
    state = AppState(rpc);
  });
  tearDown(() async {
    state.dispose();
    await rpc.close();
  });

  testWidgets('Повторить в приложениях проверяет телефон и убирает плашку', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(1280, 800));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    state.section = Section.apps;
    state.appsTab = AppsTab.store;
    rpc.handler = (_, _) =>
        throw RpcError(code: 'DEVICE_DISCOVERY_FAILED', message: 'failed');
    await state.refreshDevices();
    rpc.handler = (method, _) =>
        method == 'account.purchases' ? {'message': ''} : {'devices': []};
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: ListenableBuilder(
            listenable: state,
            builder: (_, _) => AppsScreen(state: state),
          ),
        ),
      ),
    );
    await tester.pump();
    await tester.tap(find.text('Повторить'));
    await tester.pumpAndSettle();
    expect(rpc.paramsFor('device.list'), hasLength(2));
    expect(rpc.paramsFor('app.lookup'), isEmpty);
    expect(state.bannerError, isNull);
    await tester.pumpWidget(const SizedBox());
  });

  test('ошибка списка устройств не выглядит как установка и не сохраняет старый телефон', () async {
    state.active = Phone(udid: 'synthetic-phone');
    state.phones = [state.active!];
    state.installed = [
      InstalledApp(name: 'Demo', bundleId: 'test.demo', version: '1'),
    ];
    rpc.handler = (_, _) => throw RpcError(
      code: 'INSTALL_FAILED',
      message: 'failed getting device list: EOF',
    );
    await state.refreshDevices();
    expect(state.bannerError?.code, 'DEVICE_DISCOVERY_FAILED');
    expect(state.active, isNull);
    expect(state.phones, isEmpty);
    expect(state.installed, isEmpty);
    expect(state.job, isNull);
    expect(rpc.paramsFor('install.begin'), isEmpty);
  });

  test(
    'успешная фоновая проверка убирает прошлую ошибку подключения',
    () async {
      rpc.handler = (_, _) => throw RpcError(
        code: 'ENV_MISSING_DEVICE_STACK',
        message: 'failed getting device list: EOF',
      );
      await state.refreshDevices();
      expect(state.bannerError, isNotNull);
      rpc.handler = (_, _) => {'devices': []};
      await state.refreshDevices(quiet: true);
      expect(state.bannerError, isNull);
      expect(state.active, isNull);
    },
  );

  test('проверка устройства не стирает ошибку другой операции', () async {
    rpc.handler = (_, _) =>
        throw RpcError(code: 'DEVICE_DISCOVERY_FAILED', message: 'failed');
    await state.refreshDevices();
    final storeError = RpcError(
      code: 'TRANSIENT_STORE_ERROR',
      message: 'store failure',
    );
    state.bannerError = storeError;
    rpc.handler = (_, _) => {'devices': []};
    await state.refreshDevices();
    expect(state.bannerError, same(storeError));
  });

  testWidgets('ошибка подключения скрывает сырой EOF в обычном режиме', (
    tester,
  ) async {
    for (final code in [
      'ENV_MISSING_DEVICE_STACK',
      'DEVICE_DISCOVERY_FAILED',
    ]) {
      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: ErrorCard(
              state: state,
              code: code,
              message: 'failed getting device list: EOF',
              onRetry: state.refreshDevices,
            ),
          ),
        ),
      );
      expect(find.text('Установка не удалась'), findsNothing);
      expect(find.textContaining('EOF'), findsNothing);
    }
    await tester.pumpWidget(const SizedBox());
  });
}
