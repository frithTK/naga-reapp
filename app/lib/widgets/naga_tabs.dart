import 'package:flutter/material.dart';

import '../theme.dart';

class NagaTab<T> {
  const NagaTab(this.value, this.label);
  final T value;
  final String label;
}

class NagaTabs<T> extends StatelessWidget {
  const NagaTabs({
    super.key,
    required this.tabs,
    required this.value,
    required this.onChanged,
  });

  final List<NagaTab<T>> tabs;
  final T value;
  final ValueChanged<T> onChanged;

  @override
  Widget build(BuildContext context) {
    return Row(
      children: [
        for (var i = 0; i < tabs.length; i++) ...[
          if (i > 0) const SizedBox(width: 24),
          _Item(
            label: tabs[i].label,
            selected: tabs[i].value == value,
            onTap: () => onChanged(tabs[i].value),
          ),
        ],
      ],
    );
  }
}

class _Item extends StatelessWidget {
  const _Item({required this.label, required this.selected, required this.onTap});
  final String label;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    const bold = TextStyle(
      fontFamily: 'NagaText',
      fontWeight: FontWeight.w700,
      color: NagaColors.ink,
    );
    return MouseRegion(
      cursor: SystemMouseCursors.click,
      child: GestureDetector(
        key: Key('tab-$label'),
        behavior: HitTestBehavior.opaque,
        onTap: onTap,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Padding(
              padding: const EdgeInsets.only(bottom: 8),
              child: Stack(
                alignment: Alignment.centerLeft,
                children: [
                  Visibility(
                    visible: false,
                    maintainSize: true,
                    maintainAnimation: true,
                    maintainState: true,
                    child: Text(label, style: bold),
                  ),
                  Text(
                    label,
                    style: TextStyle(
                      fontFamily: 'NagaText',
                      fontWeight: selected ? FontWeight.w700 : FontWeight.w400,
                      color: NagaColors.ink,
                    ),
                  ),
                ],
              ),
            ),
            SizedBox(
              height: 3,
              width: 32,
              child: ColoredBox(color: selected ? NagaColors.azure : Colors.transparent),
            ),
          ],
        ),
      ),
    );
  }
}
