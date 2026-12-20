import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';

class AppDesignTokens {
  const AppDesignTokens._();

  static const Size childWindowSize = Size(820, 620);
  static const Size downloadProgressWindowSize = Size(500, 224);
  static const double downloadProgressDefaultDetailsHeight = 340;
  static const double downloadProgressMinimumDetailsHeight = 160;
  static const double windowHeaderHeight = 30;
  static const double windowRadius = 12;
  // Leave room for native macOS traffic lights while keeping rail widths consistent across platforms.
  static const double railWidth = 78;
  static const double filterSidebarWidth = 192;
  static const double contentHeaderHeight = 48;
  static const double taskRowHeight = 72;
  static const double compactTaskIconSize = 32;
  static const double compactTaskIconGlyphSize = 24;
  static const double controlRadius = 4;
  static const double dialogActionMinWidth = 100;
  static const double dialogBackdropBlur = 5;
  static const double checkboxSize = 18;
  static const double checkboxLabelGap = 10;
  static const double taskDetailsDrawerMinWidth = 440;
  static const double taskDetailsDrawerMaxWidth = 720;
  static const double taskDetailsDrawerViewportRatio = 0.42;
  static const double taskDetailsDesktopPadding = 24;
  static const double taskDetailsMobilePadding = 16;
  static const double desktopMenuFontSize = 14;
  static const double settingsContentMaxWidth = 920;
  static const double settingsFormControlWidth = 420;
  static const double settingsNumberControlWidth = 168;
  static const double settingsItemMinLabelWidth = 160;
  static const EdgeInsets textFieldPadding = EdgeInsets.symmetric(horizontal: 12, vertical: 11);
  static const EdgeInsets compactTextFieldPadding = EdgeInsets.symmetric(horizontal: 12, vertical: 6);
  static const EdgeInsets numberTextFieldPadding = EdgeInsets.symmetric(horizontal: 12, vertical: 10);

  static const EdgeInsets pagePadding = EdgeInsets.symmetric(horizontal: 32);
  static const EdgeInsets sidebarPadding = EdgeInsets.symmetric(horizontal: 16);

  static const double space4 = 4;
  static const double space8 = 8;
  static const double space12 = 12;
  static const double space16 = 16;
  static const double space24 = 24;
  static const double space32 = 32;

  static double taskDetailsDrawerWidth(double viewportWidth) {
    return (viewportWidth * taskDetailsDrawerViewportRatio)
        .clamp(taskDetailsDrawerMinWidth, taskDetailsDrawerMaxWidth)
        .toDouble();
  }
}

/// Sizes that are not part of a single component theme.
///
/// The 2.0 UI was drawn with one set of values for desktop, and narrow windows
/// reuse it, so controls meant for a mouse end up on a touch screen: a 20 px
/// action button is 42% of the 48 dp Android asks for, and a 10 px meta line is
/// far below the 12 sp floor. Mobile therefore gets its own type scale and
/// touch targets, while desktop keeps the values it was designed with.
///
/// Resolve the set from the layout width, the same way the task cards pick
/// their variant, so a narrow desktop window keeps its compact layout.
class AppDensity {
  const AppDensity({
    required this.bodyFontSize,
    required this.metaFontSize,
    required this.metaLineHeight,
    required this.metaIconSize,
    required this.labelFontSize,
    required this.labelSecondaryFontSize,
    required this.titleFontSize,
    required this.actionIconSize,
    required this.actionButtonSize,
    required this.actionTapTarget,
    required this.cardPadding,
    required this.cardIconSize,
    required this.cardIconGlyphSize,
    required this.rowHeight,
    required this.headerButtonSize,
    required this.headerIconSize,
    required this.navTabFontSize,
    required this.navTabMinHeight,
    required this.navTabPadding,
  });

  /// Name of a task and other primary body text.
  final double bodyFontSize;

  /// Secondary line under a task name: transferred bytes, speed, status.
  final double metaFontSize;

