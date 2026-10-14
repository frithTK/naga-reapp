import 'package:flutter/material.dart';

import '../app_state.dart';
import '../core/models.dart';
import '../theme.dart';
import '../widgets/app_icon.dart';
import '../widgets/auth_dialog.dart';
import '../widgets/error_card.dart';
import '../widgets/confirm_line.dart';
import '../widgets/version_dialog.dart';
import '../widgets/naga_button.dart';
import '../widgets/naga_lockup.dart';
import '../widgets/naga_mascot.dart';
import '../widgets/naga_panel.dart';

class OverviewScreen extends StatelessWidget {
  const OverviewScreen({super.key, required this.state});
  final AppState state;

  @override
  Widget build(BuildContext context) {
    final s = state;
    return LayoutBuilder(
      builder: (context, box) {
        final wide = box.maxWidth >= 860;
        return Padding(
          padding: const EdgeInsets.fromLTRB(32, 28, 32, 20),
          child: ListView(
            children: [
              Semantics(label: 'Обзор', child: const SizedBox.shrink()),
              if (s.bannerError != null &&
                  (s.bannerError!.code == 'ENV_MISSING_DEVICE_STACK' || s.bannerError!.code == 'DEVICE_DISCOVERY_FAILED'))
                Padding(
                  padding: const EdgeInsets.only(bottom: 16),
                  child: ErrorCard(
                    state: s,
                    code: s.bannerError!.code,
                    message: s.devMode ? (s.bannerError!.hint ?? s.bannerError!.message) : s.bannerError!.message,
                    raw: s.bannerError!.raw,
                    onRetry: s.refreshDevices,
                    onLogin: () => showAuthDialog(context, s),
                  ),
                ),
              wide
                  ? Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Flexible(
                          flex: 4,
                          child: const NagaMascot(pose: NagaPose.hero, height: 280),
                        ),
                        const SizedBox(width: 28),
                        Expanded(flex: 5, child: _HeroCopy(hint: _hint(s), onGone: () => _go(context, s, AppsTab.gone), onPhone: () => _go(context, s, AppsTab.phone))),
                      ],
                    )
                  : Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        const NagaMascot(pose: NagaPose.hero, height: 200),
                        const SizedBox(height: 16),
                        _HeroCopy(hint: _hint(s), onGone: () => _go(context, s, AppsTab.gone), onPhone: () => _go(context, s, AppsTab.phone)),
                      ],
                    ),
              const SizedBox(height: 32),
              _Readiness(state: s),
              if (s.library.isNotEmpty) ...[
                const SizedBox(height: 32),
                const Text('Последнее', style: TextStyle(fontWeight: FontWeight.w700, fontSize: 16)),
                const SizedBox(height: 14),
                for (final item in s.library.take(3))
                  Padding(
                    padding: const EdgeInsets.only(bottom: 10),
                    child: NagaPanel(
                      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
                      child: Row(
                        children: [
                          AppGlyph(
                            app: CatalogApp(name: item.title, bundleId: item.bundleId,
                              appId: item.appId, iconPath: item.iconPath),
                            size: 44,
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
                                  ].join(' · '),
                                  style: const TextStyle(fontSize: 12, color: NagaColors.muted),
                                ),
                              ],
                            ),
                          ),
                          NagaButton(
                            label: 'Установить снова',
                            kind: NagaButtonKind.ghost,
                            onPressed: s.active == null
                            ? null
                            : () async {
                                final foreign = await s.restoreFromLibrary(item, confirm: (m) => confirmLine(context, m));
                                if (foreign != null && context.mounted) {
                                  await showVersionDialog(context, s, foreign);
                                }
                              },
                          ),
                        ],
                      ),
                    ),
                  ),
              ],
            ],
          ),
        );
      },
    );
  }

  String _hint(AppState s) {
    if (!s.hasPhone) return 'Сначала подключите телефон';
    if (!s.hasAccount) return 'Сначала войдите в Apple ID';
    return '';
  }

  void _go(BuildContext context, AppState s, AppsTab tab) {
    if (!s.hasPhone) {
      s.refreshDevices();
      return;
    }
    if (!s.hasAccount) {
      showAuthDialog(context, s);
      return;
    }
    s.openApps(tab);
  }
}

class _HeroCopy extends StatelessWidget {
  const _HeroCopy({required this.hint, required this.onGone, required this.onPhone});
  final String hint;
  final VoidCallback onGone;
  final VoidCallback onPhone;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const NagaLockup(compact: false),
        const SizedBox(height: 20),
        const Text(
          'Верните приложения, которые Apple уже убрала из магазина — с вашей учётки, на ваш iPhone.',
          style: TextStyle(fontSize: 16, height: 1.5, color: NagaColors.ink),
        ),
        const SizedBox(height: 24),
        Wrap(
          spacing: 12,
          runSpacing: 12,
          children: [
            NagaButton(label: 'Вернуть удалённое', onPressed: onGone),
            NagaButton(label: 'Откатить версию', kind: NagaButtonKind.ghost, onPressed: onPhone),
          ],
        ),
        if (hint.isNotEmpty) ...[
          const SizedBox(height: 12),
          Text(hint, style: const TextStyle(color: NagaColors.muted, fontSize: 13)),
        ],
      ],
    );
  }
}

class _Readiness extends StatelessWidget {
  const _Readiness({required this.state});
  final AppState state;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        _Step(n: 1, label: 'Телефон подключён', done: state.hasPhone, onTap: state.refreshDevices),
        const SizedBox(width: 14),
        _Step(n: 2, label: 'Вход в Apple ID', done: state.hasAccount, onTap: () => showAuthDialog(context, state)),
        const SizedBox(width: 14),
        _Step(n: 3, label: 'Можно ставить', done: state.ready, onTap: state.ready ? null : () {}),
      ],
    );
  }
}

class _Step extends StatelessWidget {
  const _Step({required this.n, required this.label, required this.done, this.onTap});
  final int n;
  final String label;
  final bool done;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    return Expanded(
      child: NagaPanel(
        accent: done,
        onTap: done ? null : onTap,
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 16),
        child: Row(
          children: [
            Container(
              width: 28,
              height: 28,
              alignment: Alignment.center,
              decoration: BoxDecoration(
                color: done ? NagaColors.azureDeep : NagaColors.ice,
                shape: BoxShape.circle,
                boxShadow: done
                    ? [
                        BoxShadow(
                          color: NagaColors.azureDeep.withValues(alpha: 0.28),
                          blurRadius: 10,
                          offset: const Offset(0, 4),
                        ),
                      ]
                    : null,
              ),
              child: done
                  ? const Icon(Icons.check, size: 15, color: Colors.white)
                  : Text('$n', style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w700)),
            ),
            const SizedBox(width: 10),
            Expanded(
              child: Text(label, style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w700, height: 1.25)),
            ),
          ],
        ),
      ),
    );
  }
}
