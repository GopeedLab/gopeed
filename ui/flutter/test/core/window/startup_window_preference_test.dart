import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/downloader_config.dart';
import 'package:gopeed/core/window/startup_window_preference.dart';
import 'package:path/path.dart' as path;

void main() {
  late Directory directory;

  setUp(() async => directory = await Directory.systemTemp.createTemp('gopeed-startup-window'));
  tearDown(() async => directory.delete(recursive: true));

  test('reads back the written mode', () async {
    final preference = StartupWindowPreference(path.join(directory.path, 'storage'));

    for (final mode in StartupWindowMode.values) {
      await preference.write(mode);
      expect(await preference.read(), mode);
    }
  });

  test('falls back to a normal window without a readable value', () async {
    final preference = StartupWindowPreference(directory.path);
    expect(await preference.read(), StartupWindowMode.normal);

    await File(path.join(directory.path, StartupWindowPreference.fileName)).writeAsString('unknown');
    expect(await preference.read(), StartupWindowMode.normal);
  });
}
