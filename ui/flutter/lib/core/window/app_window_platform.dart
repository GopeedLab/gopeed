import 'app_window_platform_stub.dart' if (dart.library.io) 'app_window_platform_io.dart' as platform;

/// The host OS version string, or null when the platform does not report one.
String? get currentOperatingSystemVersion => platform.currentOperatingSystemVersion;

/// First Windows build whose DWM composites rounded window corners.
const int kWindows11FirstBuild = 22000;

/// Extracts the Windows build number from a `Platform.operatingSystemVersion`
/// string.
///
/// Dart reports Windows versions as `"Windows 11 Home" 10.0 (Build 22631)`.
/// Older or vendor strings may instead contain a dotted `10.0.<build>` number.
int? parseWindowsBuildNumber(String? operatingSystemVersion) {
  if (operatingSystemVersion == null) {
    return null;
  }
  final parenthesized = RegExp(r'\(Build\s+(\d+)\)', caseSensitive: false).firstMatch(operatingSystemVersion);
  if (parenthesized != null) {
    return int.tryParse(parenthesized.group(1)!);
  }
  final dotted = RegExp(r'\b10\.0\.(\d+)\b').firstMatch(operatingSystemVersion);
  if (dotted != null) {
    return int.tryParse(dotted.group(1)!);
  }
  return null;
}

/// Whether Windows DWM natively rounds and composites this window's corners.
///
/// Windows 10 has no native rounded corners or transparent window compositing,
/// so clipping to a rounded rectangle there exposes uncomposited corner pixels
/// (#1812). Unknown versions fall back to square, opaque corners.
bool supportsRoundedWindowCorners(String? operatingSystemVersion) {
  final build = parseWindowsBuildNumber(operatingSystemVersion);
  return build != null && build >= kWindows11FirstBuild;
}
