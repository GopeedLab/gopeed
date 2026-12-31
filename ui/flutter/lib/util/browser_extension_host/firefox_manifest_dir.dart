import 'package:path/path.dart' as path;

/// Directory holding the Firefox native messaging manifest on Linux.
///
/// `~/.mozilla` stays in use for anyone who already has it, and everyone else gets
/// `$XDG_CONFIG_HOME/mozilla` so Firefox does not find a directory it left out.
String firefoxLinuxManifestDir({required String home, String? xdgConfigHome, required bool legacyDirExists}) {
  if (legacyDirExists) {
    return path.join(home, '.mozilla', 'native-messaging-hosts');
  }
  final configHome = xdgConfigHome != null && path.isAbsolute(xdgConfigHome)
      ? xdgConfigHome
      : path.join(home, '.config');
  return path.join(configHome, 'mozilla', 'native-messaging-hosts');
}
