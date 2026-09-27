import 'package:file_selector/file_selector.dart';
import 'package:flutter/material.dart';

import '../app_state.dart';
import '../core/models.dart';
import '../theme.dart';
import '../widgets/app_icon.dart';
import '../widgets/confirm_line.dart';
import '../widgets/version_dialog.dart';
import '../widgets/naga_button.dart';
import '../widgets/naga_mascot.dart';
import '../widgets/naga_panel.dart';

class DownloadsScreen extends StatelessWidget {
  const DownloadsScreen({super.key, required this.state});
  final AppState state;

  @override
  Widget build(BuildContext context) {
    final s = state;
    final total = s.library.fold<int>(0, (n, e) => n + e.size);
    return Padding(
      padding: const EdgeInsets.fromLTRB(32, 28, 32, 16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Text('Загрузки', style: Theme.of(context).textTheme.headlineSmall),
              const Spacer(),
              NagaButton(
                label: 'Открыть IPA',
                kind: NagaButtonKind.ghost,
                onPressed: () async {
                  const group = XTypeGroup(label: 'IPA', extensions: ['ipa']);
                  final file = await openFile(acceptedTypeGroups: [group]);
                  if (file == null) return;
                  await s.importIpa(file.path);
                },
              ),
              const SizedBox(width: 8),
              if (s.core.ipaDir.isNotEmpty)
                NagaButton(
                  label: 'Открыть папку',
                  kind: NagaButtonKind.ghost,
                  onPressed: () => s.openFolder(s.core.ipaDir),
                ),
            ],
          ),
          const SizedBox(height: 6),
          Text(
            s.library.isEmpty ? 'Сюда попадут скачанные пакеты. Их можно ставить без интернета.' : 'Занято ${formatBytes(total)}',
            style: const TextStyle(color: NagaColors.muted, fontSize: 13),
          ),
          const SizedBox(height: 14),
          Expanded(
            child: s.library.isEmpty
                ? const NagaEmpty(
                    mascot: NagaMascot(pose: NagaPose.empty, height: 180),
                    text: 'Пока пусто',
                  )
                : ListView.separated(
                    itemCount: s.library.length,
                    separatorBuilder: (_, _) => const SizedBox(height: 10),
                    itemBuilder: (context, i) {
                      final item = s.library[i];
                      return NagaPanel(
                        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
                        child: Row(
                          children: [
                            AppGlyph(
                              app: CatalogApp(
                                name: item.title,
                                bundleId: item.bundleId,
                                appId: item.appId,
                                iconPath: item.iconPath,
                              ),
                              size: 48,
                            ),
                            const SizedBox(width: 12),
                            Expanded(
                              child: Column(
                                crossAxisAlignment: CrossAxisAlignment.start,
                                children: [
                                  Text(item.title, style: const TextStyle(fontWeight: FontWeight.w700)),
                                  Text(
                                    [
                                      if (item.version.isNotEmpty) item.version,
                                      if (item.size > 0) formatBytes(item.size),
                                      if (item.modified.isNotEmpty) formatDate(item.modified),
                                    ].join(' · '),
                                    style: const TextStyle(fontSize: 12, color: NagaColors.muted),
                                  ),
                                ],
                              ),
                            ),
                            NagaButton(
                              label: 'Установить',
                              onPressed: s.active == null
                                ? null
                                : () async {
                                    final foreign = await s.restoreFromLibrary(item, confirm: (m) => confirmLine(context, m));
                                    if (foreign != null && context.mounted) {
                                      await showVersionDialog(context, s, foreign);
                                    }
                                  },
                            ),
                            const SizedBox(width: 8),
                            IconButton(
                              tooltip: 'Удалить',
                              onPressed: () async {
                                final ok = await showDialog<bool>(
                                  context: context,
                                  barrierColor: NagaColors.ice.withValues(alpha: 0.72),
                                  builder: (ctx) => Dialog(
                                    backgroundColor: Colors.transparent,
                                    child: NagaPanel(
                                      padding: const EdgeInsets.all(22),
                                      child: SizedBox(
                                        width: 360,
                                        child: Column(
                                          mainAxisSize: MainAxisSize.min,
                                          crossAxisAlignment: CrossAxisAlignment.start,
                                          children: [
                                            const Text('Удалить пакет?', style: TextStyle(fontWeight: FontWeight.w700, fontSize: 18)),
                                            const SizedBox(height: 8),
                                            Text(item.fileName),
                                            const SizedBox(height: 18),
                                            Row(
                                              mainAxisAlignment: MainAxisAlignment.end,
                                              children: [
                                                NagaButton(label: 'Нет', kind: NagaButtonKind.ghost, onPressed: () => Navigator.pop(ctx, false)),
                                                const SizedBox(width: 8),
                                                NagaButton(label: 'Удалить', onPressed: () => Navigator.pop(ctx, true)),
                                              ],
                                            ),
                                          ],
                                        ),
                                      ),
                                    ),
                                  ),
                                );
                                if (ok == true) await s.removeDownload(item);
                              },
                              icon: const Icon(Icons.delete_outline),
                            ),
                          ],
                        ),
                      );
                    },
                  ),
          ),
        ],
      ),
    );
  }
}
