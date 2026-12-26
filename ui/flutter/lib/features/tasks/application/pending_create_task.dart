import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../api/model/create_task.dart';

import '../../../core/window/app_window_payload.dart';

typedef PendingCreateInput = ({CreateTask task, BrowserPanel? panel, CreateTaskSource source});

final pendingCreateTaskProvider = NotifierProvider<PendingCreateTask, PendingCreateInput?>(PendingCreateTask.new);

class PendingCreateTask extends Notifier<PendingCreateInput?> {
  @override
  PendingCreateInput? build() => null;

  void set(CreateTask task, {BrowserPanel? panel, CreateTaskSource source = CreateTaskSource.manual}) {
    state = (task: task, panel: panel, source: source);
  }

  void clear() {
    state = null;
  }
}
