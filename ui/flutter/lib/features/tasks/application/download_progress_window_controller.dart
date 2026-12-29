import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/capabilities/app_capabilities.dart';
import '../../../core/window/app_window_chrome.dart';
import 'download_progress_submission.dart';

final downloadProgressWindowControllerProvider =
    NotifierProvider<DownloadProgressWindowController, void>(
      DownloadProgressWindowController.new,
    );

/// Opens the download progress window from the result of a user submission.
class DownloadProgressWindowController extends Notifier<void> {
  @override
  void build() {}

  Future<void> submissionSucceeded(
    List<DownloadProgressSubmission> submissions,
  ) async {
    try {
      if (!AppWindowChrome.supportsChildWindows) return;
      final taskId = downloadProgressTargetForSubmission(submissions);
      if (taskId == null) return;
      final config = await ref.read(gopeedServiceProvider).getConfig();
      if (config.extra.showDownloadProgressWindow != true) return;
      await openWindow(taskId);
    } catch (error) {
      debugPrint('Unable to open download progress window: $error');
    }
  }

  @visibleForTesting
  Future<void> openWindow(String taskId) async {
    await ref
        .read(appCapabilitiesProvider)
        .navigation
        .openDownloadProgress(taskId);
  }
}
