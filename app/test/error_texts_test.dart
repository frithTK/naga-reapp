import 'package:flutter_test/flutter_test.dart';
import 'package:naga_restore/core/error_texts.dart';

void main() {
  test('никакой код не называет 5002 лицензией', () {
    for (final e in errorTexts.entries) {
      final blob = '${e.value.title} ${e.value.body} ${e.value.action}'.toLowerCase();
      expect(blob.contains('лицензия уже есть'), isFalse, reason: e.key);
    }
  });

  test('empty songList не подтверждает покупку или отсутствие приложения', () {
    final c = copyFor('OWNED_BUT_NOT_SERVED');
    expect(c.title.toLowerCase(), contains('пакет'));
    expect(c.title.toLowerCase(), isNot(contains('лицензия есть')));
    expect(c.body.toLowerCase(), contains('нельзя определить наличие покупки'));
    expect(c.body.toLowerCase(), isNot(contains('нет в магазине')));
  });

  test('нет покупки не зовёт это лицензией и не предлагает повторить', () {
    final c = copyFor('APP_NOT_OWNED');
    expect(c.title.toLowerCase(), contains('покупк'));
    expect(c.title.toLowerCase(), isNot(contains('лиценз')));
    expect(c.retryable, isFalse);
    expect(c.action.toLowerCase(), contains('войдите'));
  });
}
