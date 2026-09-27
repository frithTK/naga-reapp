import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:naga_restore/core/email_list.dart';

void main() {
  test('почта без дубля и без секретов в json', () {
    final emails = rememberEmail(['A@x.com'], 'a@x.com');
    expect(emails, ['a@x.com']);
    final text = jsonEncode({
      'udid': '',
      'dev_mode': false,
      'section': 'overview',
      'confirm_install': false,
      'emails': emails,
    });
    expect(prefsTextHasSecret(text), isFalse);
    expect(text.contains('password'), isFalse);
  });
}
