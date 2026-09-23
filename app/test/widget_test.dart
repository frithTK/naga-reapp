import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:naga_restore/app_state.dart';
import 'package:naga_restore/core/rpc_client.dart';
import 'package:naga_restore/main.dart';

void main() {
  testWidgets('окно показывает NAGA и разделы', (tester) async {
    await tester.binding.setSurfaceSize(const Size(1280, 800));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final state = AppState(RpcClient());
    await tester.pumpWidget(NagaRestoreApp(state: state));
    expect(find.text('NAGA'), findsWidgets);
    expect(find.text('REAPP'), findsWidgets);
    expect(find.text('Обзор'), findsWidgets);
    expect(find.text('Приложения'), findsOneWidget);
    expect(find.text('Загрузки'), findsOneWidget);
    expect(find.text('Настройки'), findsOneWidget);
    expect(find.text('Вернуть удалённое'), findsOneWidget);
  });

  testWidgets('узкое окно не прячет CTA', (tester) async {
    await tester.binding.setSurfaceSize(const Size(1040, 640));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final state = AppState(RpcClient());
    await tester.pumpWidget(NagaRestoreApp(state: state));
    expect(find.text('Вернуть удалённое'), findsOneWidget);
    expect(find.text('Откатить версию'), findsOneWidget);
  });
}
