import 'package:flutter/material.dart';

import '../app_state.dart';
import '../core/models.dart';
import '../theme.dart';
import '../widgets/app_icon.dart';
import '../widgets/auth_dialog.dart';
import '../widgets/error_card.dart';
import '../widgets/naga_button.dart';
import '../widgets/naga_mascot.dart';
import '../widgets/naga_panel.dart';
import '../widgets/naga_tabs.dart';
import '../widgets/version_dialog.dart';

class AppsScreen extends StatefulWidget {
  const AppsScreen({super.key, required this.state});
  final AppState state;

  @override
  State<AppsScreen> createState() => _AppsScreenState();
}

class _AppsScreenState extends State<AppsScreen> {
  final _q = TextEditingController();

  @override
  void initState() {
    super.initState();
    widget.state.loadPurchases();
  }

  @override
  void dispose() {
    _q.dispose();
    super.dispose();
  }

  List<CatalogApp> _phoneApps() {
    final s = widget.state;
    final q = _q.text.trim().toLowerCase();
    final out = <CatalogApp>[];
    for (final a in s.installed) {
      if (q.isNotEmpty &&
          !a.name.toLowerCase().contains(q) &&
          !a.bundleId.toLowerCase().contains(q)) {
        continue;
      }
      final cat = s.catalog[a.bundleId];
      out.add(
        CatalogApp(
          name: a.name.isNotEmpty ? a.name : (cat?.name ?? a.bundleId),
          bundleId: a.bundleId,
          appId: cat?.appId ?? 0,
          version: a.version,
          iconPath: cat?.iconPath,
        artworkUrl: cat?.artworkUrl,
          installed: true,
        ),
      );
    }
    return out;
  }

  List<CatalogApp> _goneApps() {
    final q = _q.text.trim().toLowerCase();
    return widget.state.gone.where((a) {
      if (q.isEmpty) return true;
      return a.name.toLowerCase().contains(q) ||
          a.original.toLowerCase().contains(q) ||
          a.bundleId.toLowerCase().contains(q) ||
          '${a.appId}'.contains(q);
    }).toList();
  }

  Future<void> _submit(String raw) async {
    final s = widget.state;
    if (raw.trim().isEmpty) return;
    final id = s.parseQueryId(raw);
    await s.lookup(raw);
    if (id != null &&
        s.searchQuery == id &&
        !s.searchBusy &&
        s.storeHits.length == 1 &&
        mounted) {
      await showVersionDialog(context, s, s.storeHits.first);
    }
  }

  Future<void> _open(CatalogApp a) async {
    var app = a;
    if (app.appId == 0 && app.bundleId.isNotEmpty) {
      await widget.state.lookup(app.bundleId);
      if (widget.state.storeHits.isNotEmpty) {
        app = widget.state.storeHits.first;
      }
    }
    if (!mounted) return;
    if (app.appId == 0) return;
    await showVersionDialog(context, widget.state, app);
  }

