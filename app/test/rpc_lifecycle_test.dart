import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:naga_restore/core/rpc_client.dart';

const scriptBody = r'''
import json, os, signal, sys, threading, time

lock = threading.Lock()
def reply(req):
    with lock:
        print(json.dumps({'id': req['id'], 'ok': True, 'result':
            {'job_id': req.get('params', {}).get('job_id', ''), 'stage': 'created'}}), flush=True)

for line in sys.stdin:
    req = json.loads(line)
    if req['method'] == 'exit':
        sys.exit(0)
    if req['method'] == 'stall':
        signal.signal(signal.SIGTERM, signal.SIG_IGN)
        print(json.dumps({'event': 'stalled', 'params': {'pid': os.getpid()}}), flush=True)
        while True:
            time.sleep(1)
    if req['method'] == 'install.begin':
        threading.Timer(0.2, reply, args=(req,)).start()
    else:
        reply(req)
with open(sys.argv[1], 'w') as out:
    out.write('EOF')
''';

void main() {
  late Directory dir;
  late RpcClient rpc;
  late File eof;
  setUp(() async {
    dir = await Directory.systemTemp.createTemp('naga-rpc-test-');
    final script = File('${dir.path}/core.py');
    await script.writeAsString(scriptBody);
    eof = File('${dir.path}/eof.txt');
    rpc = RpcClient(
      executable: '/usr/bin/python3',
      arguments: [script.path, eof.path],
      installTimeout: const Duration(milliseconds: 80),
      shutdownTimeout: const Duration(milliseconds: 200),
    );
    await rpc.start();
  });
  tearDown(() async {
    await rpc.stop();
    await dir.delete(recursive: true);
  });

  test('short Begin timeout leaves status available; late ack cannot consume its reply', () async {
    await expectLater(
      rpc.call('install.begin', {'job_id': 'known-id'}),
      throwsA(isA<RpcError>().having((e) => e.code, 'code', 'RPC_TIMEOUT')),
    );
    expect(
      (await rpc.call('install.status', {'job_id': 'known-id'}))['job_id'],
      'known-id',
    );
    await Future<void>.delayed(const Duration(milliseconds: 250));
    expect(
      (await rpc.call('install.status', {'job_id': 'second-query'}))['job_id'],
      'second-query',
    );
    expect(rpc.isConnected, isTrue);
  }, skip: !Platform.isLinux);

  test(
    'stop sends EOF; callbacks from prior process do not detach restarted core',
    () async {
      final events = <RpcEvent>[];
      final sub = rpc.events.listen(events.add);
      addTearDown(sub.cancel);
      await rpc.stop();
      expect(await eof.readAsString(), 'EOF');
      await rpc.start();
      expect(
        (await rpc.call('install.status', {
          'job_id': 'after-restart',
        }))['job_id'],
        'after-restart',
      );
      await Future<void>.delayed(const Duration(milliseconds: 30));
      expect(rpc.isConnected, isTrue);
      expect(events.where((e) => e.name == 'core.died'), isEmpty);
    },
    skip: !Platform.isLinux,
  );

  test(
    'unexpected process exit fails pending request and emits one core.died',
    () async {
      final events = <RpcEvent>[];
      final sub = rpc.events.listen(events.add);
      addTearDown(sub.cancel);
      await expectLater(
        rpc.call('exit'),
        throwsA(isA<RpcError>().having((e) => e.code, 'code', 'CORE_EXITED')),
      );
      await Future<void>.delayed(const Duration(milliseconds: 30));
      expect(rpc.isConnected, isFalse);
      expect(events.where((e) => e.name == 'core.died'), hasLength(1));
    },
    skip: !Platform.isLinux,
  );

  test('hung core is killed and reaped after EOF grace period', () async {
    final stalled = rpc.events.firstWhere((e) => e.name == 'stalled');
    final pending = rpc.call('stall');
    final failed = expectLater(pending,
        throwsA(isA<RpcError>().having((e) => e.code, 'code', 'CORE_EXITED')));
    final event = await stalled.timeout(const Duration(seconds: 2));
    final pid = event.params['pid'] as int;
    await rpc.stop();
    await failed;
    expect(await Directory('/proc/$pid').exists(), isFalse);
    expect(rpc.isConnected, isFalse);
  }, skip: !Platform.isLinux);
}
