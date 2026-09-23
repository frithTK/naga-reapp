import 'package:flutter_test/flutter_test.dart';
import 'package:naga_restore/core/ios_ver.dart';

void main() {
  test('сравнение iOS по тройке, не *100', () {
    expect(tooNew('17.6', '17.6'), isFalse);
    expect(tooNew('17.6', '17.5.1'), isTrue);
    expect(tooNew('17.6.0', '17.6'), isFalse);
    expect(tooNew('12', '12.0.0'), isFalse);
    expect(tooNew('18.0', '27.0'), isFalse);
    expect(tooNew('17.6.1', '17.6'), isTrue);
    expect(tooNew('', '27.0'), isFalse);
    expect(tooNew('17.6', ''), isFalse);
    expect(tooNew('garbage', '27.0'), isFalse);
    expect(tooNew('99.0', '27.0'), isTrue);
  });
}