  @override
  Widget build(BuildContext context) {
    final s = widget.state;
    return Padding(
      padding: const EdgeInsets.fromLTRB(32, 28, 32, 16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text('Приложения', style: Theme.of(context).textTheme.headlineSmall),
          if (s.purchasesNote.isNotEmpty) ...[
            const SizedBox(height: 8),
            Text(
              s.purchasesNote,
              style: const TextStyle(color: NagaColors.muted),
            ),
          ],
          const SizedBox(height: 16),
          TextField(
            controller: _q,
            textInputAction: TextInputAction.search,
            decoration: InputDecoration(
              hintText: 'Название приложения, например Discord',
              prefixIcon: const Icon(Icons.search, color: NagaColors.ink),
              suffixIcon: IconButton(
                tooltip: 'Найти',
                onPressed: () => _submit(_q.text),
                icon: const Icon(Icons.arrow_forward),
              ),
            ),
            onChanged: (_) => setState(() {}),
            onSubmitted: _submit,
          ),
          const SizedBox(height: 18),
          NagaTabs<AppsTab>(
            value: s.appsTab,
            onChanged: s.setAppsTab,
            tabs: const [
              NagaTab(AppsTab.phone, 'На телефоне'),
              NagaTab(AppsTab.gone, 'Удалённые'),
              NagaTab(AppsTab.store, 'Поиск'),
            ],
          ),
          if (s.bannerError != null && s.section == Section.apps) ...[
            const SizedBox(height: 12),
            ErrorCard(
              state: s,
              code: s.bannerError!.code,
              message: s.bannerError!.message,
              raw: s.bannerError!.raw,
              onRetry: s.bannerError!.code == 'DEVICE_DISCOVERY_FAILED' ||
                      s.bannerError!.code == 'ENV_MISSING_DEVICE_STACK'
                  ? s.refreshDevices
                  : () => _submit(_q.text),
              onLogin: () => showAuthDialog(context, s),
            ),
          ],
          const SizedBox(height: 12),
          Expanded(child: _body(s)),
        ],
      ),
    );
  }

  Widget _body(AppState s) {
    if (s.appsTab == AppsTab.phone) {
      if (s.active == null) {
        return const NagaEmpty(
          mascot: NagaMascot(pose: NagaPose.wait, height: 160),
          text: 'Подключите iPhone, чтобы увидеть его приложения',
        );
      }
      if (s.appsListBusy && s.installed.isEmpty) {
        return const Center(child: SizedBox(width: 240, child: NagaBusy()));
      }
      final apps = _phoneApps();
      if (apps.isEmpty) {
        final q = _q.text.trim();
        return NagaEmpty(
          mascot: const NagaMascot(pose: NagaPose.question, height: 160),
          text: s.phoneAppsNote.isNotEmpty
              ? s.phoneAppsNote
              : 'На телефоне ничего не нашлось',
          action: q.isEmpty
              ? null
              : NagaButton(
                  label: 'Найти приложение: $q',
                  kind: NagaButtonKind.ghost,
                  onPressed: () => _submit(q),
                ),
        );
      }
      return _grid(apps);
    }
    if (s.appsTab == AppsTab.gone) {
      final apps = _goneApps();
      if (apps.isEmpty) {
        return const NagaEmpty(
          mascot: NagaMascot(pose: NagaPose.empty, height: 160),
          text: 'В каталоге удалённых пока пусто',
        );
      }
      return _grid(apps);
    }
    if (s.searchBusy && s.storeHits.isEmpty) {
      return const Center(child: SizedBox(width: 240, child: NagaBusy()));
    }
    if (s.storeHits.isEmpty) {
      return NagaEmpty(
        mascot: const NagaMascot(pose: NagaPose.phone, height: 160),
        text: s.searchQuery.isEmpty
            ? 'Введите название приложения и нажмите Enter или кнопку поиска.'
            : 'Ничего не найдено. Попробуйте другое название. Можно также вставить ссылку на App Store или ID.',
      );
    }
    return Column(
      children: [
        if (s.searchBusy) const LinearProgressIndicator(),
        Expanded(child: _grid(s.storeHits)),
      ],
    );
  }

  Widget _grid(List<CatalogApp> apps) {
    return GridView.builder(
      gridDelegate: const SliverGridDelegateWithMaxCrossAxisExtent(
        maxCrossAxisExtent: 208,
        childAspectRatio: 0.62,
        crossAxisSpacing: 16,
        mainAxisSpacing: 16,
      ),
      itemCount: apps.length,
      itemBuilder: (context, i) {
        final a = apps[i];
        final canOpen = !(a.appId == 0 && a.bundleId.isEmpty);
        final showOriginal =
            a.original.isNotEmpty &&
            a.original.toLowerCase() != a.name.toLowerCase();
        final canDelete = a.installed && a.bundleId.isNotEmpty;
        return NagaPanel(
          onTap: canOpen ? () => _open(a) : null,
          padding: const EdgeInsets.all(16),
          child: Column(
            children: [
              AppGlyph(app: a, size: 64),
              const SizedBox(height: 10),
              Text(
                a.name,
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                textAlign: TextAlign.center,
                style: const TextStyle(
                  fontWeight: FontWeight.w700,
                  fontSize: 13,
                ),
              ),
              if (showOriginal)
                Text(
                  a.original,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  textAlign: TextAlign.center,
                  style: const TextStyle(fontSize: 11, color: NagaColors.muted),
                ),
              if (a.version.isNotEmpty)
                Text(
                  a.version,
                  style: const TextStyle(fontSize: 11, color: NagaColors.muted),
                ),
              if (canDelete) ...[
                const Spacer(),
                GestureDetector(
                  behavior: HitTestBehavior.opaque,
                  onTap: () => _confirmUninstall(a),
                  child: const Padding(
                    padding: EdgeInsets.only(top: 4),
                    child: Text(
                      'Удалить',
                      style: TextStyle(
                        fontSize: 12,
                        fontWeight: FontWeight.w700,
                        color: NagaColors.azureDeep,
                      ),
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

  Future<void> _confirmUninstall(CatalogApp a) async {
    final ok = await showDialog<bool>(
      context: context,
      barrierColor: NagaColors.ice.withValues(alpha: 0.72),
      builder: (ctx) => AlertDialog(
        backgroundColor: NagaColors.paper,
        title: Text(a.name),
        content: const Text(
          'Приложение и его данные на телефоне будут удалены.',
        ),
        actions: [
          NagaButton(
            label: 'Нет',
            kind: NagaButtonKind.ghost,
            onPressed: () => Navigator.pop(ctx, false),
          ),
          NagaButton(
            label: 'Удалить',
            onPressed: () => Navigator.pop(ctx, true),
          ),
        ],
      ),
    );
    if (ok == true && mounted) {
      await widget.state.uninstallApp(a);
    }
  }
}
