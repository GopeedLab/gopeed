import 'dart:io';

import 'package:device_info_plus/device_info_plus.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter_foreground_task/flutter_foreground_task.dart';

import '../../l10n/l10n.dart';

/// Keeps the Android process alive while Gopeed is available for downloads.
class AndroidForegroundService {
  const AndroidForegroundService._();

  static Future<void> ensureRunning(AppLocalizations l10n) async {
    if (!Platform.isAndroid) return;

    final sdkInt = (await DeviceInfoPlugin().androidInfo).version.sdkInt;

    FlutterForegroundTask.init(
      androidNotificationOptions: AndroidNotificationOptions(
        channelId: 'gopeed_service',
        channelName: l10n.androidForegroundServiceChannel,
        channelImportance: NotificationChannelImportance.LOW,
        showWhen: true,
        priority: NotificationPriority.LOW,
      ),
      iosNotificationOptions: const IOSNotificationOptions(showNotification: false, playSound: false),
      foregroundTaskOptions: ForegroundTaskOptions(
        eventAction: ForegroundTaskEventAction.nothing(),
        autoRunOnBoot: autoRunOnBootForSdk(sdkInt),
        allowWakeLock: true,
        allowWifiLock: true,
      ),
    );

    // Android 13+ requires runtime permission to show the service notification.
    // A denial only hides it from the notification drawer; the service can run.
    final permission = await FlutterForegroundTask.checkNotificationPermission();
    if (permission == NotificationPermission.denied) {
      await FlutterForegroundTask.requestNotificationPermission();
    }

    if (await FlutterForegroundTask.isRunningService) {
      _throwOnFailure(await FlutterForegroundTask.restartService());
      return;
    }

    _throwOnFailure(
      await FlutterForegroundTask.startService(
        notificationTitle: l10n.androidForegroundNotificationTitle,
        notificationText: l10n.androidForegroundNotificationText,
      ),
    );
  }

  /// Android 15 (API 35) forbids launching a `dataSync` foreground service from
  /// a BOOT_COMPLETED receiver: the system throws
  /// `ForegroundServiceStartNotAllowedException`. flutter_foreground_task 8.x
  /// calls `ContextCompat.startForegroundService` from its `RebootReceiver`
  /// without catching that exception, so letting it retry on boot crashes the
  /// app every time the device starts. No boot path exists for this service
  /// type on 35+, so the service starts when the app itself is opened instead.
  /// https://developer.android.com/about/versions/15/behavior-changes-15#fgs-boot-completed
  @visibleForTesting
  static bool autoRunOnBootForSdk(int sdkInt) => sdkInt < 35;

  static void _throwOnFailure(ServiceRequestResult result) {
    if (result case ServiceRequestFailure(:final error)) {
      throw error;
    }
  }
}
