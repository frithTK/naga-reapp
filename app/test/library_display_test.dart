import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:naga_restore/app_state.dart';
import 'package:naga_restore/core/models.dart';
import 'package:naga_restore/main.dart';
import 'package:naga_restore/widgets/app_icon.dart';

import 'support/fake_rpc.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test('значок библиотеки используется и в каталоге удалённых', () async {
    final rpc = FakeRpc();
    final state = AppState(rpc);
    await state.loadGoneCatalog();
    rpc.handler = (_, _) => {
      'items': [
        {'file_name': '1023263342_885893942.ipa', 'path': '/test/library/htx.ipa',
         'app_id': 1023263342, 'bundle_id': 'com.huobi.appStoreHuobiSystem',
         'name': 'Huobi', 'version': '11.20.1', 'icon_path': '/test/icons/1023263342.png'}
      ]
    };
    await state.refreshLibrary();
    expect(state.library.single.title, 'Huobi');
    expect(state.gone.singleWhere((a) => a.appId == 1023263342).iconPath, '/test/icons/1023263342.png');
    expect(state.catalog['com.huobi.appStoreHuobiSystem']?.iconPath, '/test/icons/1023263342.png');
    state.dispose();
    await rpc.close();
  });

  testWidgets('Последнее показывает названия и значки приложений', (tester) async {
    await tester.binding.setSurfaceSize(const Size(1280,800));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final rpc = FakeRpc();
    final state = AppState(rpc);
    state.library = [
      DownloadItem(path: '/test/camhi.ipa', fileName: '979100289_887730215.ipa', appId: 979100289,
        name: 'CamHi', bundleId: 'com.naga.camhi', version: '6.2.26'),
      DownloadItem(path: '/test/huobi.ipa', fileName: '1023263342_885893942.ipa', appId: 1023263342,
        name: 'Huobi', bundleId: 'com.huobi.appStoreHuobiSystem', version: '11.20.1'),
    ];
    await tester.pumpWidget(NagaRestoreApp(state: state));
    expect(find.text('CamHi'), findsOneWidget);
    expect(find.text('Huobi'), findsOneWidget);
    expect(find.text('979100289'), findsNothing);
    expect(find.text('1023263342'), findsNothing);
    expect(find.byType(AppGlyph), findsNWidgets(2));
    await tester.pumpWidget(const SizedBox());
    state.dispose();
    await rpc.close();
  });
}
