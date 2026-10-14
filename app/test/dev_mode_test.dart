import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:naga_restore/app_state.dart';
import 'package:naga_restore/core/models.dart';
import 'package:naga_restore/core/rpc_client.dart';
import 'package:naga_restore/main.dart';
import 'package:naga_restore/widgets/error_card.dart';

void main() {
  testWidgets('без режима разработчика нет журнала и UDID', (tester) async {
    await tester.binding.setSurfaceSize(const Size(1280, 800));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final state = AppState(RpcClient());
    state.devMode = false;
    state.active = Phone(udid: '00008030-001A0D123456789A', model: 'iPhone 12', productVersion: '18.6');
    await tester.pumpWidget(NagaRestoreApp(state: state));
    expect(find.text('Журнал'), findsNothing);
    expect(find.text('00008030-001A0D123456789A'), findsNothing);
    expect(find.text('NAGA'), findsWidgets);
  });

  testWidgets('режим разработчика показывает журнал и UDID', (tester) async {
    await tester.binding.setSurfaceSize(const Size(1280, 800));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final state = AppState(RpcClient());
    state.devMode = true;
    state.logOpen = true;
    state.active = Phone(udid: '00008030-001A0D123456789A', model: 'iPhone 12', productVersion: '18.6');
    await tester.pumpWidget(NagaRestoreApp(state: state));
    expect(find.text('Журнал'), findsOneWidget);
    expect(find.textContaining('00008030-001A0D123456789A'), findsWidgets);
  });

  testWidgets('карточка ошибки прячет сырой вывод без devMode', (tester) async {
    final state = AppState(RpcClient());
    state.devMode = false;
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: ErrorCard(
            state: state,
            code: 'TRANSIENT_STORE_ERROR',
            message: 'fail',
            raw: 'external_version_id=887160195 secret=abc',
          ),
        ),
      ),
    );
    expect(find.textContaining('external_version_id'), findsNothing);
    expect(find.text('Подробности'), findsNothing);
  });

  testWidgets('нет покупки без повтора и без сырого лога', (tester) async {
    final state = AppState(RpcClient());
    state.devMode = true;
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: ErrorCard(
            state: state,
            code: 'APP_NOT_OWNED',
            message: 'у этого Apple Account нет лицензии на приложение',
            raw: '[[2mDEBUG] connecting to 17.156.128.11:443',
            onRetry: () {},
            onLogin: () {},
          ),
        ),
      ),
    );
    expect(find.text('Apple не подтвердила покупку'), findsOneWidget);
    expect(find.text('Повторить'), findsNothing);
    expect(find.text('Нет лицензии'), findsNothing);
    expect(find.textContaining('connecting to'), findsNothing);
    expect(find.text('у этого Apple Account нет лицензии на приложение'), findsNothing);
    expect(find.text('Войти в другой аккаунт'), findsOneWidget);
    expect(find.text('Скопировать журнал'), findsOneWidget);
  });
}
