import '../../../api/model/create_task_batch.dart';

/// One creation batch produced by a single user submission.
class DownloadProgressSubmission {
  const DownloadProgressSubmission({
    required this.group,
    required this.topLevelCount,
    this.result,
  });

  final bool group;
  final int topLevelCount;
  final CreateTaskBatchResult? result;

  String? get targetTaskId {
    final result = this.result;
    if (result == null) return null;
    if (group) {
      final parentId = result.parentId;
      return parentId == null || parentId.isEmpty ? null : parentId;
    }
    if (result.taskIds.length != 1) return null;
    final taskId = result.taskIds.single;
    return taskId.isEmpty ? null : taskId;
  }
}

/// Opens progress only when the whole submission created one top-level task or group.
String? downloadProgressTargetForSubmission(
  List<DownloadProgressSubmission> submissions,
) {
  var topLevelCount = 0;
  DownloadProgressSubmission? only;
  for (final submission in submissions) {
    topLevelCount += submission.group ? 1 : submission.topLevelCount;
    if (topLevelCount > 1) return null;
    only = submission;
  }
  if (topLevelCount != 1) return null;
  return only?.targetTaskId;
}
