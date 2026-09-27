import 'package:flutter/material.dart';

import '../app_state.dart';
import '../core/models.dart';
import '../theme.dart';
import 'app_icon.dart';
import 'auth_dialog.dart';
import 'naga_lockup.dart';
import 'naga_panel.dart';

class Sidebar extends StatelessWidget {
  const Sidebar({super.key, required this.state});
  final AppState state;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: 280,
      decoration: const BoxDecoration(
        color: NagaColors.ice,
        border: Border(right: BorderSide(color: NagaColors.line)),
      ),
      child: Column(
        children: [
          const Padding(
            padding: EdgeInsets.fromLTRB(20, 24, 20, 10),
            child: NagaLockup(),
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 12, 16, 12),
            child: _PhoneChip(state: state),
          ),
          Expanded(
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 12),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  _nav(Section.overview, 'Обзор'),
                  _nav(Section.apps, 'Приложения'),
                  _nav(Section.downloads, 'Загрузки'),
                  _nav(Section.settings, 'Настройки'),
                ],
              ),
            ),
          ),
          _AccountPill(state: state),
          const SizedBox(height: 16),
        ],
      ),
    );
  }

  Widget _nav(Section section, String label) {
    final on = state.section == section;
    return KeyedSubtree(
      key: Key('nav-${section.name}'),
      child: MouseRegion(
        cursor: SystemMouseCursors.click,
        child: GestureDetector(
          behavior: HitTestBehavior.opaque,
          onTap: () => state.setSection(section),
          child: Container(
            width: double.infinity,
            margin: const EdgeInsets.only(bottom: 4),
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 13),
            decoration: BoxDecoration(
              color: on ? NagaColors.paper : Colors.transparent,
              borderRadius: BorderRadius.circular(NagaShape.radiusSm),
              boxShadow: on
                  ? const [
                      BoxShadow(
                        color: Color(0x1408151C),
                        blurRadius: 12,
                        offset: Offset(0, 4),
                      ),
                    ]
                  : null,
            ),
            child: Row(
              children: [
                Container(
                  width: 3,
                  height: 16,
                  decoration: BoxDecoration(
                    color: on ? NagaColors.azure : Colors.transparent,
                    borderRadius: BorderRadius.circular(2),
                  ),
                ),
                const SizedBox(width: 10),
                Text(
                  label,
                  style: TextStyle(
                    fontFamily: 'NagaText',
                    fontWeight: on ? FontWeight.w700 : FontWeight.w400,
                    color: NagaColors.ink,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _PhoneChip extends StatelessWidget {
  const _PhoneChip({required this.state});
  final AppState state;

  @override
  Widget build(BuildContext context) {
    final p = state.active;
    Widget body;
    if (p == null) {
      body = const Text('Подключите iPhone кабелем', style: TextStyle(fontSize: 13));
    } else {
      final bits = <String>[
        if (p.productVersion.isNotEmpty) 'iOS ${p.productVersion}',
        if (p.batteryPercent != null) '${p.batteryPercent}%${p.batteryCharging == true ? ' · заряд' : ''}',
        if (p.diskFree != null) 'свободно ${formatBytes(p.diskFree!)}',
      ];
      body = Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Container(
                width: 8,
                height: 8,
                decoration: const BoxDecoration(color: NagaColors.azure, shape: BoxShape.circle),
              ),
              const SizedBox(width: 8),
              Expanded(
                child: Text(
                  p.title,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 13),
                ),
              ),
            ],
          ),
          const SizedBox(height: 4),
          Text(
            bits.isEmpty ? 'подключён по кабелю' : bits.join(' · '),
            style: const TextStyle(fontSize: 12, color: NagaColors.muted),
          ),
          if (state.devMode) ...[
            const SizedBox(height: 4),
            Text(p.udid, style: const TextStyle(fontSize: 11, color: NagaColors.muted), overflow: TextOverflow.ellipsis),
          ],
        ],
      );
    }
    return ConstrainedBox(
      constraints: const BoxConstraints(minHeight: 88),
      child: NagaPanel(
        accent: p != null,
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 14),
        child: body,
      ),
    );
  }
}

class _AccountPill extends StatelessWidget {
  const _AccountPill({required this.state});
  final AppState state;

  @override
  Widget build(BuildContext context) {
    final a = state.account;
    if (!a.loggedIn) {
      return Padding(
        padding: const EdgeInsets.symmetric(horizontal: 16),
        child: NagaPanel(
          onTap: () => showAuthDialog(context, state),
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
          child: const Text('Войти', style: TextStyle(fontWeight: FontWeight.w700)),
        ),
      );
    }
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16),
      child: PopupMenuButton<String>(
        onSelected: (v) async {
          if (v == 'probe') {
            await state.probeAccount();
            return;
          }
          if (v == 'out') {
            await state.logout();
            return;
          }
          if (v == 'other') {
            state.emailDraft = '';
            showAuthDialog(context, state);
            return;
          }
          if (v.startsWith('mail:')) {
            final email = v.substring(5);
            if (email.toLowerCase() == a.email.trim().toLowerCase()) return;
            state.emailDraft = email;
            showAuthDialog(context, state);
          }
        },
        itemBuilder: (_) {
          final seen = <String>{};
          final mails = <String>[];
          void add(String raw) {
            final email = raw.trim();
            if (email.isEmpty) return;
            final key = email.toLowerCase();
            if (!seen.add(key)) return;
            mails.add(email);
          }
          add(a.email);
          for (final email in state.emails) {
            add(email);
          }
          return [
            for (final email in mails)
              PopupMenuItem(
                value: 'mail:$email',
                child: Text(email.toLowerCase() == a.email.trim().toLowerCase() ? '$email · текущая' : email),
              ),
            const PopupMenuItem(value: 'other', child: Text('Другая почта')),
            const PopupMenuItem(value: 'probe', child: Text('Проверить связь с Apple')),
            const PopupMenuItem(value: 'out', child: Text('Выйти')),
          ];
        },
        child: NagaPanel(
          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(a.email, overflow: TextOverflow.ellipsis, style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 13)),
              Text(
                a.country.isEmpty ? 'витрина неизвестна' : 'витрина ${a.country}',
                style: const TextStyle(fontSize: 12, color: NagaColors.muted),
              ),
              if (state.probeLine.isNotEmpty)
                Text(state.probeLine, style: const TextStyle(fontSize: 12, color: NagaColors.muted)),
            ],
          ),
        ),
      ),
    );
  }
}
