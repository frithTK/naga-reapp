import 'package:flutter/material.dart';

enum NagaPose { hero, success, error, progress, wait, empty, question, phone }

class NagaMascot extends StatelessWidget {
  const NagaMascot({super.key, required this.pose, this.height = 180});

  final NagaPose pose;
  final double height;

  static const _asset = {
    NagaPose.hero: 'assets/brand/s1.png',
    NagaPose.success: 'assets/brand/s13.png',
    NagaPose.error: 'assets/brand/s6.png',
    NagaPose.progress: 'assets/brand/s8.png',
    NagaPose.wait: 'assets/brand/s7.png',
    NagaPose.empty: 'assets/brand/s14.png',
    NagaPose.question: 'assets/brand/s10.png',
    NagaPose.phone: 'assets/brand/s4.png',
  };

  @override
  Widget build(BuildContext context) {
    return Image.asset(
      _asset[pose]!,
      height: height,
      fit: BoxFit.contain,
      filterQuality: FilterQuality.medium,
    );
  }
}
