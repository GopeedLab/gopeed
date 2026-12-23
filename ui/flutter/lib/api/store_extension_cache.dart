import 'dart:convert';
import 'dart:io';

import 'package:path/path.dart' as path;

import '../util/util.dart';

/// Desktop discovery snapshot, independent of the short-lived store page cache.
class StoreExtensionCache {
  StoreExtensionCache({this.directory});
  final String? directory;
  static final instance = StoreExtensionCache();
  Future<void> _pending = Future.value();

  File get _file => File(path.join(directory ?? Util.getStorageDir(), 'store-extensions.json'));

  Future<List<dynamic>> _read() async {
    try {
      return jsonDecode(await _file.readAsString()) as List<dynamic>;
    } on FileSystemException {
      return [];
    } on FormatException {
      return [];
    } on TypeError {
      return [];
    }
  }

  Future<List<dynamic>> list() async {
    await _pending;
    return _read();
  }

  Future<void> merge(List<dynamic> page) {
    if (directory == null && !Util.isDesktop()) return Future.value();
    return _pending = _pending.then((_) async {
      try {
        final items = <String, dynamic>{
          for (final item in await _read())
            if (item is Map && item['identity'] is String) item['identity'] as String: item,
        };
        for (final row in page.whereType<Map>()) {
          final id = row['id'];
          if (id is! String || id.isEmpty) continue;
          items[id] = {
            'identity': id,
            for (final key in ['name', 'title', 'description', 'version', 'icon', 'author', 'repoUrl'])
              if (row[key] is String) key: row[key],
            if (row['manifest'] is Map) 'manifest': row['manifest'],
          };
        }
        final file = _file;
        final tmp = File('${file.path}.tmp');
        await tmp.writeAsString(jsonEncode(items.values.toList()), flush: true);
        await tmp.rename(file.path);
      } on Exception {
        // A cache write failure must never break store browsing.
      }
    });
  }
}
