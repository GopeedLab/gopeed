import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/app/application/android_foreground_service.dart';

void main() {
  test('boot auto start stays enabled below Android 15', () {
    for (var sdkInt = 21; sdkInt < 35; sdkInt++) {
      expect(
        AndroidForegroundService.autoRunOnBootForSdk(sdkInt),
        isTrue,
        reason: 'API $sdkInt still allows starting the dataSync service at boot',
      );
    }
  });

  test('boot auto start is disabled where Android forbids it', () {
    // Android 15 (API 35) rejects a dataSync foreground service started from a
    // BOOT_COMPLETED receiver; retrying there crashes the app on every boot.
    for (var sdkInt = 35; sdkInt <= 40; sdkInt++) {
      expect(
        AndroidForegroundService.autoRunOnBootForSdk(sdkInt),
        isFalse,
        reason: 'API $sdkInt must not request a boot start',
      );
    }
  });
}
