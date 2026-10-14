import 'package:flutter_test/flutter_test.dart';
import 'package:naga_restore/app_state.dart';
import 'package:naga_restore/core/models.dart';

import 'support/fake_rpc.dart';

void main() {
  test(
    'recovery progress stays in download and does not expose native data',
    () async {
      final rpc = FakeRpc();
      final state = AppState(rpc);
      addTearDown(() async {
        state.dispose();
        await rpc.close();
      });
      rpc.handler = (method, params) {
        if (method == 'download.start') return {'job_id': 'download-fixture'};
        return rpc.reply(method, params);
      };
      state.active = Phone(udid: 'synthetic-phone');
      final restored = state.restore(
        CatalogApp(name: 'Fixture', bundleId: 'com.naga.fixture', appId: 42),
        AppVersion(index: 1, externalVersionId: '123'),
      );
      await Future<void>.delayed(Duration.zero);
      for (final stage in ['recovery', 'authorization', 'patch']) {
        rpc.emit('download.stage', {
          'job': 'download-fixture',
          'stage': stage,
          'message': 'synthetic-private-token',
        });
        expect(state.job!.stage, JobStage.downloading);
        expect(state.job!.message, isNot(contains('synthetic-private-token')));
        expect(rpc.paramsFor('install.begin'), isEmpty);
      }
      expect(state.job!.message, 'Собираем пакет с лицензией Apple');
      rpc.emit('download.failed', {
        'job': 'download-fixture',
        'error': {'code': 'STORE_TERMS_REQUIRED', 'message': 'terms required'},
      });
      await restored;
      expect(state.job!.stage, JobStage.failed);
      expect(state.job!.error!.code, 'STORE_TERMS_REQUIRED');
      expect(rpc.paramsFor('install.begin'), isEmpty);
      rpc.emit('download.stage', {
        'job': 'another-job',
        'stage': 'authorization',
      });
      expect(state.job!.message, 'Собираем пакет с лицензией Apple');
    },
  );
}
