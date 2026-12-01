import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:naga_restore/app_state.dart';
import 'package:naga_restore/core/rpc_client.dart';
import 'package:naga_restore/widgets/auth_dialog.dart';

import 'support/fake_rpc.dart';

void main() {
  test('failed login clears progress and a new attempt clears the old error', () async {
    final rpc = FakeRpc();
    final state = AppState(rpc)..emailDraft = 'synthetic@example.invalid';
    addTearDown(state.dispose);
    addTearDown(rpc.close);
    rpc.handler = (_, _) => throw RpcError(
      code: 'APPLE_AUTH_UNAVAILABLE',
      message: 'Apple не вернула ответ на запрос входа',
    );
    expect(await state.login('synthetic'), isFalse);
    expect(state.loginStage, isEmpty);
    expect(state.loginBusy, isFalse);
    expect(state.bannerError?.code, 'APPLE_AUTH_UNAVAILABLE');

    final pending = Completer<dynamic>();
    rpc.handler = (_, _) => pending.future;
    final attempt = state.login('synthetic');
    expect(state.bannerError, isNull);
    expect(state.loginBusy, isTrue);
    expect(await state.login('synthetic'), isFalse);
    rpc.emit('auth.stage', {'message': 'Отправляем вход в Apple'});
    expect(state.loginStage, 'Отправляем вход в Apple');
    pending.completeError(RpcError(code: 'CANCELLED', message: 'вход отменён'));
    expect(await attempt, isFalse);
    expect(state.loginStage, isEmpty);
  });

  testWidgets('code rejection is visible in the code entry step', (tester) async {
    await tester.binding.setSurfaceSize(const Size(1280, 1000));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final rpc = FakeRpc();
    final state = AppState(rpc)..needs2FA = true;
    addTearDown(state.dispose);
    addTearDown(rpc.close);
    rpc.handler = (_, _) => throw RpcError(
      code: 'BAD_CREDENTIALS',
      message: 'Apple отклонила код',
    );
    await state.submitCode('000000');
    await tester.pumpWidget(MaterialApp(home: Scaffold(body: AuthDialog(state: state))));
    await tester.pump();
    expect(find.text('Код из сообщения'), findsOneWidget);
    expect(find.text('Вход отклонён'), findsOneWidget);
    expect(find.text('Apple отклонила код'), findsOneWidget);
  });
}
