/// Reasons a task rename name is rejected by the common client/backend rules.
enum FileNameValidationError { empty, invalidName, pathSeparator, invalidCharacter, trailingDot, reservedDeviceName }

const _windowsReservedDeviceNames = {'CON', 'PRN', 'AUX', 'NUL'};

bool _isWindowsReservedDeviceName(String name) {
  final dot = name.indexOf('.');
  final base = (dot >= 0 ? name.substring(0, dot) : name).trim().toUpperCase();
  if (_windowsReservedDeviceNames.contains(base)) return true;
  return RegExp(r'^(COM|LPT)[1-9]$').hasMatch(base);
}

/// Validates a task rename name using the same common rules as the Go backend.
/// The backend remains authoritative for filesystem limits and name conflicts.
FileNameValidationError? validateFileName(String rawName) {
  final name = rawName.trim();
  if (name.isEmpty) return FileNameValidationError.empty;
  if (name == '.' || name == '..' || name.contains('\u0000')) return FileNameValidationError.invalidName;
  if (name.contains('/') || name.contains('\\')) return FileNameValidationError.pathSeparator;
  if (RegExp(r'[*?"<>|:]').hasMatch(name)) return FileNameValidationError.invalidCharacter;
  if (name.endsWith('.')) return FileNameValidationError.trailingDot;
  if (_isWindowsReservedDeviceName(name)) return FileNameValidationError.reservedDeviceName;
  return null;
}
