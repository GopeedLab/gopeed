import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/app/rpc/host_rpc_service.dart';
import 'package:gopeed/app/rpc/server.dart';

void main() {
  test('legacy create without an ID keeps silent mode and never opens a callback stream', () async {
    final host = HostRpcService.instance;
    final calls = <bool>[];
    final binding = await host.start(
      binding: const RpcBinding(network: 'tcp', address: '127.0.0.1:0'),
      onCreate: (task, silent, panel) async {
        expect(task.req?.url, 'https://example.org/a');
        expect(panel, isNull);
        calls.add(silent);
        return true;
      },
      onShow: (_) async {},
      onForward: ({required method, required path, data, query}) async => null,
    );
    addTearDown(host.stop);
    final client = HttpClient();
    addTearDown(() => client.close(force: true));
    for (final silent in [true, false]) {
      final request = await client.postUrl(Uri.parse('http://${binding.address}/create'));
      request.headers.set('X-Gopeed-Host-Meta', jsonEncode({'silent': silent}));
      request.write(jsonEncode(base64Encode(utf8.encode('{"req":{"url":"https://example.org/a"}}'))));
      final response = await request.close();
      expect(response.statusCode, 200);
      expect(await utf8.decoder.bind(response).join(), isEmpty);
    }
    expect(calls, [true, false]);
  });

  test('create ACK precedes panel events, and events stop with their own panel', () async {
    final host = HostRpcService.instance;
    final binding = await host.start(
      binding: const RpcBinding(network: 'tcp', address: '127.0.0.1:0'),
      onCreate: (_, _, panel) async {
        if (panel?.events == true) {
          // A fast child window can emit an event before the handler returns.
          expect(host.sendPanelEvent(panel!.requestId, 'changed', data: 1), isTrue);
        }
        return true;
      },
      onShow: (_) async {},
      onForward: ({required method, required path, data, query}) async => null,
    );
    addTearDown(host.stop);
    final client = HttpClient();
    addTearDown(() => client.close(force: true));
    Future<HttpClientResponse> open(String id, {required bool events}) async {
      final req = await client.postUrl(Uri.parse('http://${binding.address}/create'));
      req.headers.set('X-Gopeed-Host-Meta', jsonEncode({'_id': id, if (events) 'events': true}));
      if (events) req.headers.set('Accept', 'application/x-ndjson');
      req.write(jsonEncode(base64Encode(utf8.encode('{"req":{"url":"https://example.org/a"}}'))));
      return req.close();
    }

    final plain = await open('plain', events: false);
    expect(plain.statusCode, 200);
    expect(await utf8.decoder.bind(plain).join(), isEmpty);
    expect(host.sendPanelEvent('plain', 'returnToBrowser'), isFalse);
    final response = await open('panel', events: true);
    final lines = StreamIterator(utf8.decoder.bind(response).transform(const LineSplitter()));
    Future<dynamic> next() async {
      expect(await lines.moveNext().timeout(const Duration(seconds: 3)), isTrue);
      return jsonDecode(lines.current);
    }

    expect(await next(), {'_id': 'panel', 'code': 0});
    expect(await next(), {'_id': 'panel', 'type': 'event', 'event': 'changed', 'data': 1});
    expect(host.sendPanelEvent('other', 'returnToBrowser'), isFalse);
    expect(host.sendPanelEvent('panel', 'returnToBrowser'), isTrue);
    expect(host.sendPanelEvent('panel', 'returnToBrowser'), isFalse);
    expect(await next(), {'_id': 'panel', 'type': 'event', 'event': 'returnToBrowser'});
    expect(await lines.moveNext(), isFalse);
  });

  test('show focuses the main window with an optional allowed route', () async {
    final host = HostRpcService.instance;
    final calls = <String?>[];
    final binding = await host.start(
      binding: const RpcBinding(network: 'tcp', address: '127.0.0.1:0'),
      onShow: (route) async => calls.add(route),
      onCreate: (_, _, _) async => throw StateError('Unexpected create'),
      onForward: ({required path, required method, data, query}) async => throw StateError('Unexpected REST'),
    );
    addTearDown(host.stop);
    final client = HttpClient();
    addTearDown(() => client.close(force: true));
    for (final route in [null, '/tasks', '/extensions', '/settings', '/create', '/tasks/id', 'https://example.org']) {
      final req = await client.postUrl(Uri.parse('http://${binding.address}/show'));
      req.write(jsonEncode({'route': ?route}));
      final response = await req.close();
      await response.drain<void>();
      expect(response.statusCode, [null, '/tasks', '/extensions', '/settings'].contains(route) ? 200 : 400);
    }
    expect(calls, [null, '/tasks', '/extensions', '/settings']);
  });

  test('desktop forwards JSON, query keys and business errors across its IPC HTTP handler', () async {
    final calls = <String>[];
    final host = HostRpcService.instance;
    final binding = await host.start(
      binding: const RpcBinding(network: 'tcp', address: '127.0.0.1:0'),
      onCreate: (_, _, _) async => false,
      onShow: (_) async {},
      onForward: ({required path, required method, data, query}) async {
        calls.add(method);
        expect(path, '/api/v1/extensions/test%2Fextension/settings?id=a&id=b');
        expect(data['name'], '中文文件');
        return {'code': 2001, 'msg': '测试错误', 'data': null};
      },
    );
    addTearDown(host.stop);
    final client = HttpClient();
    addTearDown(() => client.close(force: true));
    Future<HttpClientResponse> forward(String path) async {
      final req = await client.postUrl(Uri.parse('http://${binding.address}/forward'));
      req.add(
        utf8.encode(
          jsonEncode({
            'method': 'PUT',
            'path': path,
            'data': {'name': '中文文件'},
          }),
        ),
      );
      return req.close();
    }

    final response = await forward('/api/v1/extensions/test%2Fextension/settings?id=a&id=b');
    expect(response.statusCode, 200);
    expect(jsonDecode(await utf8.decoder.bind(response).join()), {'code': 2001, 'msg': '测试错误', 'data': null});
    for (final invalid in ['https://example.com/api/v1/info', '/api/v1/%2e%2e/outside']) {
      final failure = await forward(invalid);
      expect(failure.statusCode, 400);
      await failure.drain<void>();
    }
    expect(calls, ['PUT']);
  });
}
