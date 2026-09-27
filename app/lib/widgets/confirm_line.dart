import 'package:flutter/material.dart';

import '../theme.dart';
import 'naga_button.dart';
import 'naga_panel.dart';

Future<bool> confirmLine(BuildContext context, String message) async {
  final ok = await showDialog<bool>(
    context: context,
    barrierColor: NagaColors.ice.withValues(alpha: 0.72),
    builder: (ctx) => Dialog(
      backgroundColor: Colors.transparent,
      child: NagaPanel(
        padding: const EdgeInsets.all(22),
        child: SizedBox(
          width: 380,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(message, style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 16)),
              const SizedBox(height: 18),
              Row(
                mainAxisAlignment: MainAxisAlignment.end,
                children: [
                  NagaButton(label: 'Нет', kind: NagaButtonKind.ghost, onPressed: () => Navigator.pop(ctx, false)),
                  const SizedBox(width: 8),
                  NagaButton(label: 'Всё равно поставить', onPressed: () => Navigator.pop(ctx, true)),
                ],
              ),
            ],
          ),
        ),
      ),
    ),
  );
  return ok == true;
}
