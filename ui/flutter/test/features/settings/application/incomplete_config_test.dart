import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/downloader_config.dart';

void main() {
  test('incomplete config defaults to disabled with the .part extension', () {
    final config = DownloaderConfig();
    expect(config.incomplete.enabled, isFalse);
    expect(config.incomplete.dir, isEmpty);
    expect(config.incomplete.extension, '.part');

    final missing = DownloaderConfig().toJson()..remove('incomplete');
    final decoded = DownloaderConfig.fromJson(missing);
    expect(decoded.incomplete.enabled, isFalse);
    expect(decoded.incomplete.dir, isEmpty);
    expect(decoded.incomplete.extension, '.part');
  });

  test('incomplete config round-trips through the api json', () {
    final config = DownloaderConfig()
      ..incomplete = IncompleteConfig(enabled: true, dir: '/cache/incomplete', extension: '.download');

    final json = config.toJson();
    expect(json['incomplete'], {'enabled': true, 'dir': '/cache/incomplete', 'extension': '.download'});

    final decoded = DownloaderConfig.fromJson(json);
    expect(decoded.incomplete.enabled, isTrue);
    expect(decoded.incomplete.dir, '/cache/incomplete');
    expect(decoded.incomplete.extension, '.download');
  });
}
