import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:naga_restore/app_state.dart';
import 'package:naga_restore/core/models.dart';
import 'package:naga_restore/core/rpc_client.dart';

import 'support/fake_rpc.dart';

final phoneA = Phone(
  udid: 'test-phone-a',
  model: 'iPhone A',
  productVersion: '18.0',
);
final phoneB = Phone(udid: 'test-phone-b', model: 'iPhone B', network: true);
final selected = DownloadItem(
  path: '/test/library/selected.ipa',
  fileName: 'selected.ipa',
  bundleId: 'test.selected',
  version: '1.2',
);
final app = CatalogApp(name: 'Test app', bundleId: 'test.selected', appId: 123);

void main() {
  late FakeRpc rpc;
  late AppState state;
  setUp(() {
    rpc = FakeRpc();
    state = AppState(rpc, installPollInterval: const Duration(hours: 1));
    state.active = phoneA;
  });
  tearDown(() async {
    state.dispose();
    await rpc.close();
  });

  test(
    'imported appId=0 installs the exact file; preflight freezes phone',
    () async {
      final fit = Completer<dynamic>();
      rpc.handler = (m, p) => m == 'app.fit' ? fit.future : rpc.reply(m, p);
      final task = state.restoreFromLibrary(selected);
      expect(state.job!.path, selected.path);
      expect(state.job!.phone, same(phoneA));
      state.active = phoneB;
      state.library = [
        DownloadItem(path: '/test/library/other.ipa', fileName: 'other.ipa'),
      ];
      state.active =
          null; // Disappearance must not reroute the captured target.
      fit.complete({'reason': ''});
      await task;
      expect(rpc.paramsFor('app.fit').single, {
        'udid': phoneA.udid,
        'ipa_path': selected.path,
        'transport': 'usb',
      });
      final begin = rpc.paramsFor('install.begin').single;
      expect(begin['ipa_path'], selected.path);
      expect(begin['udid'], phoneA.udid);
      expect(begin['transport'], 'usb');
      expect(begin['job_id'], matches(RegExp(r'^[a-f0-9]{32}$')));
      expect(rpc.paramsFor('download.start'), isEmpty);
      expect(rpc.paramsFor('install.start'), isEmpty);
      expect(state.job!.stage, JobStage.installing);
    },
  );

  test('library duplicates do not replace chosen file during inspection and confirmation', () async {
    final inspect = Completer<dynamic>();
    final confirm = Completer<bool>();
    final item = DownloadItem(
      path: selected.path,
      fileName: selected.fileName,
      appId: 123,
      bundleId: selected.bundleId,
      version: selected.version,
      versionId: '42',
    );
    state.library = [
      DownloadItem(
        path: '/test/library/wrong.ipa',
        fileName: 'wrong.ipa',
        appId: 123,
        versionId: '42',
      ),
      item,
    ];
    rpc.handler = (m, p) {
      if (m == 'downloads.inspect') return inspect.future;
      if (m == 'device.apps') {
        return {
          'apps': [
            {'bundle_id': item.bundleId},
          ],
        };
      }
      return rpc.reply(m, p);
    };
    final task = state.restoreFromLibrary(item, confirm: (_) => confirm.future);
    state.active = phoneB;
    inspect.complete({'has_sinf': true, 'bundle_id': item.bundleId});
    await Future<void>.delayed(Duration.zero);
    confirm.complete(true);
    await task;
    expect(rpc.paramsFor('device.apps').single['udid'], phoneA.udid);
    expect(rpc.paramsFor('install.begin').single['ipa_path'], item.path);
    expect(rpc.paramsFor('install.begin').single['udid'], phoneA.udid);
    expect(
      state.installed,
      isEmpty,
    ); // Result for A must not populate B's card.
  });

  test(
    'download binds early completion by ID and freezes version and target',
    () async {
      final start = Completer<dynamic>();
      rpc.handler = (m, p) =>
          m == 'download.start' ? start.future : rpc.reply(m, p);
      final version = AppVersion(
        index: 0,
        externalVersionId: '42',
        metaLabel: '1.2',
      );
      final task = state.restore(app, version);
      version.metaLabel = '9.9';
      state.active = phoneB;
      state.selectedApp = CatalogApp(
        name: 'Other',
        bundleId: 'test.other',
        appId: 456,
      );
      rpc.emit('download.done', {
        'job': 'foreign-download',
        'path': '/test/library/wrong.ipa',
      });
      rpc.emit('download.done', {
        'job': 'download-owned',
        'path': selected.path,
      });
      start.complete({'job_id': 'download-owned'});
      await task;
      expect(state.job!.version.metaLabel, '1.2');
      expect(state.job!.transport, 'usb');
      expect(rpc.paramsFor('download.start').single['expect_version'], '1.2');
      expect(rpc.paramsFor('install.begin').single['udid'], phoneA.udid);
      expect(rpc.paramsFor('install.begin').single['ipa_path'], selected.path);
      expect(state.job!.downloadJobId, 'download-owned');
      expect(state.job!.installJobId, isNot('download-owned'));
      rpc.emit('download.failed', {
        'job': 'download-owned',
        'error': {'code': 'INTERNAL'},
      });
      expect(state.job!.stage, JobStage.installing);
    },
  );

  test(
    'foreign, stale and previous generation events cannot change status',
    () async {
      await state.restoreFromLibrary(selected);
      final id = state.job!.installJobId;
      rpc.emit(
        'install.state',
        installState('foreign-job', 'done', 999, effect: 'confirmed'),
      );
      rpc.emit(
        'install.state',
        installState(
          id,
          'done',
          999,
          generation: 'foreign-generation',
          effect: 'confirmed',
        ),
      );
      expect(state.job!.stage, JobStage.installing);
      rpc.emit(
        'install.state',
        installState(id, 'installing', 5, effect: 'intent'),
      );
      rpc.emit('install.state', installState(id, 'cancelled', 4));
      expect(state.job!.stage, JobStage.installing);
      expect(state.job!.installStatus!.revision, 5);
      rpc.emit(
        'install.state',
        installState(id, 'done', 6, effect: 'confirmed'),
      );
      rpc.emit(
        'install.state',
        installState(id, 'installing', 7, effect: 'intent'),
      );
      expect(state.job!.stage, JobStage.done);
    },
  );

  test('terminal event before Begin ack survives older ack', () async {
    final ack = Completer<dynamic>();
    rpc.handler = (m, p) {
      if (m == 'install.begin') {
        rpc.emit(
          'install.state',
          installState(p['job_id'] as String, 'done', 8, effect: 'confirmed'),
        );
        return ack.future;
      }
      return rpc.reply(m, p);
    };
    final task = state.restoreFromLibrary(selected);
    await Future<void>.delayed(Duration.zero);
    final id = state.job!.installJobId;
    expect(state.job!.stage, JobStage.done);
    ack.complete(installState(id, 'created', 1));
    await task;
    expect(state.job!.stage, JobStage.done);
    expect(state.job!.installStatus!.revision, 8);
  });

  test(
    'lost Begin ack checks original ID once without repeating install',
    () async {
      rpc.handler = (m, p) {
        if (m == 'install.begin') {
          rpc.status = installState(
            p['job_id'] as String,
            'done',
            8,
            effect: 'confirmed',
          );
          throw RpcError(code: 'RPC_TIMEOUT', message: 'lost ack');
        }
        return rpc.reply(m, p);
      };
      await state.restoreFromLibrary(selected);
      expect(state.job!.stage, JobStage.done);
      expect(rpc.paramsFor('install.begin'), hasLength(1));
      expect(
        rpc.paramsFor('install.status').single['job_id'],
        state.job!.installJobId,
      );
    },
  );

  test('unknown Begin remains blocked; explicit request retry uses same ID and params', () async {
    var fail = true;
    rpc.handler = (m, p) {
      if (m == 'install.begin' && fail) {
        throw RpcError(code: 'RPC_TIMEOUT', message: 'lost ack');
      }
      return rpc.reply(m, p);
    };
    await state.restoreFromLibrary(selected);
    final j = state.job!;
    expect(j.stage, JobStage.interrupted);
    expect(j.requestMissing, isTrue);
    state.dismissJob();
    await state.restoreFromLibrary(selected);
    expect(state.job, same(j));
    expect(rpc.paramsFor('install.begin'), hasLength(1));
    state.active = phoneB;
    fail = false;
    await state.repeatInstallRequest();
    expect(
      rpc.paramsFor('install.begin')[1],
      rpc.paramsFor('install.begin')[0],
    );
    expect(state.job!.stage, JobStage.installing);
  });

  test(
    'cancel ack waits for terminal state and calls install.cancel only',
    () async {
      await state.restoreFromLibrary(selected);
      await state.cancelInstall();
      expect(state.job!.cancelling, isTrue);
      expect(state.job!.stage, JobStage.installing);
      expect(
        rpc.paramsFor('install.cancel').single['job_id'],
        state.job!.installJobId,
      );
      expect(rpc.paramsFor('download.cancel'), isEmpty);
      state.dismissJob();
      expect(state.job, isNotNull);
      rpc.emit(
        'install.state',
        installState(
          state.job!.installJobId,
          'cancelled',
          3,
          cancelRequested: true,
        ),
      );
      expect(state.job!.stage, JobStage.cancelled);
      state.dismissJob();
      expect(state.job, isNull);
    },
  );

  test(
    'cancel while Begin pending is delivered after ack; confirmed success wins',
    () async {
      final ack = Completer<dynamic>();
      rpc.handler = (m, p) =>
          m == 'install.begin' ? ack.future : rpc.reply(m, p);
      final task = state.restoreFromLibrary(selected);
      await Future<void>.delayed(Duration.zero);
      await state.cancelInstall();
      expect(rpc.paramsFor('install.cancel'), isEmpty);
      final id = state.job!.installJobId;
      rpc.status = installState(id, 'installing', 5, effect: 'intent');
      ack.complete(rpc.status);
      await task;
      await Future<void>.delayed(Duration.zero);
      expect(rpc.paramsFor('install.cancel'), hasLength(1));
      rpc.emit(
        'install.state',
        installState(id, 'done', 7, effect: 'confirmed', cancelRequested: true),
      );
      expect(state.job!.stage, JobStage.done);
    },
  );

  test('core restart reconciles read-only; matching version is not install success', () async {
    await state.restoreFromLibrary(selected);
    final j = state.job!;
    rpc.emit('core.died', {});
    expect(j.stage, JobStage.interrupted);
    rpc.status = installState(
      j.installJobId,
      'interrupted',
      5,
      generation: 'generation-b',
      effect: 'intent',
    );
    rpc.handler = (m, p) {
      if (m == 'install.reconcile') {
        return installState(
          j.installJobId,
          'interrupted',
          6,
          generation: 'generation-b',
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
    state.active = phoneB;
    await state.checkInstallResult();
    expect(rpc.starts, 1);
    expect(j.stage, JobStage.interrupted);
    expect(j.reconciled, isTrue);
    expect(j.installStatus!.generation, 'generation-b');
    expect(rpc.paramsFor('install.begin'), hasLength(1));
    expect(rpc.paramsFor('install.reconcile').single['job_id'], j.installJobId);
    rpc.emit(
      'install.state',
      installState(j.installJobId, 'done', 999, effect: 'confirmed'),
    );
    expect(j.stage, JobStage.interrupted);
    await state.retryJob(); // Explicit new intent after reconciliation.
    expect(rpc.paramsFor('install.begin'), hasLength(2));
    expect(rpc.paramsFor('install.begin')[1]['job_id'], isNot(j.installJobId));
    expect(rpc.paramsFor('install.begin')[1]['udid'], phoneA.udid);
    expect(rpc.paramsFor('install.begin')[1]['ipa_path'], selected.path);
  });

  test('undurable or unconfirmed done never shows success', () async {
    await state.restoreFromLibrary(selected);
    final id = state.job!.installJobId;
    rpc.emit(
      'install.state',
      installState(id, 'done', 2, effect: 'confirmed', durable: false),
    );
    expect(state.job!.stage, JobStage.interrupted);
    expect(state.job!.canLeave, isFalse);
  });

  test('incompatible library file fails before install or download', () async {
    rpc.handler = (m, p) =>
        m == 'app.fit' ? {'reason': 'Requires newer iOS'} : rpc.reply(m, p);
    await state.restoreFromLibrary(selected);
    expect(state.job!.stage, JobStage.failed);
    expect(rpc.paramsFor('install.begin'), isEmpty);
    expect(rpc.paramsFor('download.start'), isEmpty);
  });

  test('polling status recovers missing terminal event', () async {
    state.dispose();
    state = AppState(
      rpc,
      installPollInterval: const Duration(milliseconds: 10),
    );
    state.active = phoneA;
    await state.restoreFromLibrary(selected);
    rpc.status = installState(
      state.job!.installJobId,
      'done',
      8,
      effect: 'confirmed',
    );
    await Future<void>.delayed(const Duration(milliseconds: 40));
    expect(state.job!.stage, JobStage.done);
    expect(rpc.paramsFor('install.status'), isNotEmpty);
    expect(rpc.paramsFor('install.begin'), hasLength(1));
  });

  test(
    'new window restores unresolved journal task without issuing Begin',
    () async {
      rpc.status = installState(
        'previous-window-job',
        'interrupted',
        9,
        effect: 'intent',
      );
      rpc.handler = (m, p) {
        if (m == 'install.list') {
          return {
            'jobs': [rpc.status],
          };
        }
        if (m == 'install.reconcile') {
          rpc.status = installState(
            'previous-window-job',
            'interrupted',
            10,
            effect: 'intent',
            observation: {'present': false, 'matches_expected': false},
          );
          return rpc.status;
        }
        return rpc.reply(m, p);
      };
      await state.recoverInstallJobs();
      final j = state.job!;
      expect(j.recovered, isTrue);
      expect(j.installJobId, 'previous-window-job');
      await state.retryJob();
      expect(rpc.paramsFor('install.begin'), isEmpty);
      await state.checkInstallResult();
      expect(j.reconciled, isTrue);
      expect(j.stage, JobStage.interrupted);
      expect(
        rpc.paramsFor('install.reconcile').single['job_id'],
        j.installJobId,
      );
      state.dismissJob();
      await Future<void>.delayed(Duration.zero);
      expect(state.job, isNull);
      expect(rpc.paramsFor('install.begin'), isEmpty);
    },
  );

  test(
    'late preflight result for A does not overwrite selected phone B apps',
    () async {
      final apps = Completer<dynamic>();
      rpc.handler = (m, p) =>
          m == 'device.apps' ? apps.future : rpc.reply(m, p);
      final refresh = state.refreshInstalled();
      state.active = phoneB;
      state.installed = [
        InstalledApp(name: 'B only', bundleId: 'test.b', version: '1'),
      ];
      apps.complete({
        'apps': [
          {'name': 'A only', 'bundle_id': 'test.a'},
        ],
      });
      await refresh;
      expect(state.installed.single.bundleId, 'test.b');
    },
  );

  test(
    'network task keeps network params after the phone appears on USB',
    () async {
      final fit = Completer<dynamic>();
      rpc.handler = (m, p) => m == 'app.fit' ? fit.future : rpc.reply(m, p);
      state.active = phoneB;
      final task = state.restoreFromLibrary(selected);
      state.active = Phone(
        udid: phoneB.udid,
        model: phoneB.model,
        network: false,
      );
      fit.complete({'reason': ''});
      await task;
      expect(rpc.paramsFor('app.fit').single['transport'], 'network');
      expect(rpc.paramsFor('install.begin').single['transport'], 'network');
      expect(rpc.paramsFor('install.begin').single['udid'], phoneB.udid);
      expect(state.job!.transport, 'network');
    },
  );

  test(
    'late Wi-Fi error cannot clear the USB card of the same phone',
    () async {
      final apps = Completer<dynamic>();
      rpc.handler = (m, p) =>
          m == 'device.apps' ? apps.future : rpc.reply(m, p);
      state.active = phoneB;
      final refresh = state.refreshInstalled();
      state.active = Phone(udid: phoneB.udid, network: false);
      state.installed = [
        InstalledApp(name: 'Current', bundleId: 'test.current', version: '1'),
      ];
      apps.completeError(
        RpcError(
          code: 'DEVICE_TRANSPORT_UNAVAILABLE',
          message: 'old network gone',
        ),
      );
      await refresh;
      expect(state.installed.single.bundleId, 'test.current');
      expect(state.phoneAppsNote, isEmpty);
      expect(state.bannerError, isNull);
      expect(rpc.paramsFor('device.apps').single['transport'], 'network');
    },
  );
}
