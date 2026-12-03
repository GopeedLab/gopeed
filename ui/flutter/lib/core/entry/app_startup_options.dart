import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../api/model/downloader_config.dart';

final appStartupOptionsProvider = Provider<AppStartupOptions>((_) => const AppStartupOptions(hidden: false));

class AppStartupOptions {
  const AppStartupOptions({required this.hidden, this.minimized = false});

  factory AppStartupOptions.fromArgs(List<String> args) {
    return AppStartupOptions(
      hidden: args.contains('--hidden') || args.map(Uri.tryParse).whereType<Uri>().any(isSilentGopeedWakeUri),
    );
  }

  final bool hidden;
  final bool minimized;

  AppStartupOptions withInitialUri(Uri? uri) {
    return AppStartupOptions(hidden: hidden || (uri != null && isSilentGopeedWakeUri(uri)));
  }

  /// Applies the user's startup window setting. An already hidden start, such
  /// as launch at startup, stays hidden.
  AppStartupOptions withWindowMode(StartupWindowMode mode) {
    if (hidden) return this;
    return AppStartupOptions(hidden: mode == StartupWindowMode.tray, minimized: mode == StartupWindowMode.minimized);
  }
}

bool isSilentGopeedWakeUri(Uri uri) {
  if (uri.scheme.toLowerCase() != 'gopeed' || uri.queryParameters['hidden'] != 'true') {
    return false;
  }
  return uri.path.isEmpty || uri.path == '/';
}
