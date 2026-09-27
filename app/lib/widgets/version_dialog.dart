import 'dart:async';

import 'package:flutter/material.dart';

import '../app_state.dart';
import '../core/ios_ver.dart';
import '../core/models.dart';
import '../core/rpc_client.dart';
import '../theme.dart';
import 'app_icon.dart';
import 'auth_dialog.dart';
import 'error_card.dart';
import 'naga_button.dart';
import 'naga_panel.dart';

Future<void> showVersionDialog(BuildContext context, AppState state, CatalogApp app) async {
  await showDialog(
    context: context,
    barrierColor: NagaColors.ice.withValues(alpha: 0.72),
    builder: (_) => VersionDialog(state: state, app: app),
  );
}

class VersionDialog extends StatefulWidget {
  const VersionDialog({super.key, required this.state, required this.app});
  final AppState state;
  final CatalogApp app;

  @override
  State<VersionDialog> createState() => _VersionDialogState();
}

class _VersionDialogState extends State<VersionDialog> {
  RpcError? _err;
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _err = null;
    });
    try {
      final vers = await widget.state.loadVersions(widget.app);
      if (vers.isNotEmpty) {
        await widget.state.loadMeta(vers.last);
      }
      final os = widget.state.active?.productVersion ?? '';
      if (os.isNotEmpty) {
        unawaited(widget.state.pickCompat(widget.app));
      }
    } on RpcError catch (e) {
      _err = e;
    } catch (e) {
      _err = RpcError(code: 'INTERNAL', message: '$e');
    }
    if (mounted) setState(() => _loading = false);
  }

  @override
  Widget build(BuildContext context) {
    final s = widget.state;
    final vers = s.versions;
    final latest = s.recommended ?? (vers.isEmpty ? null : vers.last);
    final others = vers.length <= 1
        ? const <AppVersion>[]
        : vers.where((v) => latest == null || v.externalVersionId != latest.externalVersionId).toList().reversed.toList();
    final deviceOs = s.active?.productVersion ?? '';

    return ListenableBuilder(
      listenable: s,
      builder: (context, _) {
        final failed = !_loading && _err != null;
        final notPurchased = failed && _err!.code == 'APP_NOT_OWNED';
        return Dialog(
          backgroundColor: Colors.transparent,
          child: NagaPanel(
            padding: const EdgeInsets.all(26),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 480, maxHeight: 560),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Row(
                    children: [
                      AppGlyph(app: widget.app, size: 44),
                      const SizedBox(width: 12),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              widget.app.name.isEmpty ? 'Версия' : widget.app.name,
                              style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 18),
                            ),
                            Text(
                              notPurchased
                                  ? (widget.app.priceKnown && widget.app.price == 0 && widget.app.bundleId.isNotEmpty
                                      ? 'На этом Apple Account не куплено'
                                      : 'нужна прежняя покупка')
                                  : 'Версии для установки',
                              style: const TextStyle(fontSize: 13, color: NagaColors.muted),
                            ),
                          ],
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 16),
                  if (_loading)
                    const Padding(
                      padding: EdgeInsets.symmetric(vertical: 28),
                      child: NagaBusy(),
                    )
                  else if (failed)
                    Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        if (notPurchased && widget.app.priceKnown && widget.app.price == 0 && widget.app.bundleId.isNotEmpty)
                          Padding(
                            padding: const EdgeInsets.only(bottom: 12),
                            child: NagaButton(
                              label: 'Получить',
                              onPressed: () async {
                                final ok = await s.claimLicense(widget.app);
                                if (!mounted || !ok) return;
                                await _load();
                              },
                            ),
                          ),
                        ErrorCard(
                          state: s,
                          code: _err!.code,
                          message: _err!.message,
                          raw: _err!.raw,
                          framed: false,
                          onRetry: notPurchased ? null : _load,
                          onLogin: () {
                            final nav = Navigator.of(context);
                            nav.pop();
                            showAuthDialog(nav.context, s);
                          },
                        ),
                      ],
                    )
                  else
                    SizedBox(
                      height: 380,
                      child: ListView(
                        children: [
                          if (s.pickBusy)
                            Padding(
                              padding: const EdgeInsets.only(bottom: 16),
                              child: Column(
                                children: [
                                  const NagaBusy(),
                                  if (s.pickStep.isNotEmpty) ...[
                                    const SizedBox(height: 8),
                                    Text(s.pickStep, style: const TextStyle(fontSize: 12, color: NagaColors.muted)),
                                  ],
                                ],
                              ),
                            )
                          else if (latest != null)
                            _recommend(context, s, latest, deviceOs),
                          if (deviceOs.isNotEmpty && !s.pickBusy)
                            Padding(
                              padding: const EdgeInsets.only(top: 8, bottom: 8),
                              child: Align(
                                alignment: Alignment.centerLeft,
                                child: NagaButton(
                                  label: 'Подобрать под этот iPhone',
                                  kind: NagaButtonKind.ghost,
                                  onPressed: () => s.pickCompat(widget.app),
                                ),
                              ),
                            ),
                          if (others.isNotEmpty) ...[
                            const SizedBox(height: 16),
                            const Text('Другие версии', style: TextStyle(fontWeight: FontWeight.w700)),
                            const SizedBox(height: 8),
                            for (final v in others) _row(context, s, v, deviceOs, vers.length),
                          ],
                        ],
                      ),
                    ),
                  const SizedBox(height: 12),
                  Align(
                    alignment: Alignment.centerRight,
                    child: NagaButton(label: 'Закрыть', kind: NagaButtonKind.ghost, onPressed: () => Navigator.pop(context)),
                  ),
                ],
              ),
            ),
          ),
        );
      },
    );
  }

  Widget _recommend(BuildContext context, AppState s, AppVersion v, String deviceOs) {
    final label = v.metaLabel.isNotEmpty ? v.metaLabel : (v.versionString.isNotEmpty ? v.versionString : 'последняя');
    final date = formatDate(v.releaseDate);
    final tooNewForDevice = v.fitReason.isEmpty && tooNew(v.minimumOs, deviceOs);
    return NagaPanel(
      accent: true,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Text('Рекомендуем', style: TextStyle(fontSize: 12, color: NagaColors.muted)),
          const SizedBox(height: 8),
          Text(label, style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 22)),
          if (date.isNotEmpty) Text(date),
          if (v.minimumOs.isNotEmpty) ...[
            const SizedBox(height: 8),
            Text('Требует iOS ${v.minimumOs} и новее'),
          ],
          if (v.fitReason.isNotEmpty)
            Text(v.fitReason, style: const TextStyle(fontSize: 12, color: NagaColors.muted))
          else if (tooNewForDevice)
            Text('Может не установиться на iOS $deviceOs', style: const TextStyle(fontSize: 12, color: NagaColors.muted)),
          if (s.devMode) Text(v.externalVersionId, style: const TextStyle(fontSize: 12, color: NagaColors.muted)),
          const SizedBox(height: 12),
          NagaButton(
            label: 'Установить',
            onPressed: (v.fitReason.isNotEmpty || tooNewForDevice)
                ? null
                : () async {
              if (s.confirmInstall) {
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
                            const Text('Установить эту версию?', style: TextStyle(fontWeight: FontWeight.w700, fontSize: 18)),
                            const SizedBox(height: 8),
                            Text(label),
                            const SizedBox(height: 18),
                            Row(
                              mainAxisAlignment: MainAxisAlignment.end,
                              children: [
                                NagaButton(label: 'Нет', kind: NagaButtonKind.ghost, onPressed: () => Navigator.pop(ctx, false)),
                                const SizedBox(width: 8),
                                NagaButton(label: 'Да', onPressed: () => Navigator.pop(ctx, true)),
                              ],
                            ),
                          ],
                        ),
                      ),
                    ),
                  ),
                );
                if (ok != true || !context.mounted) return;
              }
              Navigator.pop(context);
              s.restore(widget.app, v);
            },
          ),
        ],
      ),
    );
  }

  Widget _row(BuildContext context, AppState s, AppVersion v, String deviceOs, int total) {
    final title = v.metaLabel.isNotEmpty
        ? v.metaLabel
        : (v.versionString.isNotEmpty ? v.versionString : 'Версия № ${v.index} из $total');
    final date = formatDate(v.releaseDate);
    final tooNewForDevice = v.fitReason.isEmpty && tooNew(v.minimumOs, deviceOs);
    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: NagaPanel(
        lift: false,
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
        child: Row(
          children: [
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(title, style: const TextStyle(fontWeight: FontWeight.w700)),
                  Text(
                    [
                      if (date.isNotEmpty) date,
                      if (v.minimumOs.isNotEmpty) 'iOS ${v.minimumOs}+',
                      if (v.fitReason.isNotEmpty) v.fitReason,
                      if (tooNewForDevice) 'может не установиться',
                      if (s.devMode) v.externalVersionId,
                    ].join(' · '),
                    style: const TextStyle(fontSize: 12, color: NagaColors.muted),
                  ),
                ],
              ),
            ),
            if (!v.metaLoaded)
              NagaButton(label: 'Узнать версию', kind: NagaButtonKind.ghost, onPressed: () => s.loadMeta(v)),
            const SizedBox(width: 8),
            NagaButton(
              label: 'Установить',
              kind: NagaButtonKind.ghost,
              onPressed: (v.fitReason.isNotEmpty || tooNewForDevice)
                  ? null
                  : () {
                      Navigator.pop(context);
                      s.restore(widget.app, v);
                    },
            ),
          ],
        ),
      ),
    );
  }
}
