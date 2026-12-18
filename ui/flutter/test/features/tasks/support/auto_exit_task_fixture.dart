import 'package:gopeed/api/model/task.dart' as api;

api.Task autoExitTask({String id = 'task', String status = 'done', bool uploading = false, String extractStatus = ''}) {
  return api.Task.fromJson({
    'id': id,
    'name': '$id.bin',
    'protocol': 'http',
    'status': status,
    'uploading': uploading,
    'createdAt': '2026-01-01T00:00:00Z',
    'updatedAt': '2026-01-01T00:00:00Z',
    'meta': {
      'req': {'url': 'https://example.com/$id'},
      'opts': {'path': '/downloads', 'name': '$id.bin', 'size': 10},
    },
    'progress': {
      'used': 0,
      'speed': 0,
      'downloaded': 10,
      'uploadSpeed': 0,
      'uploaded': 0,
      'extractStatus': extractStatus,
    },
  });
}
