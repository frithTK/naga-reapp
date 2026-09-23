import 'package:flutter/material.dart';

import '../theme.dart';

/// Official N mark from Group 143, recolored to azure.
class NagaMark extends StatelessWidget {
  const NagaMark({super.key, this.size = 28, this.color = NagaColors.azure});

  final double size;
  final Color color;

  @override
  Widget build(BuildContext context) {
    Widget img = Image.asset(
      'assets/brand/mark.png',
      width: size,
      height: size,
      filterQuality: FilterQuality.high,
      fit: BoxFit.contain,
    );
    if (color != NagaColors.azure) {
      img = ColorFiltered(
        colorFilter: ColorFilter.mode(color, BlendMode.srcATop),
        child: img,
      );
    }
    return SizedBox(width: size, height: size, child: img);
  }
}
