import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../app_state.dart';
import '../core/error_texts.dart';
import '../theme.dart';
import 'naga_button.dart';
import 'naga_mascot.dart';
import 'naga_panel.dart';

class ErrorCard extends StatelessWidget {
  const ErrorCard({
    super.key,
    required this.state,
    required this.code,
    required this.message,
    this.raw,
    this.onRetry,
    this.onTryOlder,
    this.onLogin,
    this.framed = true,
  });

  final AppState state;
  final String code;
  final String message;
  final String? raw;
  final VoidCallback? onRetry;
  final VoidCallback? onTryOlder;
  final VoidCallback? onLogin;
  final bool framed;

  bool get _notPurchased => code == 'APP_NOT_OWNED';

  @override
  Widget build(BuildContext context) {
    final copy = copyFor(code);
    final action = _action(copy);
    final extra = _extraLine(copy);
    final hasRaw = state.devMode && raw != null && raw!.trim().isNotEmpty;
    final body = Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        if (_notPurchased || code == 'APP_UNAVAILABLE') ...[
          const Center(child: NagaMascot(pose: NagaPose.question, height: 112)),
          const SizedBox(height: 12),
        ],
        Text(
          copy.title,
          style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 18),
        ),
        const SizedBox(height: 8),
        Text(copy.body, style: const TextStyle(height: 1.35)),
        if (copy.action.isNotEmpty && action == null) ...[
          const SizedBox(height: 8),
          Text(copy.action, style: const TextStyle(fontSize: 13, color: NagaColors.muted, height: 1.35)),
        ],
        if (extra != null) ...[
          const SizedBox(height: 8),
          Text(extra, style: const TextStyle(fontSize: 12, color: NagaColors.muted)),
        ],
        const SizedBox(height: 16),
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            if (action != null) NagaButton(label: action.label, onPressed: action.onTap),
            if (hasRaw)
              NagaButton(
                label: 'Скопировать журнал',
                kind: NagaButtonKind.ghost,
                onPressed: () {
                  Clipboard.setData(ClipboardData(text: raw!));
                  ScaffoldMessenger.of(context).showSnackBar(
                    const SnackBar(content: Text('Сырой вывод скопирован')),
                  );
                },
              ),
          ],
        ),
      ],
    );
    if (!framed) return body;
    return NagaPanel(child: body);
  }

  String? _extraLine(ErrorCopy copy) {
    if (_notPurchased) return null;
    if (!state.devMode && (code == 'DEVICE_DISCOVERY_FAILED' || code == 'ENV_MISSING_DEVICE_STACK')) return null;
    final m = message.trim();
    if (m.isEmpty) return null;
    final lower = m.toLowerCase();
    if (lower == copy.body.toLowerCase() || lower == copy.title.toLowerCase()) return null;
    return m;
  }

  _Act? _action(ErrorCopy copy) {
    switch (code) {
      case 'SESSION_EXPIRED':
      case 'NEEDS_2FA':
      case 'NOT_LOGGED_IN':
      case 'BAD_CREDENTIALS':
      case 'ACCOUNT_MISMATCH_LIBRARY':
        return _Act('Войти', onLogin ?? state.clearBanner);
      case 'APP_NOT_OWNED':
        return onLogin != null ? _Act('Войти в другой аккаунт', onLogin!) : null;
      case 'ENV_MISSING_DEVICE_STACK':
        return _Act('Исправить и проверить', () {
          state.fixDeviceStack();
        });
      case 'DEVICE_LOCKED':
        return _Act('Я разблокировал, повторить', onRetry ?? () => state.retryJob());
      case 'TRANSIENT_STORE_ERROR':
      case 'DEVICE_NOT_FOUND':
        return _Act('Повторить', onRetry ?? () => state.retryJob());
      case 'INSTALL_FAILED':
      case 'APPLE_SERVICE_CHANGED':
        if (onTryOlder != null) {
          return _Act('Попробовать версию постарше', onTryOlder!);
        }
        return onRetry != null ? _Act('Повторить', onRetry!) : null;
      case 'ACCOUNT_MISMATCH_ON_DEVICE':
        return null;
      default:
        if (!copy.retryable || onRetry == null) return null;
        return _Act('Повторить', onRetry!);
    }
  }
}

class _Act {
  _Act(this.label, this.onTap);
  final String label;
  final VoidCallback onTap;
}

bool isAuthError(String code) =>
    code == 'SESSION_EXPIRED' || code == 'NEEDS_2FA' || code == 'NOT_LOGGED_IN' || code == 'BAD_CREDENTIALS';
