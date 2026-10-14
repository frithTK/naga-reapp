import 'dart:io';

import 'package:flutter/material.dart';

import '../core/models.dart';

bool isMzstaticArtwork(String? url) {
  if (url == null || url.isEmpty) return false;
  final u = Uri.tryParse(url);
  if (u == null || u.scheme != 'https') return false;
  final host = u.host.toLowerCase();
  return host == 'mzstatic.com' || host.endsWith('.mzstatic.com');
}

class AppGlyph extends StatefulWidget {
  const AppGlyph({super.key, required this.app, this.size = 64});
  final CatalogApp app;
  final double size;

  @override
  State<AppGlyph> createState() => _AppGlyphState();
}

class _AppGlyphState extends State<AppGlyph> {
  static final _ok = <String>{};
  bool _fileFailed = false;
  bool _networkFailed = false;

  @override
  void didUpdateWidget(covariant AppGlyph oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.app.iconPath != widget.app.iconPath) _fileFailed = false;
    if (oldWidget.app.artworkUrl != widget.app.artworkUrl) _networkFailed = false;
  }

  @override
  Widget build(BuildContext context) {
    final path = widget.app.iconPath;
    if (!_fileFailed && path != null && path.isNotEmpty) {
      final known = _ok.contains(path);
      if (known || File(path).existsSync()) {
        if (!known) _ok.add(path);
        final px = (widget.size * MediaQuery.devicePixelRatioOf(context)).round();
        return _frame(
          ClipRRect(
            borderRadius: BorderRadius.circular(widget.size * 0.22),
            child: Image.file(
              File(path),
              width: widget.size,
              height: widget.size,
              fit: BoxFit.cover,
              cacheWidth: px,
              cacheHeight: px,
              filterQuality: FilterQuality.low,
              errorBuilder: (context, error, stack) {
                _markFailed(local: true);
                return _letter();
              },
            ),
          ),
        );
      }
    }

    final art = widget.app.artworkUrl;
    if (!_networkFailed && isMzstaticArtwork(art)) {
      return _frame(
        ClipRRect(
          borderRadius: BorderRadius.circular(widget.size * 0.22),
          child: Image.network(
            art!,
            width: widget.size,
            height: widget.size,
            fit: BoxFit.cover,
            filterQuality: FilterQuality.low,
            errorBuilder: (context, error, stack) {
              _markFailed(local: false);
              return _letter();
            },
          ),
        ),
      );
    }

    return _letter();
  }

  void _markFailed({required bool local}) {
    if (!mounted) return;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) {
        setState(() {
          if (local) {
            _fileFailed = true;
          } else {
            _networkFailed = true;
          }
        });
      }
    });
  }

  Widget _frame(Widget child) {
    return Container(
      width: widget.size,
      height: widget.size,
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(widget.size * 0.22),
        boxShadow: [
          BoxShadow(
            color: const Color(0x1A08151C),
            blurRadius: widget.size * 0.22,
            offset: Offset(0, widget.size * 0.08),
          ),
        ],
      ),
      child: child,
    );
  }

  Widget _letter() {
    final app = widget.app;
    final src = app.name.isNotEmpty ? app.name : app.bundleId;
    final letter = src.isEmpty ? '?' : src.substring(0, 1).toUpperCase();
    return _frame(
      Container(
        width: widget.size,
        height: widget.size,
        alignment: Alignment.center,
        decoration: BoxDecoration(
          color: const Color(0xFFEAF6FF),
          borderRadius: BorderRadius.circular(widget.size * 0.18),
          border: Border.all(color: const Color(0xFFD5E6F2)),
        ),
        child: Text(
          letter,
          style: TextStyle(color: const Color(0xFF080808), fontSize: widget.size * 0.42, fontWeight: FontWeight.w600),
        ),
      ),
    );
  }
}

String formatBytes(int n) {
  if (n <= 0) return '';
  if (n < 1024) return '$n Б';
  if (n < 1024 * 1024) return '${(n / 1024).toStringAsFixed(0)} КБ';
  if (n < 1024 * 1024 * 1024) return '${(n / (1024 * 1024)).toStringAsFixed(1)} МБ';
  return '${(n / (1024 * 1024 * 1024)).toStringAsFixed(2)} ГБ';
}

String formatDate(String raw) {
  if (raw.isEmpty) return '';
  final dt = DateTime.tryParse(raw);
  if (dt == null) return raw;
  const months = [
    'января', 'февраля', 'марта', 'апреля', 'мая', 'июня',
    'июля', 'августа', 'сентября', 'октября', 'ноября', 'декабря',
  ];
  return '${dt.day} ${months[dt.month - 1]} ${dt.year}';
}
