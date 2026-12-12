import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';

/// The interface scale steps the appearance setting offers, in percent.
///
/// The app is drawn for the density the platform reports, which is fine on a
/// 1080p screen and small on a 4K one. Rather than sprinkle multipliers through
/// the widgets, the window root scales its whole subtree, so text, icons,
/// paddings and hit areas grow together.
class AppUiScaleLevels {
  const AppUiScaleLevels._();

  /// 100% is the platform density, i.e. no scaling at all.
  static const int system = 100;

  static const List<int> values = [system, 110, 125, 150];

  /// Maps a stored value onto one of [values].
  ///
  /// The config is a plain map that anyone can edit, and a value that is not a
  /// step would leave the window at a size the setting cannot represent, so
  /// snap first and only then scale.
  static int normalize(num? percent) {
    if (percent == null || percent.isNaN || percent.isInfinite) return system;
    final value = percent.round();
    var best = values.first;
    for (final candidate in values) {
      if ((candidate - value).abs() < (best - value).abs()) {
        best = candidate;
      }
    }
    return best;
  }

  static double factorOf(int percent) => normalize(percent) / 100;

  /// The scale only applies to a native desktop window.
  ///
  /// Mobile follows the system font and display size, and a browser has its
  /// own page zoom, so a value that was stored on another platform (a synced
  /// config, a hand-edited one) must not enlarge those builds.
  static bool appliesTo({required bool web, required TargetPlatform platform}) {
    return !web &&
        (platform == TargetPlatform.windows || platform == TargetPlatform.macOS || platform == TargetPlatform.linux);
  }

  static bool get appliesToCurrentPlatform => appliesTo(web: kIsWeb, platform: defaultTargetPlatform);
}

/// Scales the interface of a window root by [percent].
///
/// The window keeps its physical size, so the layout is handed a smaller
/// logical space and scaled back up to fill the window. That keeps one scale
/// for the main window and its children, and leaves the system text scale
/// alone: the effective text size is the base size, this scale and whatever
/// accessibility setting the user picked, in that order.
class AppUiScale extends StatelessWidget {
  const AppUiScale({super.key, required this.percent, required this.child});

  final int percent;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final factor = AppUiScaleLevels.appliesToCurrentPlatform ? AppUiScaleLevels.factorOf(percent) : 1.0;
    if (factor == 1) return child;
    final media = MediaQuery.of(context);
    final size = media.size / factor;
    return MediaQuery(
      data: media.copyWith(
        size: size,
        padding: media.padding / factor,
        viewPadding: media.viewPadding / factor,
        viewInsets: media.viewInsets / factor,
        systemGestureInsets: media.systemGestureInsets / factor,
      ),
      // The scaled subtree paints past its own layout size, which is the point
      // of the transform; clip the rounding of the last fraction of a pixel.
      child: ClipRect(
        child: Transform.scale(
          scale: factor,
          alignment: Alignment.topLeft,
          // OverflowBox hands the child the reduced logical space while staying
          // window sized itself, so pointers in the bottom and right part of the
          // window still reach the widgets painted there.
          child: OverflowBox(
            alignment: Alignment.topLeft,
            minWidth: size.width,
            maxWidth: size.width,
            minHeight: size.height,
            maxHeight: size.height,
            child: child,
          ),
        ),
      ),
    );
  }
}
