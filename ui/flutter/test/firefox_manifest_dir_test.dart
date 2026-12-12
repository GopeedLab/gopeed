import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/util/browser_extension_host/firefox_manifest_dir.dart';

void main() {
  test('keeps ~/.mozilla when it exists', () {
    expect(
      firefoxLinuxManifestDir(home: '/home/u', xdgConfigHome: '/home/u/cfg', legacyDirExists: true),
      '/home/u/.mozilla/native-messaging-hosts',
    );
  });

  test('uses XDG_CONFIG_HOME without ~/.mozilla', () {
    expect(
      firefoxLinuxManifestDir(home: '/home/u', xdgConfigHome: '/home/u/cfg', legacyDirExists: false),
      '/home/u/cfg/mozilla/native-messaging-hosts',
    );
  });

  test('falls back to ~/.config when XDG_CONFIG_HOME is unset, empty or relative', () {
    for (final value in [null, '', 'relative/config']) {
      expect(
        firefoxLinuxManifestDir(home: '/home/u', xdgConfigHome: value, legacyDirExists: false),
        '/home/u/.config/mozilla/native-messaging-hosts',
      );
    }
  });
}
