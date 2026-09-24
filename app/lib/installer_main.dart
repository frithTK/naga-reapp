import 'dart:io';

import 'package:flutter/material.dart';
import 'package:window_manager/window_manager.dart';

import 'theme.dart';
import 'widgets/naga_button.dart';
import 'widgets/naga_lockup.dart';
import 'widgets/naga_mascot.dart';
import 'widgets/naga_panel.dart';

Future<void> main(List<String> args) async {
  WidgetsFlutterBinding.ensureInitialized();
  await windowManager.ensureInitialized();
  const opts = WindowOptions(
    size: Size(880, 560),
    minimumSize: Size(800, 520),
    maximumSize: Size(1020, 680),
    title: 'Naga Reapp',
    center: true,
    backgroundColor: NagaColors.canvas,
  );
  await windowManager.waitUntilReadyToShow(opts, () async {
    await windowManager.show();
    await windowManager.focus();
  });
  final engine = args.isNotEmpty ? args.first : '';
  runApp(NagaSetupApp(enginePath: engine));
}

class NagaSetupApp extends StatelessWidget {
  const NagaSetupApp({super.key, required this.enginePath});
  final String enginePath;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Naga Reapp',
      debugShowCheckedModeBanner: false,
      theme: nagaTheme(),
      home: SetupShell(enginePath: enginePath),
    );
  }
}

enum _Phase { welcome, work, done, error }

class SetupShell extends StatefulWidget {
  const SetupShell({super.key, required this.enginePath});
  final String enginePath;

  @override
  State<SetupShell> createState() => _SetupShellState();
}

class _SetupShellState extends State<SetupShell> {
  _Phase _phase = _Phase.welcome;
  String _status = 'Копируем файлы';
  String _error = '';

  Future<void> _install() async {
    final engine = widget.enginePath;
    if (engine.isEmpty || !File(engine).existsSync()) {
      setState(() {
        _phase = _Phase.error;
        _error = 'Не найден установщик. Запустите NagaReappSetup.exe.';
      });
      return;
    }
    setState(() {
      _phase = _Phase.work;
      _status = 'Копируем файлы и ставим стек Apple USB';
    });
    try {
      final result = await Process.run(
        engine,
        const ['/VERYSILENT', '/NORESTART', '/SUPPRESSMSGBOXES', '/SP-'],
      );
      if (!mounted) return;
      if (result.exitCode != 0) {
        setState(() {
          _phase = _Phase.error;
          _error = 'Установка не закончилась (код ${result.exitCode}).';
        });
        return;
      }
      setState(() => _phase = _Phase.done);
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _phase = _Phase.error;
        _error = 'Не удалось запустить установку.';
      });
    }
  }

  Future<void> _reboot() async {
    await Process.start('shutdown.exe', const ['/r', '/t', '0'], runInShell: false);
  }

  NagaPose get _pose {
    switch (_phase) {
      case _Phase.welcome:
        return NagaPose.hero;
      case _Phase.work:
        return NagaPose.progress;
      case _Phase.done:
        return NagaPose.success;
      case _Phase.error:
        return NagaPose.error;
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: NagaColors.canvas,
      body: Padding(
        padding: const EdgeInsets.fromLTRB(36, 32, 36, 28),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.center,
          children: [
            Flexible(
              flex: 4,
              child: Align(
                alignment: Alignment.centerLeft,
                child: NagaMascot(pose: _pose, height: 280),
              ),
            ),
            const SizedBox(width: 28),
            Expanded(flex: 5, child: _copy()),
          ],
        ),
      ),
    );
  }

  Widget _copy() {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const NagaLockup(compact: false),
        const SizedBox(height: 22),
        ..._phaseBody(),
      ],
    );
  }

  List<Widget> _phaseBody() {
    switch (_phase) {
      case _Phase.welcome:
        return [
          const Text(
            'Клиент вернёт приложения из вашего Apple ID на iPhone по USB.',
            style: TextStyle(fontSize: 16, height: 1.5, color: NagaColors.ink),
          ),
          const SizedBox(height: 16),
          const Text(
            'Войдите своим Apple ID. На телефоне нажмите «Доверять». После установки компьютер нужно перезагрузить — драйвер Apple часто не виден до этого.',
            style: TextStyle(color: NagaColors.muted, height: 1.45, fontSize: 13),
          ),
          const Spacer(),
          NagaButton(label: 'Установить', onPressed: _install),
        ];
      case _Phase.work:
        return [
          Text('Идёт установка', style: nagaDisplay(size: 28)),
          const SizedBox(height: 12),
          Text(
            _status,
            style: const TextStyle(color: NagaColors.muted, height: 1.45, fontSize: 15),
          ),
          const Spacer(),
          const NagaBusy(),
        ];
      case _Phase.done:
        return [
          Text('Готово', style: nagaDisplay(size: 28)),
          const SizedBox(height: 12),
          const Text(
            'Перезагрузите компьютер, чтобы появился драйвер Apple USB.',
            style: TextStyle(fontSize: 16, height: 1.5),
          ),
          const Spacer(),
          Wrap(
            spacing: 12,
            runSpacing: 12,
            children: [
              NagaButton(label: 'Перезагрузить', onPressed: _reboot),
              NagaButton(
                label: 'Позже',
                kind: NagaButtonKind.ghost,
                onPressed: () => windowManager.close(),
              ),
            ],
          ),
        ];
      case _Phase.error:
        return [
          Text('Не установилось', style: nagaDisplay(size: 24)),
          const SizedBox(height: 12),
          Text(_error, style: const TextStyle(fontSize: 15, height: 1.45)),
          const Spacer(),
          NagaButton(label: 'Повторить', onPressed: _install),
        ];
    }
  }
}
