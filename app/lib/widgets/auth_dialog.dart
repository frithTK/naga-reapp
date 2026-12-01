import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../app_state.dart';
import '../theme.dart';
import 'error_card.dart';
import 'naga_button.dart';
import 'naga_mascot.dart';
import 'naga_panel.dart';

Future<void> showAuthDialog(BuildContext context, AppState state) {
  return showDialog(
    context: context,
    barrierDismissible: true,
    barrierColor: NagaColors.ice.withValues(alpha: 0.72),
    builder: (_) => AuthDialog(state: state),
  );
}

class AuthDialog extends StatefulWidget {
  const AuthDialog({super.key, required this.state});
  final AppState state;

  @override
  State<AuthDialog> createState() => _AuthDialogState();
}

class _AuthDialogState extends State<AuthDialog> {
  final _password = TextEditingController();
  final _email = TextEditingController();
  final _digits = List.generate(6, (_) => TextEditingController());
  final _focus = List.generate(6, (_) => FocusNode());
  bool _codeFocused = false;

  @override
  void initState() {
    super.initState();
    _email.text = widget.state.emailDraft;
  }

  @override
  void dispose() {
    _password.dispose();
    _email.dispose();
    for (final c in _digits) {
      c.dispose();
    }
    for (final f in _focus) {
      f.dispose();
    }
    super.dispose();
  }

  String get _code => _digits.map((c) => c.text).join();

  Future<void> _login() async {
    final s = widget.state;
    s.emailDraft = _email.text;
    final ok = await s.login(_password.text);
    if (ok && mounted) Navigator.of(context).pop();
  }

  Future<void> _confirmCode() async {
    final ok = await widget.state.submitCode(_code);
    if (ok && mounted) Navigator.of(context).pop();
  }

  void _armCodeFocus(bool needs2FA) {
    if (!needs2FA) {
      _codeFocused = false;
      return;
    }
    if (_codeFocused) return;
    _codeFocused = true;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) _focus[0].requestFocus();
    });
  }

  @override
  Widget build(BuildContext context) {
    final s = widget.state;
    return ListenableBuilder(
      listenable: s,
      builder: (context, _) {
        _armCodeFocus(s.needs2FA);
        return Dialog(
          backgroundColor: Colors.transparent,
          child: NagaPanel(
            padding: const EdgeInsets.all(26),
            child: SizedBox(
              width: 520,
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  NagaMascot(pose: s.needs2FA ? NagaPose.phone : NagaPose.wait, height: 140),
                  const SizedBox(width: 18),
                  Expanded(
                    child: Column(
                      mainAxisSize: MainAxisSize.min,
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          s.needs2FA ? 'Код из сообщения' : 'Вход в Apple ID',
                          style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 20),
                        ),
                        const SizedBox(height: 14),
                        s.needs2FA ? _codeStep(s) : _loginStep(s),
                        if (s.bannerError != null) ...[
                          const SizedBox(height: 12),
                          ErrorCard(
                            state: s,
                            code: s.bannerError!.code,
                            message: s.bannerError!.message,
                            raw: s.bannerError!.raw,
                          ),
                        ],
                        const SizedBox(height: 16),
                        Row(
                          mainAxisAlignment: MainAxisAlignment.end,
                          children: [
                            NagaButton(
                              label: 'Отмена',
                              kind: NagaButtonKind.ghost,
                              onPressed: () async {
                                await s.cancelLogin();
                                if (context.mounted) Navigator.of(context).pop();
                              },
                            ),
                            const SizedBox(width: 8),
                            if (!s.needs2FA)
                              NagaButton(
                                label: 'Войти',
                                onPressed: s.loginBusy ? null : _login,
                              )
                            else
                              NagaButton(
                                label: 'Подтвердить',
                                onPressed: s.loginBusy || _code.length < 6 ? null : _confirmCode,
                              ),
                          ],
                        ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
          ),
        );
      },
    );
  }

  Widget _loginStep(AppState s) {
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (s.devMode && s.slots.isNotEmpty) ...[
          DropdownMenu<String>(
            initialSelection: s.selectedSlot.isEmpty ? null : s.selectedSlot,
            label: const Text('Слот из accounts.env'),
            dropdownMenuEntries: [
              for (final slot in s.slots)
                DropdownMenuEntry(value: slot.name, label: '${slot.name}  ${slot.email}'),
            ],
            onSelected: (v) {
              if (v == null) return;
              s.pickSlot(v);
              _email.text = s.emailDraft;
            },
          ),
          const SizedBox(height: 12),
          SwitchListTile(
            contentPadding: EdgeInsets.zero,
            title: const Text('Взять пароль из слота'),
            value: s.useSlotPassword,
            activeThumbColor: Colors.white,
            activeTrackColor: NagaColors.azureDeep,
            onChanged: s.setUseSlotPassword,
          ),
        ],
        if (s.emails.isNotEmpty) ...[
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              for (final email in s.emails)
                NagaButton(
                  label: email,
                  kind: NagaButtonKind.ghost,
                  onPressed: () {
                    _email.text = email;
                    _password.clear();
                    for (final digit in _digits) {
                      digit.clear();
                    }
                    s.emailDraft = email;
                  },
                ),
            ],
          ),
          const SizedBox(height: 12),
        ],
        TextField(
          controller: _email,
          decoration: const InputDecoration(labelText: 'Почта Apple ID'),
          onChanged: (v) => s.emailDraft = v,
        ),
        if (!s.devMode || !s.useSlotPassword) ...[
          const SizedBox(height: 12),
          TextField(
            controller: _password,
            obscureText: true,
            decoration: const InputDecoration(labelText: 'Пароль'),
            onSubmitted: (_) => _login(),
          ),
        ],
        if (s.loginStage.isNotEmpty) ...[
          const SizedBox(height: 12),
          Text(s.loginStage),
        ],
        if (s.loginBusy) ...[
          const SizedBox(height: 12),
          const NagaBusy(),
          const SizedBox(height: 8),
          const Text('Ждём ответ Apple. Первый вход может занять минуту — так и надо.'),
        ],
      ],
    );
  }

  Widget _codeStep(AppState s) {
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const Text('Введите шесть цифр из сообщения Apple.'),
        const SizedBox(height: 16),
        Row(
          mainAxisAlignment: MainAxisAlignment.spaceBetween,
          children: [
            for (var i = 0; i < 6; i++)
              SizedBox(
                width: 44,
                child: TextField(
                  controller: _digits[i],
                  focusNode: _focus[i],
                  textAlign: TextAlign.center,
                  maxLength: 1,
                  keyboardType: TextInputType.number,
                  inputFormatters: [FilteringTextInputFormatter.digitsOnly],
                  decoration: const InputDecoration(counterText: ''),
                  onChanged: (v) {
                    if (v.isNotEmpty && i < 5) _focus[i + 1].requestFocus();
                    if (v.isEmpty && i > 0) _focus[i - 1].requestFocus();
                    setState(() {});
                    if (_code.length == 6) _confirmCode();
                  },
                ),
              ),
          ],
        ),
        if (s.loginBusy) ...[
          const SizedBox(height: 12),
          const NagaBusy(),
        ],
        if (s.loginStage.isNotEmpty) ...[
          const SizedBox(height: 12),
          Text(s.loginStage),
        ],
      ],
    );
  }
}
