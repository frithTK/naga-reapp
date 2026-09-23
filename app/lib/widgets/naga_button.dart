import 'package:flutter/material.dart';

import '../theme.dart';

enum NagaButtonKind { primary, ghost }

class NagaButton extends StatelessWidget {
  const NagaButton({
    super.key,
    required this.label,
    this.onPressed,
    this.kind = NagaButtonKind.primary,
    this.expand = false,
  });

  final String label;
  final VoidCallback? onPressed;
  final NagaButtonKind kind;
  final bool expand;

  @override
  Widget build(BuildContext context) {
    final enabled = onPressed != null;
    final primary = kind == NagaButtonKind.primary;
    final child = Text(
      label,
      style: TextStyle(
        fontFamily: 'NagaText',
        fontWeight: FontWeight.w700,
        fontSize: 14,
        color: primary
            ? Colors.white.withValues(alpha: enabled ? 1 : 0.6)
            : NagaColors.ink.withValues(alpha: enabled ? 1 : 0.4),
      ),
    );
    final box = Container(
      padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 13),
      alignment: expand ? Alignment.center : null,
      decoration: BoxDecoration(
        color: primary
            ? (enabled ? NagaColors.azureDeep : NagaColors.azureDeep.withValues(alpha: 0.35))
            : NagaColors.paper,
        borderRadius: BorderRadius.circular(999),
        border: primary
            ? null
            : Border.all(color: enabled ? NagaColors.azureDeep : NagaColors.muted.withValues(alpha: 0.4)),
        boxShadow: !enabled
            ? null
            : [
                BoxShadow(
                  color: primary ? NagaColors.azureDeep.withValues(alpha: 0.32) : const Color(0x1408151C),
                  blurRadius: primary ? 16 : 12,
                  offset: const Offset(0, 6),
                ),
              ],
      ),
      child: child,
    );
    return MouseRegion(
      cursor: enabled ? SystemMouseCursors.click : SystemMouseCursors.basic,
      child: GestureDetector(
        behavior: HitTestBehavior.opaque,
        onTap: onPressed,
        child: expand ? SizedBox(width: double.infinity, child: box) : box,
      ),
    );
  }
}
