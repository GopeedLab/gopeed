import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../features/tasks/application/task_failure_controller.dart';
import 'app_runtime_controller.dart';

/// Keeps the task failure reasons collected for as long as the app runs.
///
/// [taskFailureProvider] would otherwise be created the first time a details
/// view reads it, and the native task event stream is a broadcast: a task that
/// failed before the user opened its details would show no reason there. The app
/// shell reads this once the runtime is ready, so the subscription exists from
/// the moment the backend can report events.
final taskFailureBootstrapProvider = Provider<void>((ref) {
  if (!ref.watch(appRuntimeControllerProvider).hasValue) return;
  // Listen without keeping the map, so a new reason rebuilds nothing here.
  ref.listen(taskFailureProvider, (_, _) {});
});
