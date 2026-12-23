import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../api/model/create_task.dart';

import '../../../core/window/app_window_payload.dart';

typedef PendingCreateInput = ({CreateTask task, BrowserPanel? panel});

final pendingCreateTaskProvider = NotifierProvider<PendingCreateTask, PendingCreateInput?>(PendingCreateTask.new);

class PendingCreateTask extends Notifier<PendingCreateInput?> {
  @override
  PendingCreateInput? build() => null;

  void set(CreateTask task, {BrowserPanel? panel}) {
    state = (task: task, panel: panel);
  }

  void clear() {
    state = null;
  }
}
