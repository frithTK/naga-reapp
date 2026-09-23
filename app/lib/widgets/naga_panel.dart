import 'package:flutter/material.dart';

import '../theme.dart';

class NagaPanel extends StatelessWidget {
  const NagaPanel({
    super.key,
    required this.child,
    this.padding = const EdgeInsets.all(18),
    this.onTap,
    this.accent = false,
    this.lift = true,
  });

  final Widget child;
  final EdgeInsets padding;
  final VoidCallback? onTap;
  final bool accent;
  final bool lift;

  @override
  Widget build(BuildContext context) {
    final body = Container(
      padding: padding,
      decoration: BoxDecoration(
        color: NagaColors.paper,
        borderRadius: BorderRadius.circular(NagaShape.radius),
        border: Border.all(
          color: accent ? NagaColors.azure.withValues(alpha: 0.7) : NagaColors.line,
          width: accent ? 1.4 : 1,
        ),
        boxShadow: lift ? NagaShape.lift(accent: accent) : null,
      ),
      child: child,
    );
    if (onTap == null) return body;
    return MouseRegion(
      cursor: SystemMouseCursors.click,
      child: GestureDetector(onTap: onTap, child: body),
    );
  }
}

class NagaBusy extends StatelessWidget {
  const NagaBusy({super.key});

  @override
  Widget build(BuildContext context) {
    return const SizedBox(
      height: 4,
      child: LinearProgressIndicator(
        minHeight: 4,
        color: NagaColors.azureDeep,
        backgroundColor: NagaColors.ice,
      ),
    );
  }
}

class NagaEmpty extends StatelessWidget {
  const NagaEmpty({super.key, required this.mascot, required this.text, this.action});

  final Widget mascot;
  final String text;
  final Widget? action;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(28),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            mascot,
            const SizedBox(height: 18),
            Text(text, textAlign: TextAlign.center, style: const TextStyle(color: NagaColors.ink, height: 1.4)),
            if (action != null) ...[const SizedBox(height: 18), action!],
          ],
        ),
      ),
    );
  }
}
