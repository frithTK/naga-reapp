import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:naga_restore/app_state.dart';
import 'package:naga_restore/core/models.dart';
import 'package:naga_restore/core/rpc_client.dart';
import 'package:naga_restore/screens/apps_screen.dart';

import 'support/fake_rpc.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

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

  test('Discord и Дискорд находятся при пустом ответе магазина', () async {
    await state.loadGoneCatalog();
    rpc.handler = (_, _) => {'results': []};
    for (final query in ['Discord', 'дИскОрД']) {
      await state.lookup(query);
      expect(state.storeHits.single.appId, 985746746);
      expect(state.storeHits.single.bundleId, 'com.hammerandchisel.discord');
    }
  });

  test('ошибка сети оставляет найденное в каталоге приложение', () async {
    await state.loadGoneCatalog();
    rpc.handler = (_, _) => throw RpcError(
      code: 'TRANSIENT_STORE_ERROR',
      message: 'connection timeout',
    );
    await state.lookup('Дискорд');
    expect(state.storeHits.single.appId, 985746746);
    expect(state.bannerError?.code, 'TRANSIENT_STORE_ERROR');
    expect(state.searchBusy, isFalse);
  });

  test('совпадение по ID объединяет каталог и магазин без дубля', () async {
    await state.loadGoneCatalog();
    rpc.handler = (_, _) => {
      'results': [
        {
          'name': 'Discord - Talk, Play, Hang Out',
          'app_id': 985746746,
          'bundle_id': 'com.hammerandchisel.discord',
          'version': '349.0',
          'price_known': false,
        },
        {'name': 'invalid entry', 'app_id': 0},
      ],
    };
    await state.lookup('Discord');
    expect(state.storeHits, hasLength(1));
    expect(state.storeHits.single.appId, 985746746);
    expect(state.storeHits.single.version, '349.0');
    expect(state.storeHits.single.priceKnown, isFalse);
  });

  test('ответ предыдущего поиска не заменяет новый', () async {
    final first = Completer<Map<String, dynamic>>();
    final second = Completer<Map<String, dynamic>>();
    rpc.handler = (_, params) =>
        params['query'] == 'first' ? first.future : second.future;
    final oldRequest = state.lookup('first');
    final newRequest = state.lookup('second');
    first.complete({
      'results': [
        {'name': 'First', 'app_id': 11},
      ],
    });
    await oldRequest;
    expect(state.searchBusy, isTrue);
    expect(state.storeHits, isEmpty);
    second.complete({
      'results': [
        {'name': 'Second', 'app_id': 22},
      ],
    });
    await newRequest;
    expect(state.searchQuery, 'second');
    expect(state.storeHits.single.appId, 22);
    expect(state.searchBusy, isFalse);
  });

  testWidgets('поиск по кнопке и Enter работает из каждой вкладки', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(1280, 800));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    await tester.runAsync(state.loadGoneCatalog);
    rpc.handler = (method, _) =>
        method == 'account.purchases' ? {'message': ''} : {'results': []};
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
    for (final tab in AppsTab.values) {
      state.appsTab = tab;
      state.notifyListeners();
      await tester.pump();
      await tester.enterText(find.byType(TextField), 'Дискорд');
      await tester.tap(find.byTooltip('Найти'));
      await tester.pumpAndSettle();
      expect(state.appsTab, AppsTab.store);
      expect(find.text('Discord'), findsOneWidget);
      state.appsTab = tab;
      state.notifyListeners();
      await tester.pump();
      await tester.testTextInput.receiveAction(TextInputAction.search);
      await tester.pumpAndSettle();
      expect(state.appsTab, AppsTab.store);
    }
    expect(rpc.paramsFor('app.lookup'), hasLength(6));
    await tester.pumpWidget(const SizedBox());
  });
}
