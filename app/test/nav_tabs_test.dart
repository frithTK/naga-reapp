import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:naga_restore/app_state.dart';
import 'package:naga_restore/core/models.dart';
import 'package:naga_restore/core/rpc_client.dart';
import 'package:naga_restore/main.dart';

void main() {
  testWidgets('пункты меню совпадают с тапом', (tester) async {
    await tester.binding.setSurfaceSize(const Size(1280, 800));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final state = AppState(RpcClient());
    await tester.pumpWidget(NagaRestoreApp(state: state));
    await tester.pump();

    Future<void> go(String name, Section want) async {
      await tester.tap(find.byKey(ValueKey('nav-$name')));
      await tester.pump();
      expect(state.section, want);
    }

    await go('apps', Section.apps);
    await go('downloads', Section.downloads);
    await go('settings', Section.settings);
    await go('overview', Section.overview);
  });

  testWidgets('вкладки приложений не сдвигают соседей', (tester) async {
    await tester.binding.setSurfaceSize(const Size(1280, 800));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final state = AppState(RpcClient());
    await tester.pumpWidget(NagaRestoreApp(state: state));
    await tester.pump();
    await tester.tap(find.byKey(const ValueKey('nav-apps')));
    await tester.pump();

    final gone = find.byKey(const ValueKey('tab-Удалённые'));
    final store = find.byKey(const ValueKey('tab-Магазин'));
    final goneAt = tester.getTopLeft(gone);
    final storeAt = tester.getTopLeft(store);

    await tester.tap(gone);
    await tester.pump();
    expect(state.appsTab, AppsTab.gone);

    await tester.tap(store);
    await tester.pump();
    expect(state.appsTab, AppsTab.store);

    await tester.tap(find.byKey(const ValueKey('tab-На телефоне')));
    await tester.pump();
    expect(state.appsTab, AppsTab.phone);
    expect(tester.getTopLeft(gone).dx, closeTo(goneAt.dx, 0.5));
    expect(tester.getTopLeft(store).dx, closeTo(storeAt.dx, 0.5));
  });
}
