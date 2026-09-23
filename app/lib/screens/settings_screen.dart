import 'package:flutter/material.dart';

import '../app_state.dart';
import '../theme.dart';
import '../widgets/naga_button.dart';
import '../widgets/naga_panel.dart';

class SettingsScreen extends StatelessWidget {
  const SettingsScreen({super.key, required this.state});
  final AppState state;

  @override
  Widget build(BuildContext context) {
    final s = state;
    return Padding(
      padding: const EdgeInsets.fromLTRB(32, 28, 32, 20),
      child: ListView(
        children: [
          Text('Настройки', style: Theme.of(context).textTheme.headlineSmall),
          const SizedBox(height: 18),
          NagaPanel(
            child: Material(
              type: MaterialType.transparency,
              child: SwitchListTile(
                contentPadding: EdgeInsets.zero,
                title: const Text('Спрашивать подтверждение перед установкой'),
                value: s.confirmInstall,
                activeThumbColor: Colors.white,
                activeTrackColor: NagaColors.azureDeep,
                onChanged: s.setConfirmInstall,
              ),
            ),
          ),
          const SizedBox(height: 14),
          NagaPanel(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                const Text('Папки', style: TextStyle(fontWeight: FontWeight.w700)),
                const SizedBox(height: 10),
                _folder('Пакеты', s.core.ipaDir, () => s.openFolder(s.core.ipaDir)),
                const SizedBox(height: 8),
                _folder('Логи', s.core.logFile.isEmpty ? s.core.stateDir : s.core.logFile, () {
                  final dir = s.core.logFile.isEmpty ? s.core.stateDir : s.core.logFile;
                  s.openFolder(dir);
                }),
              ],
            ),
          ),
          const SizedBox(height: 14),
          NagaPanel(
            child: Material(
              type: MaterialType.transparency,
              child: SwitchListTile(
                contentPadding: EdgeInsets.zero,
                title: const Text('Режим разработчика'),
                subtitle: const Text('Показывать журнал, UDID, ответы Apple и слоты из accounts.env'),
                value: s.devMode,
                activeThumbColor: Colors.white,
                activeTrackColor: NagaColors.azureDeep,
                onChanged: s.setDevMode,
              ),
            ),
          ),
          const SizedBox(height: 20),
          Text(
            'Naga Reapp ${s.core.version}  ·  ipatool ${s.core.ipatool}  ·  go-ios ${s.core.ios}',
            style: const TextStyle(color: NagaColors.muted, fontSize: 12),
          ),
        ],
      ),
    );
  }

  Widget _folder(String title, String path, VoidCallback open) {
    return Row(
      children: [
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(title, style: const TextStyle(fontWeight: FontWeight.w700)),
              Text(path.isEmpty ? 'ещё нет' : path, style: const TextStyle(fontSize: 12, color: NagaColors.muted)),
            ],
          ),
        ),
        NagaButton(label: 'Открыть', kind: NagaButtonKind.ghost, onPressed: path.isEmpty ? null : open),
      ],
    );
  }
}
