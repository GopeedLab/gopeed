import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/api.dart' as api;
import 'package:gopeed/api/model/downloader_config.dart';
import 'package:gopeed/core/capabilities/app_capabilities.dart';
import 'package:gopeed/core/network/gopeed/gopeed_transport.dart';

import '../../config_patch_backend.dart';

void main() {
  final host = LocalAppCapabilities.instance;
  late _ConfigTransport transport;

  setUp(() {
    transport = _ConfigTransport();
    api.setTransportForTesting(transport);
  });

  test('saving recent directories trims, moves to front, dedupes and caps at ten', () async {
    final storage = host.capabilities.storage;

    await storage.saveRecentDownloadDirectory('  /a  ');
    await storage.saveRecentDownloadDirectory('/b');
    await storage.saveRecentDownloadDirectory('/a');
    expect(transport.config.extra.recentDownloadDirectories, ['/a', '/b']);

    await storage.saveRecentDownloadDirectory('   ');
    expect(transport.config.extra.recentDownloadDirectories, ['/a', '/b']);

    for (var index = 0; index < 12; index++) {
      await storage.saveRecentDownloadDirectory('/dir-$index');
    }
    final saved = await storage.getRecentDownloadDirectories();
    expect(saved, hasLength(kMaxRecentDownloadDirectories));
    expect(saved.first, '/dir-11');
    expect(saved.last, '/dir-2');
    expect(saved, normalizeRecentDownloadDirectories(saved));
  });

  test('a partial config save preserves the recent directories owned by storage', () async {
    await host.capabilities.storage.saveRecentDownloadDirectory('/recent');
    final snapshot = await host.capabilities.gopeed.getConfig();
    snapshot.maxRunning = 5;
    snapshot.extra.recentDownloadDirectories = ['/stale'];

    await host.capabilities.gopeed.patchConfig({
      'maxRunning': snapshot.maxRunning,
      'downloadDir': snapshot.downloadDir,
    });

    expect(transport.config.maxRunning, 5);
    expect(transport.config.extra.recentDownloadDirectories, ['/recent']);
    expect(await host.capabilities.storage.getRecentDownloadDirectories(), ['/recent']);
  });

  test('a legacy config without recent directories reads as empty', () async {
    transport.config = DownloaderConfig(downloadDir: '/downloads');
    final json = jsonDecode(jsonEncode(transport.config)) as Map<String, dynamic>;
    (json['extra'] as Map<String, dynamic>).remove('recentDownloadDirectories');
    transport.config = DownloaderConfig.fromJson(json);

    expect(await host.capabilities.storage.getRecentDownloadDirectories(), isEmpty);
  });
}

class _ConfigTransport implements GopeedTransport {
  DownloaderConfig config = DownloaderConfig(downloadDir: '/downloads');

  @override
  Future<dynamic> request(
    String path, {
    String method = 'GET',
    dynamic data,
    Map<String, dynamic>? queryParameters,
  }) async {
    if (path != 'api/v1/config') throw StateError('Unexpected request: $method $path');
    if (method == 'GET') {
      return {'code': 0, 'data': jsonDecode(jsonEncode(config))};
    }
    expect(method, 'PATCH');
    config = applyConfigPatch(config, data as Map<String, dynamic>);
    return {'code': 0};
  }

  @override
  String join(String path) => path;
}
