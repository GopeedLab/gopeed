import 'dart:convert';

/// Detach lists and maps that generated toJson methods may return by reference.
Map<String, dynamic> configSnapshot(Object value) => jsonDecode(jsonEncode(value)) as Map<String, dynamic>;

/// Objects merge by key. Lists are atomic and removed keys become null.
Map<String, dynamic> configDiff(Map<String, dynamic> before, Map<String, dynamic> after) {
  final patch = <String, dynamic>{
    for (final key in before.keys)
      if (!after.containsKey(key)) key: null,
  };
  for (final entry in after.entries) {
    final previous = before[entry.key];
    final value = entry.value;
    if (previous is Map<String, dynamic> && value is Map<String, dynamic>) {
      final changes = configDiff(previous, value);
      if (changes.isNotEmpty) patch[entry.key] = changes;
    } else if (previous != value && (value is! List || jsonEncode(previous) != jsonEncode(value))) {
      patch[entry.key] = value;
    }
  }
  return patch;
}
