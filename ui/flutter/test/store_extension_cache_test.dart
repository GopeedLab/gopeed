import 'dart:io';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/store_extension_cache.dart';

void main() {
  test('store pages aggregate and retain public manifests after restart', () async {
    final dir = await Directory.systemTemp.createTemp();
    addTearDown(() => dir.delete(recursive: true));
    final cache = StoreExtensionCache(directory: dir.path);
    expect(await cache.list(), isEmpty);
    const manifest = {
      'browser': {
        'anchors': [
          {
            'id': 'page',
            'urls': ['*://example.org/*'],
          },
        ],
      },
      'scripts': [
        {
          'event': 'onResolve',
          'match': {
            'urls': ['*://example.org/video/*'],
          },
        },
      ],
      'newField': true,
    };
    await Future.wait([
      cache.merge([
        {'id': 'a', 'version': '1'},
        {'id': 'b', 'manifest': null},
      ]),
      cache.merge([
        {'id': 'a', 'version': '2', 'readme': 'ignored', 'manifest': manifest},
        {'id': 'c'},
      ]),
    ]);
    final rows = await StoreExtensionCache(directory: dir.path).list();
    expect(rows, [
      {'identity': 'a', 'version': '2', 'manifest': manifest},
      {'identity': 'b'},
      {'identity': 'c'},
    ]);
  });
}
