import 'package:flutter/foundation.dart';

abstract final class AppWindowChrome {
  static bool get isDesktopWindow =>
      !kIsWeb &&
      (defaultTargetPlatform == TargetPlatform.windows ||
          defaultTargetPlatform == TargetPlatform.macOS ||
          defaultTargetPlatform == TargetPlatform.linux);

  // Disposing a Linux child engine can break rendering in the main window (#1751).
  static bool get supportsChildWindows => isDesktopWindow && defaultTargetPlatform != TargetPlatform.linux;

  static bool get usesCustomChrome =>
      !kIsWeb && (defaultTargetPlatform == TargetPlatform.windows || defaultTargetPlatform == TargetPlatform.linux);

  /// Whether the platform opens a finished download with its registered viewer.
  ///
  /// Mobile has no file manager to reveal into. Web is excluded on purpose: its
  /// `FileExplorer` is a stub that always fails, so the action there could only
  /// raise an error toast.
  static bool get opensFilesWithViewer => opensFilesWithViewerFor(web: kIsWeb, platform: defaultTargetPlatform);

  static bool opensFilesWithViewerFor({required bool web, required TargetPlatform platform}) {
    return !web && (platform == TargetPlatform.android || platform == TargetPlatform.iOS);
  }

  static bool get reservesHeaderInset => reservesHeaderInsetFor(web: kIsWeb, platform: defaultTargetPlatform);

  static bool reservesHeaderInsetFor({required bool web, required TargetPlatform platform}) {
    return web ||
        platform == TargetPlatform.windows ||
        platform == TargetPlatform.macOS ||
        platform == TargetPlatform.linux;
  }

  static bool get clipsRoundedCorners => !kIsWeb && defaultTargetPlatform == TargetPlatform.windows;
}
