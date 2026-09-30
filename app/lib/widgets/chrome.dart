import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:intl/intl.dart';

import '../app_state.dart';
import '../core/error_texts.dart';
import '../theme.dart';

class LogPanel extends StatelessWidget {
  const LogPanel({super.key, required this.state});
  final AppState state;

  @override
  Widget build(BuildContext context) {
    return Column(
      children: [
        InkWell(
          onTap: () => state.setLogOpen(!state.logOpen),
          child: Container(
            height: 40,
            padding: const EdgeInsets.symmetric(horizontal: 18),
            color: NagaColors.ice,
            child: Row(
              children: [
                Icon(state.logOpen ? Icons.expand_more : Icons.expand_less, size: 18),
                const SizedBox(width: 8),
                const Text('Журнал'),
                const Spacer(),
                if (state.logOpen) ...[
                  DropdownButton<String>(
                    value: state.logFilter,
                    underline: const SizedBox.shrink(),
                    items: const [
                      DropdownMenuItem(value: 'all', child: Text('все')),
                      DropdownMenuItem(value: 'error', child: Text('ошибки')),
                      DropdownMenuItem(value: 'info', child: Text('info')),
                      DropdownMenuItem(value: 'debug', child: Text('debug')),
                    ],
                    onChanged: (v) {
                      if (v == null) return;
                      state.setLogFilter(v);
                    },
                  ),
                  TextButton(
                    onPressed: () {
                      final buf = StringBuffer();
                      for (final e in state.logEntries.reversed) {
                        buf.writeln('${e.at.toIso8601String()} ${e.level} ${e.code ?? ''} ${e.message}');
                        if (e.raw != null && e.raw!.isNotEmpty) buf.writeln(e.raw);
                      }
                      Clipboard.setData(ClipboardData(text: buf.toString()));
                      ScaffoldMessenger.of(context).showSnackBar(
                        const SnackBar(content: Text('Журнал скопирован')),
                      );
                    },
                    child: const Text('Скопировать всё'),
                  ),
                ],
              ],
            ),
          ),
        ),
        if (state.logOpen)
          SizedBox(
            height: 180,
            child: ListView.builder(
              itemCount: state.visibleLog.length,
              itemBuilder: (context, i) {
                final e = state.visibleLog[i];
                final time = DateFormat('HH:mm:ss').format(e.at);
                return ExpansionTile(
                  title: Text('$time  ${e.code ?? e.level}  ${e.message}', maxLines: 1, overflow: TextOverflow.ellipsis),
                  subtitle: e.code == null
                      ? null
                      : Text(copyFor(e.code!).action, maxLines: 1, overflow: TextOverflow.ellipsis),
                  children: [
                    if (e.raw != null && e.raw!.isNotEmpty)
                      Padding(
                        padding: const EdgeInsets.all(12),
                        child: SelectableText(e.raw!, style: const TextStyle(fontFamily: 'monospace', fontSize: 12)),
                      )
                    else
                      const Padding(
                        padding: EdgeInsets.all(12),
                        child: Text('Сырого вывода нет'),
                      ),
                  ],
                );
              },
            ),
          ),
      ],
    );
  }
}

class StatusBar extends StatelessWidget {
  const StatusBar({super.key, required this.state});
  final AppState state;

  @override
  Widget build(BuildContext context) {
    final s = state;
    final phone = s.active == null
        ? 'нет телефона'
        : (s.active!.network ? '${s.active!.title} по сети' : s.active!.title);
    final acc = s.account.loggedIn ? s.account.email : 'нет входа';
    final core = s.coreUp ? 'ядро ${s.core.version}' : 'ядро не запущено';
    return Container(
      height: 32,
      padding: const EdgeInsets.symmetric(horizontal: 18),
      color: NagaColors.ice,
      child: Row(
        children: [
          Text(core),
          const SizedBox(width: 16),
          Text(s.core.ipatool),
          const SizedBox(width: 8),
          Text(s.core.ios),
          const Spacer(),
          Text(phone),
          const SizedBox(width: 16),
          Text(acc),
        ],
      ),
    );
  }
}
