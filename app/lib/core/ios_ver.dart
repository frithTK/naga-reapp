class IosVer {
  IosVer(this.major, this.minor, this.patch);
  final int major;
  final int minor;
  final int patch;

  static IosVer parse(String s) {
    final parts = s.split(RegExp(r'[^0-9]+')).where((e) => e.isNotEmpty).take(3).toList();
    int n(int i) => i < parts.length ? int.tryParse(parts[i]) ?? 0 : 0;
    return IosVer(n(0), n(1), n(2));
  }

  bool get isZero => major == 0 && minor == 0 && patch == 0;

  bool lessThan(IosVer other) {
    if (major != other.major) return major < other.major;
    if (minor != other.minor) return minor < other.minor;
    return patch < other.patch;
  }
}

/// True when [minOs] is strictly newer than [deviceOs]. Empty side is not a block.
bool tooNew(String minOs, String deviceOs) {
  if (minOs.trim().isEmpty || deviceOs.trim().isEmpty) return false;
  final min = IosVer.parse(minOs);
  final device = IosVer.parse(deviceOs);
  return device.lessThan(min);
}
