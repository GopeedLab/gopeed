import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/app/rpc/host_rpc_service.dart';
import 'package:gopeed/app/rpc/server.dart';

void main() {
  test('desktop forwards JSON, query keys and business errors across its IPC HTTP handler', () async {
    final calls = <String>[];
    final host = HostRpcService.instance;
    final binding = await host.start(
      binding: const RpcBinding(network: 'tcp', address: '127.0.0.1:0'),
      onCreate: (_, _) async {},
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
