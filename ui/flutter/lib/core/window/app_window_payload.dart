import 'dart:convert';

enum AppWindowType { main, createTask, downloadProgress }

class BrowserPanel {
  const BrowserPanel(this.requestId, {this.events = false});
  final String requestId;
  final bool events;
}

class AppWindowPayload {
  const AppWindowPayload({required this.type, this.data = const {}});

  factory AppWindowPayload.main() => const AppWindowPayload(type: AppWindowType.main);

  factory AppWindowPayload.downloadProgress(String taskId) =>
      AppWindowPayload(type: AppWindowType.downloadProgress, data: {'taskId': taskId});

  factory AppWindowPayload.createTask({
    Map<String, dynamic>? createTask,
    BrowserPanel? panel,
    String? downloadProgressSession,
  }) => AppWindowPayload(
    type: AppWindowType.createTask,
    data: {
      'createTask': ?createTask,
      if (panel != null) 'requestId': panel.requestId,
      if (panel?.events == true) 'events': true,
      if (downloadProgressSession != null && downloadProgressSession.isNotEmpty)
        'downloadProgressSession': downloadProgressSession,
    },
  );

  factory AppWindowPayload.fromRaw(String raw) {
    if (raw.trim().isEmpty) {
      return AppWindowPayload.main();
    }

    try {
      final decoded = jsonDecode(raw);
      if (decoded is Map<String, dynamic>) {
        final type = switch ((decoded['type'] ?? '').toString()) {
          'create_task' => AppWindowType.createTask,
          'download_progress' when decoded['taskId'] is String && (decoded['taskId'] as String).isNotEmpty =>
            AppWindowType.downloadProgress,
          _ => AppWindowType.main,
        };
        return AppWindowPayload(type: type, data: decoded);
      }
    } catch (_) {
      // Ignore invalid payload and fallback to main.
    }

    return AppWindowPayload.main();
  }

  final AppWindowType type;
  final Map<String, dynamic> data;

  String get taskId => data['taskId'] is String ? data['taskId'] as String : '';

  String? get downloadProgressSession {
    final value = data['downloadProgressSession'];
    return value is String && value.isNotEmpty ? value : null;
  }

  BrowserPanel? get browserPanel {
    final id = data['requestId'];
    return id is String && id.isNotEmpty ? BrowserPanel(id, events: data['events'] == true) : null;
  }

  Map<String, dynamic>? get createTask {
    final raw = data['createTask'];
    return raw is Map<String, dynamic> ? raw : null;
  }

  String toRaw() {
    return jsonEncode({
      'type': switch (type) {
        AppWindowType.main => 'main',
        AppWindowType.createTask => 'create_task',
        AppWindowType.downloadProgress => 'download_progress',
      },
      ...data,
    });
  }
}
