import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:window_manager/window_manager.dart';

import '../../core/window/taskbar_progress.dart';
import '../../features/tasks/application/tasks_controller.dart';
import '../../util/log_util.dart';

/// Owned by the main window after its native window and backend are ready.
final taskbarProgressControllerProvider = Provider.autoDispose<void>((ref) {
  if (kIsWeb || defaultTargetPlatform != TargetPlatform.windows) return;

  final progress = TaskbarProgress(
    setProgress: windowManager.setProgressBar,
    onError: (error, stackTrace) => logger.w('taskbar progress update failed', error, stackTrace),
  );
  unawaited(progress.update(null));
  ref.onDispose(() => unawaited(progress.dispose()));
  ref.listen(tasksControllerProvider, (_, next) {
    final snapshot = next.asData;
    if (snapshot != null) {
      unawaited(progress.update(snapshot.value.activeDownloadProgress));
    }
  }, fireImmediately: true);
});
