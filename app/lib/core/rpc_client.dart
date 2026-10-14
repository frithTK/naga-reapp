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
  RpcClient({
    this.executable,
    this.arguments = const [],
    this.installTimeout = const Duration(seconds: 10),
    this.shutdownTimeout = const Duration(seconds: 3),
  });

  final String? executable;
  final List<String> arguments;
  final Duration installTimeout;
  final Duration shutdownTimeout;
  Process? _proc;
  int _epoch = 0;
  int _nextId = 1;
  final _pending = <int, Completer<dynamic>>{};
  final _events = StreamController<RpcEvent>.broadcast();
  final _stderr = StreamController<String>.broadcast();

  Stream<RpcEvent> get events => _events.stream;
  Stream<String> get stderr => _stderr.stream;
  bool get isConnected => _proc != null;

  Future<void> start() async {
    await stop();
    final epoch = ++_epoch;
    final bin = executable ?? _locateCore();
    final proc = await Process.start(
      bin,
      arguments,
      environment: {...Platform.environment},
    );
    if (epoch != _epoch) {
      proc.kill();
      return;
    }
    _proc = proc;
    unawaited(
      proc.stdin.done.then<void>(
        (_) {},
        onError: (Object _) => _onProcDone(epoch),
      ),
    );
    proc.stdout
        .transform(utf8.decoder)
        .transform(const LineSplitter())
        .listen(
          (line) {
            if (epoch == _epoch) _onLine(line);
          },
          onDone: () => _onProcDone(epoch),
          onError: (_) => _onProcDone(epoch),
        );
    proc.stderr.transform(utf8.decoder).transform(const LineSplitter()).listen((
      line,
    ) {
      if (epoch == _epoch) _stderr.add(line);
    });
    unawaited(proc.exitCode.then((_) => _onProcDone(epoch)));
  }

  Future<void> stop() async {
    final proc = _proc;
    _proc = null;
    _epoch++;
    _failPending(RpcError(code: 'CORE_EXITED', message: 'ядро остановлено'));
    if (proc == null) return;
    try {
      await proc.stdin.close().timeout(shutdownTimeout);
      await proc.exitCode.timeout(shutdownTimeout);
    } catch (_) {
      proc.kill();
      try {
        await proc.exitCode.timeout(const Duration(seconds: 1));
      } catch (_) {
        proc.kill(ProcessSignal.sigkill);
        await proc.exitCode.timeout(const Duration(seconds: 1));
      }
    }
  }

  Future<dynamic> call(String method, [Map<String, dynamic>? params]) async {
    final proc = _proc;
    if (proc == null) {
      throw RpcError(code: 'CORE_EXITED', message: 'ядро не запущено');
    }
    final id = _nextId++;
    final c = Completer<dynamic>();
    _pending[id] = c;
    final msg = <String, dynamic>{'id': id, 'method': method};
    if (params != null) msg['params'] = params;
    final timeout = method.startsWith('install.') && method != 'install.start'
        ? (method == 'install.reconcile'
              ? const Duration(seconds: 20)
              : installTimeout)
        : const Duration(minutes: 12);
    final response = c.future.timeout(
      timeout,
      onTimeout: () {
        _pending.remove(id);
        throw RpcError(
          code: 'RPC_TIMEOUT',
          message: 'нет ответа от ядра: $method',
        );
      },
    );
    try {
      proc.stdin.writeln(jsonEncode(msg));
    } catch (_) {
      _pending.remove(id);
      c.completeError(
        RpcError(code: 'CORE_EXITED', message: 'связь с ядром прервана'),
      );
    }
    return response;
  }

  void _onLine(String line) {
    if (line.trim().isEmpty) return;
    Map<String, dynamic> j;
    try {
      j = jsonDecode(line) as Map<String, dynamic>;
    } catch (_) {
      _stderr.add('некорректный ответ ядра');
      return;
    }
    if (j.containsKey('event')) {
      final params = j['params'];
      _events.add(
        RpcEvent(
          j['event'] as String,
          params is Map<String, dynamic> ? params : <String, dynamic>{},
        ),
      );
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
      c.completeError(
        err is Map<String, dynamic>
            ? RpcError.fromJson(err)
            : RpcError(code: 'INTERNAL', message: 'ошибка без тела'),
      );
    }
  }

  void _onProcDone(int epoch) {
    if (epoch != _epoch) return;
    _epoch++;
    _failPending(
      RpcError(code: 'CORE_EXITED', message: 'связь с ядром прервана'),
    );
    _proc = null;
    _events.add(RpcEvent('core.died', const {}));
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
