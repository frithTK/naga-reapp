import 'dart:async';

import 'package:naga_restore/core/rpc_client.dart';

typedef RpcHandler = FutureOr<dynamic> Function(String, Map<String, dynamic>);

class FakeRpc extends RpcClient {
  final calls = <({String method, Map<String, dynamic> params})>[];
  final _events = StreamController<RpcEvent>.broadcast(sync: true);
  final _stderr = StreamController<String>.broadcast();
  RpcHandler? handler;
  Map<String, dynamic>? status;
  bool connected = true;
  int starts = 0;

  @override
  Stream<RpcEvent> get events => _events.stream;
  @override
  Stream<String> get stderr => _stderr.stream;
  @override
  bool get isConnected => connected;
  @override
  Future<void> start() async {
    connected = true;
    starts++;
  }

  @override
  Future<void> stop() async {
    connected = false;
  }

  @override
  Future<dynamic> call(String method, [Map<String, dynamic>? params]) async {
    final values = Map<String, dynamic>.of(params ?? {});
    calls.add((method: method, params: values));
    if (handler != null) return await handler!(method, values);
    return reply(method, values);
  }

  dynamic reply(String method, Map<String, dynamic> params) {
    switch (method) {
      case 'install.begin':
        status = installState(params['job_id'] as String, 'created', 1);
        return status;
      case 'install.status':
        if (status == null) {
          throw RpcError(code: 'INSTALL_JOB_NOT_FOUND', message: 'missing');
        }
        return status;
      case 'install.list':
        return {'jobs': []};
      case 'auth.status':
        return {'logged_in': false};
      case 'install.cancel':
        status = {
          ...status!,
          'revision': (status!['revision'] as int) + 1,
          'cancel_requested': true,
        };
        return status;
      case 'downloads.inspect':
        return {'has_sinf': true, 'bundle_id': 'test.selected'};
      case 'app.fit':
        return {'reason': ''};
      case 'device.apps':
        return {'apps': []};
      case 'downloads.list':
        return {'items': [], 'dir': '/test/library'};
      default:
        throw StateError('Unexpected RPC: $method');
    }
  }

  void emit(String event, Map<String, dynamic> params) {
    if (event == 'core.died') connected = false;
    if (event == 'install.state') status = params;
    _events.add(RpcEvent(event, params));
  }

  List<Map<String, dynamic>> paramsFor(String method) =>
      calls.where((c) => c.method == method).map((c) => c.params).toList();

  Future<void> close() async {
    await _events.close();
    await _stderr.close();
  }
}

Map<String, dynamic> installState(
  String id,
  String stage,
  int revision, {
  String generation = 'generation-a',
  String effect = 'none',
  bool durable = true,
  bool cancelRequested = false,
  Map<String, dynamic>? observation,
}) => {
  'job_id': id,
  'stage': stage,
  'revision': revision,
  'generation': generation,
  'effect': effect,
  'durable': durable,
  'cancel_requested': cancelRequested,
  if (stage == 'done') 'result': {'ok': true},
  'observation': ?observation,
};
