import 'dart:io';

// Platform.operatingSystemVersion queries WMI on Windows without an internal
// cache, and the window frame reads it on every rebuild.
final String? _operatingSystemVersion = Platform.operatingSystemVersion;

String? get currentOperatingSystemVersion => _operatingSystemVersion;
