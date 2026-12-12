import 'package:flutter/foundation.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/shared/theme/app_design_tokens.dart';

void main() {
  test('the touch sizes follow the platform, not the layout width', () {
    // A tablet in landscape uses the wide layout and still has to meet the
    // platform touch minimum; this used to fall back to 21 px actions.
    expect(AppDensity.resolve(platform: TargetPlatform.android), AppDensity.mobile);
    expect(AppDensity.resolve(platform: TargetPlatform.iOS), AppDensity.mobile);
    // A mouse-driven window keeps the compact, mouse sized density.
    expect(AppDensity.resolve(platform: TargetPlatform.windows), AppDensity.desktop);
    expect(AppDensity.resolve(platform: TargetPlatform.linux), AppDensity.desktop);
    expect(AppDensity.resolve(platform: TargetPlatform.macOS), AppDensity.desktop);
  });

  test('the mobile touch targets meet the platform minimums', () {
    // Android asks for 48 dp and iOS for 44 pt.
    expect(AppDensity.mobile.actionTapTarget, greaterThanOrEqualTo(48));
    // The visual box may be smaller than the touch area around it.
    expect(AppDensity.mobile.actionTapTarget, greaterThanOrEqualTo(AppDensity.mobile.actionButtonSize));
    expect(AppDensity.mobile.headerButtonSize, greaterThanOrEqualTo(44));
    expect(AppDensity.mobile.rowHeight, greaterThanOrEqualTo(44));
    expect(AppDensity.mobile.navTabMinHeight, greaterThanOrEqualTo(44));
    // 12 sp is the smallest readable secondary line.
    expect(AppDensity.mobile.metaFontSize, greaterThanOrEqualTo(12));
    expect(AppDensity.mobile.bodyFontSize, greaterThanOrEqualTo(14));
    // The 48 dp touch area around a 32 px icon already supplies 8 px on each
    // side, so the card must not add its own 16 px padding on top of it.
    expect(AppDensity.mobile.cardPadding.left, lessThanOrEqualTo(8));
    expect(AppDensity.mobile.cardPadding.right, lessThanOrEqualTo(8));
  });

  test('a desktop window at 100% is readable without the interface scale', () {
    // The review asked for a 15 px task name on both phones and desktops.
    expect(AppDensity.desktop.bodyFontSize, 15);
    expect(AppDensity.mobile.bodyFontSize, 15);
    expect(AppDensity.desktop.metaFontSize, 12);
    expect(AppDensity.desktop.metaIconSize, greaterThanOrEqualTo(12));
    expect(AppDensity.desktop.labelFontSize, 14);
    expect(AppDensity.desktop.labelSecondaryFontSize, 12);
    expect(AppDensity.desktop.actionIconSize, 16);
    // A mouse click area of 28-32 px, and never smaller than its icon box.
    expect(AppDensity.desktop.actionTapTarget, inInclusiveRange(28, 32));
    expect(AppDensity.desktop.actionTapTarget, greaterThanOrEqualTo(AppDensity.desktop.actionButtonSize));
    expect(AppDensity.desktop.actionButtonSize, greaterThanOrEqualTo(AppDensity.desktop.actionIconSize));
  });
}
