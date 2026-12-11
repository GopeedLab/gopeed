import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/downloader_config.dart';
import 'package:gopeed/app/application/app_appearance_controller.dart';

void main() {
  test('the interface scale comes from the config and falls back to a step', () {
    final container = ProviderContainer();
    addTearDown(container.dispose);
    final controller = container.read(appAppearanceControllerProvider.notifier);
    expect(container.read(appAppearanceControllerProvider).uiScalePercent, 100);

    controller.initialize(ExtraConfig()..uiScalePercent = 125);
    expect(container.read(appAppearanceControllerProvider).uiScalePercent, 125);
  });

  test('a hand-edited scale snaps onto one of the four steps', () {
    final container = ProviderContainer();
    addTearDown(container.dispose);
    final controller = container.read(appAppearanceControllerProvider.notifier);

    controller.setUiScalePercent(120);
    expect(container.read(appAppearanceControllerProvider).uiScalePercent, 125);
    controller.setUiScalePercent(1000);
    expect(container.read(appAppearanceControllerProvider).uiScalePercent, 150);
  });

  test('the stored config wins over the default step', () {
    final container = ProviderContainer();
    addTearDown(container.dispose);
    final controller = container.read(appAppearanceControllerProvider.notifier);

    controller.initialize(ExtraConfig()..uiScalePercent = 110);
    // Later runtime updates must not reset the user's choice.
    controller.initialize(ExtraConfig());
    expect(container.read(appAppearanceControllerProvider).uiScalePercent, 110);
  });
}
