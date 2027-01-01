import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/features/tasks/application/tasks_controller.dart';
import 'package:gopeed/features/tasks/domain/task_record.dart';

void main() {
  double? progress(List<TaskRecord> tasks) => TasksState(tasks: tasks).activeDownloadProgress;

  test('idle queues have no progress', () {
    expect(progress([]), isNull);
    expect(progress([_task(status: TaskStatus.paused), _task(status: TaskStatus.completed)]), isNull);
  });

  test('uses byte-weighted progress across active downloads', () {
    expect(progress([_task(size: 100, downloaded: 50), _task(size: 900, downloaded: 0)]), 0.05);
  });

  test('paused, failed, completed, and waiting tasks do not contribute', () {
    expect(
      progress([
        _task(size: 100, downloaded: 25),
        _task(status: TaskStatus.paused, size: 900, downloaded: 900),
        _task(status: TaskStatus.failed, size: 900, downloaded: 900),
        _task(status: TaskStatus.completed, size: 900, downloaded: 900),
        _task(waiting: true, size: 900, downloaded: 900),
      ]),
      0.25,
    );
  });

  test('a completed torrent that is seeding does not contribute', () {
    expect(progress([_task(status: TaskStatus.completed, uploading: true)]), isNull);
  });

  test('uses group members once and respects each member status', () {
    final group = _task(
      size: 1000,
      downloaded: 950,
      members: [
        _task(size: 100, downloaded: 50),
        _task(status: TaskStatus.paused, size: 900, downloaded: 900),
      ],
    );
    expect(progress([group, _task(size: 100, downloaded: 0)]), 0.25);
  });

  for (final size in <int?>[null, 0, -1]) {
    test('an active download with total $size has no reliable combined percentage', () {
      expect(progress([_task(size: 100, downloaded: 50), _task(size: size)]), isNull);
    });
  }

  test('unknown totals on inactive tasks do not hide active progress', () {
    expect(progress([_task(size: 100, downloaded: 25), _task(status: TaskStatus.paused, size: null)]), 0.25);
  });

  test('clamps each task before aggregation', () {
    expect(progress([_task(size: 100, downloaded: 150), _task(size: 100, downloaded: -50)]), 0.5);
  });

  test('reserves 100 percent until active tasks finish', () {
    expect(progress([_task(size: 100, downloaded: 100)]), 0.99);
  });

  test('large task totals do not overflow', () {
    const size = 1 << 62;
    expect(progress([_task(size: size, downloaded: size ~/ 2), _task(size: size, downloaded: size ~/ 2)]), 0.5);
  });
}

TaskRecord _task({
  TaskStatus status = TaskStatus.downloading,
  int? size = 100,
  int downloaded = 0,
  bool waiting = false,
  bool uploading = false,
  List<TaskRecord> members = const [],
}) => TaskRecord(
  id: 'task',
  name: 'file.bin',
  status: status,
  downloaded: '$downloaded',
  downloadedBytes: downloaded,
  totalBytes: size,
  waiting: waiting,
  uploading: uploading,
  uploadSpeed: uploading ? '1 KB/s' : null,
  isGroup: members.isNotEmpty,
  members: members,
  url: 'https://example.com/file.bin',
  storagePath: '/downloads/file.bin',
  files: const [],
);