  /// Line height of that meta line, as a multiple of [metaFontSize].
  final double metaLineHeight;
  final double metaIconSize;

  /// Settings titles and form labels.
  final double labelFontSize;

  /// Settings subtitles and help text.
  final double labelSecondaryFontSize;

  /// Page and section headings.
  final double titleFontSize;

  final double actionIconSize;

  /// Visual box of an icon action, e.g. pause or delete on a task card.
  final double actionButtonSize;

  /// Touch area of that action, which may be larger than the visual box.
  final double actionTapTarget;

  final EdgeInsets cardPadding;
  final double cardIconSize;
  final double cardIconGlyphSize;

  /// Height of a row in a file or settings list.
  final double rowHeight;

  final double headerButtonSize;
  final double headerIconSize;

  final double navTabFontSize;
  final double navTabMinHeight;
  final EdgeInsets navTabPadding;

  /// The desktop list is drawn at 100% and read with a mouse, so the values
  /// stay compact; the meta line, the action icons and the settings labels are
  /// a step larger than they were so a default window is readable without
  /// touching the interface scale.
  static const AppDensity desktop = AppDensity(
    bodyFontSize: 15,
    metaFontSize: 12,
    metaLineHeight: 1.2,
    metaIconSize: 12,
    labelFontSize: 14,
    labelSecondaryFontSize: 12,
    titleFontSize: 15,
    actionIconSize: 16,
    actionButtonSize: 28,
    actionTapTarget: 28,
    cardPadding: EdgeInsets.fromLTRB(12, 10, 12, 0),
    cardIconSize: 48,
    cardIconGlyphSize: 36,
    rowHeight: 36,
    headerButtonSize: 34,
    headerIconSize: 18,
    navTabFontSize: 12,
    navTabMinHeight: 32,
    navTabPadding: EdgeInsets.symmetric(horizontal: 14, vertical: 8),
  );

  /// Android asks for 48 dp touch targets and 14-16 sp body text; iOS for 44 pt.
  static const AppDensity mobile = AppDensity(
    bodyFontSize: 15,
    metaFontSize: 12,
    metaLineHeight: 1.25,
    metaIconSize: 12,
    labelFontSize: 15,
    labelSecondaryFontSize: 13.5,
    titleFontSize: 17,
    actionIconSize: 18,
    actionButtonSize: 32,
    actionTapTarget: 48,
    // The 48 dp touch target around a 32 px icon already supplies 8 px on each
    // side, so the card does not need its own 16 px padding on top of it: the
    // icon keeps 16 px from the card edge and the name gets the room back.
    cardPadding: EdgeInsets.fromLTRB(8, 8, 8, 0),
    cardIconSize: 36,
    cardIconGlyphSize: 22,
    rowHeight: 44,
    headerButtonSize: 44,
    headerIconSize: 20,
    navTabFontSize: 14,
    navTabMinHeight: 44,
    navTabPadding: EdgeInsets.symmetric(horizontal: 16, vertical: 10),
  );

  /// Resolves the sizes for the current platform.
  ///
  /// The touch sizes follow the platform, not the layout width: a tablet in
  /// landscape uses the wide, multi-column layout and still needs 48 dp
  /// targets on Android and 44 pt on iOS. A mouse-driven window keeps the
  /// compact sizes at any width. The task cards pick their own variant from
  /// the layout width, which is a separate decision.
  static AppDensity of(BuildContext context) => resolve(platform: defaultTargetPlatform);

  static AppDensity resolve({required TargetPlatform platform}) {
    return isTouchPlatform(platform) ? mobile : desktop;
  }

  /// Android and iOS are touch platforms; a phone browser reports one of them,
  /// so a touch browser gets the touch sizes too.
  static bool isTouchPlatform(TargetPlatform platform) {
    return platform == TargetPlatform.android || platform == TargetPlatform.iOS;
  }
}
