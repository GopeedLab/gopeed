import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:dio/dio.dart';

import '../../api/model/create_task.dart';
import '../../api/model/result.dart';
import '../../api/store_extension_cache.dart';
import '../../core/window/app_window_payload.dart';
import 'server.dart';

typedef HostCreateHandler = Future<bool> Function(CreateTask createTask, bool silent, BrowserPanel? panel);

typedef HostForwardHandler =
    Future<dynamic> Function({required String path, required String method, dynamic data, Map<String, dynamic>? query});

class HostRpcService {
  HostRpcService._();

  static final HostRpcService instance = HostRpcService._();

  RpcServerHandle? _server;
  final _panels = <String, StreamController<Map<String, dynamic>>>{};

  bool sendPanelEvent(String id, String event, {Object? data}) {
    final stream = _panels[id];
    if (stream == null || stream.isClosed || event.isEmpty) return false;
    stream.add({'_id': id, 'type': 'event', 'event': event, 'data': ?data});
    if (event == 'closed' || event == 'returnToBrowser') unawaited(stream.close());
    return true;
  }

  Future<RpcBinding> start({
    required HostCreateHandler onCreate,
    required Future<void> Function(String? route) onShow,
    required HostForwardHandler onForward,
    RpcBinding? binding,
  }) async {
    if (_server != null) {
      return _server!.binding;
    }
    _server = await startRpcServer(
      binding: binding,
      routes: {
        '/store/extensions': (ctx) async {
          await ctx.writeJSON({'items': await StoreExtensionCache.instance.list()});
        },
        '/show': (ctx) async {
          final route = (await ctx.readJSON())['route'];
          if (route != null && !const {'/', '/tasks', '/extensions', '/settings'}.contains(route)) {
            await ctx.writeError('Unsupported app route', 400);
            return;
          }
          await onShow(route as String?);
        },
        '/create': (ctx) async {
          final meta = ctx.request.headers['X-Gopeed-Host-Meta']?.firstOrNull ?? '{}';
          final jsonMeta = jsonDecode(meta);
          final silent = jsonMeta['silent'] as bool? ?? false;
          final params = await ctx.readText();
          final createTask = CreateTask.fromJson(_decodeParams(params));
          final id = jsonMeta['_id'] as String?;
          final requested =
              !silent && jsonMeta['events'] == true && ctx.request.headers.value('Accept') == 'application/x-ndjson';
          if (id == null || !requested || _panels.length >= 64 || _panels.containsKey(id)) {
            await onCreate(createTask, silent, id == null ? null : BrowserPanel(id));
            return;
          }

          final stream = StreamController<Map<String, dynamic>>();
          _panels[id] = stream;
          void close() {
            if (!stream.isClosed) unawaited(stream.close());
          }

          final expiry = Timer(const Duration(minutes: 30), close);
          unawaited(ctx.response.done.then<void>((_) => close(), onError: (Object _) => close()));
          try {
            final opened = await onCreate(createTask, silent, BrowserPanel(id, events: true));
            if (!opened) return;
            ctx.response.headers.contentType = ContentType('application', 'x-ndjson', charset: 'utf-8');
            ctx.response.bufferOutput = false;
            ctx.response.writeln(jsonEncode({'_id': id, 'code': 0}));
            await ctx.response.flush();
            await for (final event in stream.stream) {
              ctx.response.writeln(jsonEncode(event));
              await ctx.response.flush();
            }
          } finally {
            expiry.cancel();
            _panels.remove(id);
            close();
          }
        },
        '/forward': (ctx) async {
          try {
            final body = await ctx.readJSON();
            final method = (body['method'] as String?)?.toUpperCase() ?? 'GET';
            final path = (body['path'] as String?) ?? '/';
            final uri = Uri.tryParse(path);
            final segments = Uri.decodeComponent(path.split('?').first).split('/');
            if (!const {'GET', 'POST', 'PUT', 'PATCH', 'DELETE'}.contains(method) ||
                !path.startsWith('/api/v1/') ||
                uri == null ||
                uri.hasScheme ||
                uri.hasAuthority ||
                uri.hasFragment ||
                segments.any((part) => part == '.' || part == '..' || part.contains(r'\'))) {
              await ctx.writeError('Invalid Gopeed API request', 400);
              return;
            }
            final data = body['data'];
            final query = body['query'] as Map<String, dynamic>?;
            final response = await onForward(path: path, method: method, data: data, query: query);
            if (response is Map<String, dynamic>) {
              await ctx.writeJSON(response);
            } else {
              await ctx.writeJSON((response as dynamic).data);
            }
          } catch (e) {
            if (e is DioException && e.response != null) {
              await ctx.writeJSON(e.response!.data);
            } else {
              await ctx.writeJSON(Result(code: 1, msg: e.toString()).toJson());
            }
          }
        },
      },
    );
    return _server!.binding;
  }

  Future<void> stop() async {
    for (final stream in _panels.values) {
      if (!stream.isClosed) unawaited(stream.close());
    }
    final server = _server;
    _server = null;
    if (server != null) {
      await server.close();
    }
  }

  Map<String, dynamic> _decodeParams(String params) {
    final safeParams = params.replaceAll('"', '').replaceAll(' ', '+');
    final paramsJson = String.fromCharCodes(base64Decode(base64.normalize(safeParams)));
    return jsonDecode(paramsJson);
  }
}
