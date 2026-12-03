import 'dart:io';

import 'package:path/path.dart' as path;

import '../../api/model/downloader_config.dart';

/// A copy of [ExtraConfig.startupWindowMode] kept next to the app storage. The
/// main window is set up before the backend config can be read, so startup
/// reads this copy and the platform controller refreshes it from the config.
class StartupWindowPreference {
  const StartupWindowPreference(this.storageDir);

  static const fileName = 'startup_window';

  final String storageDir;

  File get _file => File(path.join(storageDir, fileName));

  Future<StartupWindowMode> read() async {
    try {
      final value = (await _file.readAsString()).trim();
      return StartupWindowMode.values.asNameMap()[value] ?? StartupWindowMode.normal;
    } on FileSystemException {
      return StartupWindowMode.normal;
    }
  }

  Future<void> write(StartupWindowMode mode) async {
    await _file.parent.create(recursive: true);
    await _file.writeAsString(mode.name, flush: true);
  }
}
