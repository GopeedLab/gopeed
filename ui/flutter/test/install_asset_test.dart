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
}
