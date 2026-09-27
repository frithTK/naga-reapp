List<String> rememberEmail(List<String> existing, String raw) {
  final email = raw.trim();
  if (email.isEmpty) return List<String>.from(existing);
  final next = existing.where((e) => e.toLowerCase() != email.toLowerCase()).toList();
  next.insert(0, email);
  return next;
}

bool prefsTextHasSecret(String text) {
  final lower = text.toLowerCase();
  if (lower.contains('password') || lower.contains('auth_code')) return true;
  return RegExp(r'\b\d{6}\b').hasMatch(text);
}
