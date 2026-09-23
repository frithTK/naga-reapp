import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:path/path.dart' as p;

class RpcError implements Exception {
  RpcError({
    required this.code,
    required this.message,
    this.hint,
    this.retryable = false,
    this.raw,
  });

  final String code;
  final String message;
  final String? hint;
  final bool retryable;
  final String? raw;

  factory RpcError.fromJson(Map<String, dynamic> j) => RpcError(
        code: j['code'] as String? ?? j['Code'] as String? ?? 'INTERNAL',
        message: j['message'] as String? ?? j['Message'] as String? ?? 'ошибка ядра',
        hint: j['hint'] as String? ?? j['Hint'] as String?,
        retryable: j['retryable'] as bool? ?? j['Retryable'] as bool? ?? false,
        raw: j['raw'] as String? ?? j['Raw'] as String?,
      );

  @override
  String toString() => '$code: $message';
}

class RpcEvent {
  RpcEvent(this.name, this.params);
  final String name;
  final Map<String, dynamic> params;
}

class RpcClient {
  Process? _proc;
  int _nextId = 1;
  final _pending = <int, Completer<dynamic>>{};
  final _events = StreamController<RpcEvent>.broadcast();
  final _stderr = StreamController<String>.broadcast();
  bool _intentionalStop = false;

  Stream<RpcEvent> get events => _events.stream;
  Stream<String> get stderr => _stderr.stream;
  bool get isConnected => _proc != null;

  Future<void> start() async {
    await stop();
    _intentionalStop = false;
    final bin = _locateCore();
    _proc = await Process.start(bin, const [], environment: {
      ...Platform.environment,
    });
    _proc!.stdout
        .transform(utf8.decoder)
        .transform(const LineSplitter())
        .listen(_onLine, onDone: _onProcDone, onError: (_) => _onProcDone());
    _proc!.stderr.transform(utf8.decoder).transform(const LineSplitter()).listen((line) {
      _stderr.add(line);
    });
  }

  Future<void> stop() async {
    _intentionalStop = true;
    _failPending(RpcError(code: 'INTERNAL', message: 'ядро остановлено'));
    _proc?.kill();
    _proc = null;
  }

  Future<dynamic> call(String method, [Map<String, dynamic>? params]) async {
    final proc = _proc;
    if (proc == null) {
      throw RpcError(code: 'INTERNAL', message: 'ядро не запущено');
    }
    final id = _nextId++;
    final c = Completer<dynamic>();
    _pending[id] = c;
    final msg = <String, dynamic>{'id': id, 'method': method};
    if (params != null) msg['params'] = params;
    proc.stdin.writeln(jsonEncode(msg));
    return c.future.timeout(const Duration(minutes: 12), onTimeout: () {
      _pending.remove(id);
      throw RpcError(code: 'INTERNAL', message: 'нет ответа от ядра: $method');
    });
  }

  void _onLine(String line) {
    if (line.trim().isEmpty) return;
    Map<String, dynamic> j;
    try {
      j = jsonDecode(line) as Map<String, dynamic>;
    } catch (_) {
      _stderr.add(line);
      return;
    }
    if (j.containsKey('event')) {
      final params = j['params'];
      _events.add(RpcEvent(
        j['event'] as String,
        params is Map<String, dynamic> ? params : <String, dynamic>{},
      ));
      return;
    }
    final id = j['id'];
    final n = id is int ? id : int.tryParse('$id');
    if (n == null) return;
    final c = _pending.remove(n);
    if (c == null) return;
    if (j['ok'] == true) {
      c.complete(j['result']);
    } else {
      final err = j['error'];
      c.completeError(err is Map<String, dynamic>
          ? RpcError.fromJson(err)
          : RpcError(code: 'INTERNAL', message: 'ошибка без тела'));
    }
  }

  void _onProcDone() {
    _failPending(RpcError(
      code: 'INTERNAL',
      message: _intentionalStop
          ? 'ядро остановлено'
          : 'ядро завершилось. Активная загрузка прервана, если она шла.',
    ));
    _proc = null;
    if (!_intentionalStop) {
      _events.add(RpcEvent('core.died', const {}));
    }
  }

  void _failPending(RpcError e) {
    final left = Map<int, Completer<dynamic>>.from(_pending);
    _pending.clear();
    for (final c in left.values) {
      if (!c.isCompleted) c.completeError(e);
    }
  }

  static String _locateCore() {
    for (final key in ['NAGA_CORE', 'RESTORE_CORE']) {
      final env = Platform.environment[key];
      if (env != null && env.isNotEmpty && File(env).existsSync()) return env;
    }
    final exeDir = p.dirname(Platform.resolvedExecutable);
    for (final name in ['naga-core', 'naga-core.exe', 'restore-core', 'restore-core.exe']) {
      final beside = p.join(exeDir, name);
      if (File(beside).existsSync()) return beside;
    }
    final cwd = Directory.current.path;
    for (final rel in [
      p.join(cwd, '..', 'core', 'bin', 'naga-core'),
      p.join(cwd, 'core', 'bin', 'naga-core'),
      p.join(cwd, '..', 'core', 'bin', 'naga-core.exe'),
      p.join(cwd, 'core', 'bin', 'naga-core.exe'),
      p.join(cwd, '..', 'core', 'bin', 'restore-core'),
      p.join(cwd, 'core', 'bin', 'restore-core'),
      p.join(cwd, 'naga-core.exe'),
      p.join(cwd, 'naga-core'),
    ]) {
      if (File(rel).existsSync()) return p.normalize(rel);
    }
    throw RpcError(
      code: 'INTERNAL',
      message: 'не найден naga-core. Задайте NAGA_CORE или соберите ядро.',
    );
  }
}
