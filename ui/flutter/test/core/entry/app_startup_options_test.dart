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

  test('maps each startup window setting to an action', () {
    const options = AppStartupOptions(hidden: false);

    expect(options.windowAction(StartupWindowMode.normal), StartupWindowAction.show);
    expect(options.windowAction(StartupWindowMode.minimized), StartupWindowAction.minimize);
    expect(options.windowAction(StartupWindowMode.tray), StartupWindowAction.hide);
  });

  test('keeps a hidden start hidden and shows the window for a link', () {
    final hidden = AppStartupOptions.fromArgs(const ['--hidden']);
    final link = AppStartupOptions.fromArgs(const []).withInitialUri(Uri.parse('magnet:?xt=urn:btih:0'));

    for (final mode in StartupWindowMode.values) {
      expect(hidden.windowAction(mode), StartupWindowAction.hide);
      expect(link.windowAction(mode), StartupWindowAction.show);
    }
  });

  test('takes the former menubar switch over until a mode is picked', () {
    expect(ExtraConfig.fromJson({}).resolveStartupWindowMode(), StartupWindowMode.normal);
    expect(ExtraConfig.fromJson({'runAsMenubarApp': true}).resolveStartupWindowMode(), StartupWindowMode.tray);
    final picked = ExtraConfig(runAsMenubarApp: true, startupWindowMode: StartupWindowMode.normal);
    expect(ExtraConfig.fromJson(picked.toJson()).resolveStartupWindowMode(), StartupWindowMode.normal);
    expect(ExtraConfig().toJson().containsKey('startupWindowMode'), isFalse);
  });

  test('recognizes only the root hidden wake URI', () {
    expect(isSilentGopeedWakeUri(Uri.parse('gopeed:?hidden=true')), isTrue);
    expect(isSilentGopeedWakeUri(Uri.parse('gopeed:///?hidden=true')), isTrue);
    expect(isSilentGopeedWakeUri(Uri.parse('gopeed:///create?hidden=true')), isFalse);
    expect(isSilentGopeedWakeUri(Uri.parse('https://example.com/?hidden=true')), isFalse);
  });
}
