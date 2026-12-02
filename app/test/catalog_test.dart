import 'dart:convert';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:naga_restore/core/models.dart';
import 'package:naga_restore/widgets/app_icon.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test('каталог удалённых без stub и без дублей app_id', () async {
    final raw = await rootBundle.loadString('assets/catalog/apps.json');
    final list = jsonDecode(raw) as List;
    expect(list, isNotEmpty);
    expect(list.length, 362);
    final ids = <int>{};
    for (final e in list) {
      final m = e as Map<String, dynamic>;
      final bid = m['bundle_id'] as String? ?? '';
      expect(bid.contains('stub.'), isFalse, reason: bid);
      final id = (m['app_id'] as num).toInt();
      expect(ids.add(id), isTrue, reason: 'дубль $id');
      expect(id, greaterThan(0));
      expect(id, lessThan(9000000000));
    }
  });

  test('original доходит до модели', () async {
    final raw = await rootBundle.loadString('assets/catalog/apps.json');
    final list = jsonDecode(raw) as List;
    CatalogApp? air;
    CatalogApp? yandex;
    for (final e in list) {
      final app = CatalogApp.fromJson(e as Map<String, dynamic>);
      if (app.name.startsWith('Air Pilot Log')) air = app;
      if (app.name == 'Яндекс Музыка') yandex = app;
    }
    expect(air, isNotNull);
    expect(air!.original, 'Т-Банк');
    expect(yandex, isNotNull);
    expect(yandex!.original, 'Я.Музыка');

    final q = 'я.музыка';
    final hits = list.map((e) => CatalogApp.fromJson(e as Map<String, dynamic>)).where((a) {
      return a.name.toLowerCase().contains(q) ||
          a.original.toLowerCase().contains(q) ||
          a.bundleId.toLowerCase().contains(q) ||
          '${a.appId}'.contains(q);
    });
    expect(hits.any((a) => a.name == 'Яндекс Музыка'), isTrue);
  });

  test('mzstatic только со своим хостом', () {
    expect(isMzstaticArtwork('https://is1-ssl.mzstatic.com/image/thumb/x.png'), isTrue);
    expect(isMzstaticArtwork('https://mzstatic.com/x.png'), isTrue);
    expect(isMzstaticArtwork('https://evilmzstatic.com/x.png'), isFalse);
    expect(isMzstaticArtwork('http://is1-ssl.mzstatic.com/x.png'), isFalse);
    expect(isMzstaticArtwork('https://example.com/x.png'), isFalse);
    expect(isMzstaticArtwork(''), isFalse);
  });
}
