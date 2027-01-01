import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/util/util.dart';
import 'package:path/path.dart' as path;

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test('installAsset stages inside the existing target directory on first install and replacement', () async {
    final dir = await Directory.systemTemp.createTemp('gopeed-host-');
    addTearDown(() => dir.delete(recursive: true));
    final target = File(path.join(dir.path, 'host'));
    const asset = 'assets/icon/icon.svg';
    await Util.installAsset(asset, target.path);
    final original = await target.readAsBytes();
    expect(original, isNotEmpty);
    await target.writeAsString('outdated');
    await Util.installAsset(asset, target.path);
    expect(await target.readAsBytes(), original);
    expect(dir.listSync(), hasLength(1));
  });

  test('installAsset skips rewriting when existing target already matches asset MD5', () async {
    final dir = await Directory.systemTemp.createTemp('gopeed-host-');
    addTearDown(() => dir.delete(recursive: true));
    final target = File(path.join(dir.path, 'host'));
    const asset = 'assets/icon/icon.svg';

    await Util.installAsset(asset, target.path);
    final sentinelTime = DateTime.utc(2020, 1, 1);
    await target.setLastModified(sentinelTime);

    await Util.installAsset(asset, target.path);

    expect((await target.lastModified()).toUtc(), sentinelTime);
    expect(dir.listSync(), hasLength(1));
  });
}
