import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../api/model/downloader_config.dart';

final appStartupOptionsProvider = Provider<AppStartupOptions>((_) => const AppStartupOptions(hidden: false));

class AppStartupOptions {
  const AppStartupOptions({required this.hidden, this.openedFromLink = false});

  factory AppStartupOptions.fromArgs(List<String> args) {
    return AppStartupOptions(
      hidden: args.contains('--hidden') || args.map(Uri.tryParse).whereType<Uri>().any(isSilentGopeedWakeUri),
    );
  }

  final bool hidden;

  /// The user opened a link or a file with the app.
  final bool openedFromLink;

  AppStartupOptions withInitialUri(Uri? uri) {
    final silent = uri != null && isSilentGopeedWakeUri(uri);
    return AppStartupOptions(hidden: hidden || silent, openedFromLink: uri != null && !silent);
  }

  /// What to do with the main window once the config is known. A hidden start,
  /// such as launch at startup, stays hidden whatever the setting is.
  StartupWindowAction windowAction(StartupWindowMode mode) {
    if (hidden) return StartupWindowAction.hide;
    if (openedFromLink) return StartupWindowAction.show;
    return switch (mode) {
      StartupWindowMode.normal => StartupWindowAction.show,
      StartupWindowMode.minimized => StartupWindowAction.minimize,
      StartupWindowMode.tray => StartupWindowAction.hide,
    };
  }
}

enum StartupWindowAction { show, minimize, hide }

bool isSilentGopeedWakeUri(Uri uri) {
  if (uri.scheme.toLowerCase() != 'gopeed' || uri.queryParameters['hidden'] != 'true') {
    return false;
  }
  return uri.path.isEmpty || uri.path == '/';
}
