import 'dart:convert';

import 'package:gopeed/api/model/downloader_config.dart';

DownloaderConfig applyConfigPatch(DownloaderConfig config, Map<String, dynamic> patch) {
  void merge(Map<String, dynamic> target, Map<String, dynamic> changes) {
    changes.forEach((key, value) {
      if (value == null) {
        target.remove(key);
      } else if (value is Map<String, dynamic> && target[key] is Map<String, dynamic>) {
        merge(target[key] as Map<String, dynamic>, value);
      } else {
        target[key] = value;
      }
    });
  }

  final json = jsonDecode(jsonEncode(config)) as Map<String, dynamic>;
  merge(json, patch);
  return DownloaderConfig.fromJson(json);
}
