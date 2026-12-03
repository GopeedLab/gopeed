import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/downloader_config.dart';
import 'package:gopeed/core/entry/app_startup_options.dart';

void main() {
  test('starts hidden for the launch-at-startup flag', () {
    expect(AppStartupOptions.fromArgs(const ['--hidden']).hidden, isTrue);
  });

  test('starts hidden for the browser host silent wake URI', () {
    expect(AppStartupOptions.fromArgs(const ['gopeed:?hidden=true']).hidden, isTrue);
    expect(AppStartupOptions.fromArgs(const ['gopeed:///?hidden=true']).hidden, isTrue);
  });

  test('does not hide task and extension deep links', () {
    expect(AppStartupOptions.fromArgs(const ['gopeed:///create?hidden=true']).hidden, isFalse);
    expect(AppStartupOptions.fromArgs(const ['gopeed:///extension']).hidden, isFalse);
  });

  test('merges a platform-provided initial URI before the window is shown', () {
    final options = AppStartupOptions.fromArgs(const []);

    expect(options.withInitialUri(Uri.parse('gopeed:?hidden=true')).hidden, isTrue);
    expect(options.withInitialUri(Uri.parse('gopeed:///create')).hidden, isFalse);
  });

  test('applies the startup window setting', () {
    final options = AppStartupOptions.fromArgs(const []);

    final normal = options.withWindowMode(StartupWindowMode.normal);
    expect((normal.hidden, normal.minimized), (false, false));
    final minimized = options.withWindowMode(StartupWindowMode.minimized);
    expect((minimized.hidden, minimized.minimized), (false, true));
    final tray = options.withWindowMode(StartupWindowMode.tray);
    expect((tray.hidden, tray.minimized), (true, false));
  });

  test('keeps a hidden start hidden whatever the setting is', () {
    final options = AppStartupOptions.fromArgs(const ['--hidden']).withWindowMode(StartupWindowMode.minimized);

    expect((options.hidden, options.minimized), (true, false));
  });

  test('persists the startup window setting in the extra config', () {
    expect(ExtraConfig.fromJson({}).startupWindowMode, StartupWindowMode.normal);
    expect(ExtraConfig.fromJson({'startupWindowMode': 'unknown'}).startupWindowMode, StartupWindowMode.normal);
    final json = ExtraConfig(startupWindowMode: StartupWindowMode.tray).toJson();
    expect(ExtraConfig.fromJson(json).startupWindowMode, StartupWindowMode.tray);
  });

  test('recognizes only the root hidden wake URI', () {
    expect(isSilentGopeedWakeUri(Uri.parse('gopeed:?hidden=true')), isTrue);
    expect(isSilentGopeedWakeUri(Uri.parse('gopeed:///?hidden=true')), isTrue);
    expect(isSilentGopeedWakeUri(Uri.parse('gopeed:///create?hidden=true')), isFalse);
    expect(isSilentGopeedWakeUri(Uri.parse('https://example.com/?hidden=true')), isFalse);
  });
}
