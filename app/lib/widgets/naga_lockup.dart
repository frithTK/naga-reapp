import 'package:flutter/material.dart';

import '../theme.dart';
import 'naga_mark.dart';

class NagaLockup extends StatelessWidget {
  const NagaLockup({super.key, this.compact = true});

  final bool compact;

  @override
  Widget build(BuildContext context) {
    final mark = compact ? 28.0 : 56.0;
    final title = compact ? 18.0 : 42.0;
    return Row(
      mainAxisSize: compact ? MainAxisSize.max : MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        NagaMark(size: mark),
        SizedBox(width: compact ? 10 : 16),
        Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          mainAxisSize: MainAxisSize.min,
          children: [
            Text('NAGA', style: nagaDisplay(size: title)),
            _ReappUnderNaga(nagaSize: title),
          ],
        ),
      ],
    );
  }
}

class _ReappUnderNaga extends StatelessWidget {
  const _ReappUnderNaga({required this.nagaSize});

  final double nagaSize;

  static TextStyle _style(double size, double spacing) {
    return TextStyle(
      fontFamily: 'NagaThin',
      fontSize: size,
      letterSpacing: spacing,
      color: NagaColors.ink,
      fontWeight: FontWeight.w300,
      height: 1,
    );
  }

  static TextPainter _paint(String text, TextStyle style, TextDirection dir, TextScaler scaler) {
    return TextPainter(
      text: TextSpan(text: text, style: style),
      textDirection: dir,
      textScaler: scaler,
      maxLines: 1,
    )..layout();
  }

  static ({double left, double right}) _span(TextPainter p, int length) {
    final fallback = (left: 0.0, right: p.width);
    final boxes = p.getBoxesForSelection(TextSelection(baseOffset: 0, extentOffset: length));
    if (boxes.isEmpty) return fallback;
    var left = boxes.first.left;
    var right = boxes.first.right;
    for (final b in boxes) {
      if (b.left < left) left = b.left;
      if (b.right > right) right = b.right;
    }
    final w = right - left;
    if (!w.isFinite || !left.isFinite || w < 1 || w > p.width * 1.8 + 16) {
      return fallback;
    }
    return (left: left, right: right);
  }

  @override
  Widget build(BuildContext context) {
    final dir = Directionality.of(context);
    final scaler = MediaQuery.textScalerOf(context);
    final nagaStyle = nagaDisplay(size: nagaSize);

    final naga = _paint('NAGA', nagaStyle, dir, scaler);
    final nagaSpan = _span(naga, 4);
    final nagaW = (nagaSpan.right - nagaSpan.left).clamp(8.0, 400.0);
    naga.dispose();

    var fs = nagaSize * 0.86;
    var tight = _paint('REAPP', _style(fs, 0), dir, scaler);
    var tightSpan = _span(tight, 5);
    var tightW = tightSpan.right - tightSpan.left;
    if (tightW > nagaW && tightW > 1) {
      fs = fs * nagaW / tightW;
      tight.dispose();
      tight = _paint('REAPP', _style(fs, 0), dir, scaler);
      tightSpan = _span(tight, 5);
      tightW = tightSpan.right - tightSpan.left;
    }
    tight.dispose();

    final spacing = (tightW > 1 && nagaW > tightW) ? (nagaW - tightW) / 4 : 0.0;

    final fitted = _paint('REAPP', _style(fs, spacing), dir, scaler);
    final fittedSpan = _span(fitted, 5);
    fitted.dispose();

    return SizedBox(
      width: nagaSpan.right.clamp(8.0, 400.0),
      height: fs * 1.2,
      child: ClipRect(
        child: Stack(
          children: [
            Positioned(
              left: nagaSpan.left - fittedSpan.left,
              top: 0,
              child: Text(
                'REAPP',
                maxLines: 1,
                softWrap: false,
                style: _style(fs, spacing),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
