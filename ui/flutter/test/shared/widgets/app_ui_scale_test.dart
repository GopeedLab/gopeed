import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/shared/widgets/app_ui_scale.dart';

/// The scale is a native desktop setting; widget tests default to Android.
///
/// The platform is set through [TargetPlatformVariant], not `addTearDown`: the
/// variant restores `debugDefaultTargetPlatformOverride` inside the test body,
/// before the binding checks that every debug variable is unset again.
final TargetPlatformVariant _desktop = TargetPlatformVariant.only(TargetPlatform.windows);

void _useWindow(WidgetTester tester) {
  tester.view.physicalSize = const Size(1000, 700);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
}

Widget _host({required int percent, required Widget child}) {
  return MediaQuery(
    data: const MediaQueryData(size: Size(1000, 700), textScaler: TextScaler.linear(1.3)),
    child: Directionality(
      textDirection: TextDirection.ltr,
      child: AppUiScale(percent: percent, child: child),
    ),
  );
}

void main() {
  test('a stored value snaps onto one of the four steps', () {
    expect(AppUiScaleLevels.values, [100, 110, 125, 150]);
    expect(AppUiScaleLevels.normalize(null), 100);
    expect(AppUiScaleLevels.normalize(100), 100);
    expect(AppUiScaleLevels.normalize(110), 110);
    expect(AppUiScaleLevels.normalize(125), 125);
    expect(AppUiScaleLevels.normalize(150), 150);
    // Hand-edited configs land on the nearest step instead of being dropped.
    expect(AppUiScaleLevels.normalize(0), 100);
    expect(AppUiScaleLevels.normalize(104), 100);
    expect(AppUiScaleLevels.normalize(106), 110);
    expect(AppUiScaleLevels.normalize(130), 125);
    expect(AppUiScaleLevels.normalize(400), 150);
    expect(AppUiScaleLevels.normalize(double.nan), 100);
    expect(AppUiScaleLevels.normalize(double.infinity), 100);
  });

  testWidgets('100% leaves the tree alone', (tester) async {
    _useWindow(tester);
    final child = Container(key: const ValueKey('child'));
    await tester.pumpWidget(_host(percent: 100, child: child));
    expect(tester.widget<MediaQuery>(find.byType(MediaQuery).last).data.size, const Size(1000, 700));
    expect(find.byKey(const ValueKey('child')), findsOneWidget);
  }, variant: _desktop);

  testWidgets('a step shrinks the logical space and keeps the system text scale', (tester) async {
    _useWindow(tester);
    late Size logicalSize;
    late TextScaler scaler;
    await tester.pumpWidget(
      _host(
        percent: 125,
        child: Builder(
          builder: (context) {
            logicalSize = MediaQuery.sizeOf(context);
            scaler = MediaQuery.textScalerOf(context);
            return const SizedBox.expand();
          },
        ),
      ),
    );
    expect(logicalSize, const Size(800, 560));
    // The window scale multiplies with the system setting, it does not replace it.
    expect(scaler.scale(10), moreOrLessEquals(13));
  }, variant: _desktop);

  testWidgets('the full window area still receives pointers after scaling', (tester) async {
    _useWindow(tester);
    final taps = <Offset>[];
    await tester.pumpWidget(
      _host(
        percent: 150,
        child: GestureDetector(
          behavior: HitTestBehavior.opaque,
          onTapDown: (details) => taps.add(details.globalPosition),
          child: const SizedBox.expand(),
        ),
      ),
    );
    // The bottom right corner of the window is where the reduced, scaled layout
    // ends, i.e. the place a naive transform would stop hit testing.
    await tester.tapAt(const Offset(995, 695));
    await tester.pump();
    expect(taps, hasLength(1));
  }, variant: _desktop);

  testWidgets('a widget at the window edge is still reachable', (tester) async {
    _useWindow(tester);
    var tapped = false;
    await tester.pumpWidget(
      _host(
        percent: 125,
        child: Align(
          alignment: Alignment.bottomRight,
          child: GestureDetector(
            key: const ValueKey('corner'),
            behavior: HitTestBehavior.opaque,
            onTap: () => tapped = true,
            child: const SizedBox(width: 80, height: 40),
          ),
        ),
      ),
    );
    final corner = tester.getBottomRight(find.byKey(const ValueKey('corner')));
    // 1000 / 1.25 = 800 and 700 / 1.25 = 560, painted back up by the transform.
    expect(corner.dx, moreOrLessEquals(1000, epsilon: 0.5));
    expect(corner.dy, moreOrLessEquals(700, epsilon: 0.5));
    await tester.tap(find.byKey(const ValueKey('corner')));
    expect(tapped, isTrue);
  }, variant: _desktop);

  test('the scale only applies to a native desktop window', () {
    for (final platform in [TargetPlatform.windows, TargetPlatform.macOS, TargetPlatform.linux]) {
      expect(AppUiScaleLevels.appliesTo(web: false, platform: platform), isTrue, reason: '$platform');
      expect(AppUiScaleLevels.appliesTo(web: true, platform: platform), isFalse, reason: 'web on $platform');
    }
    for (final platform in [TargetPlatform.android, TargetPlatform.iOS, TargetPlatform.fuchsia]) {
      expect(AppUiScaleLevels.appliesTo(web: false, platform: platform), isFalse, reason: '$platform');
      expect(AppUiScaleLevels.appliesTo(web: true, platform: platform), isFalse, reason: 'web on $platform');
    }
  });

  testWidgets('a stored 150% does not enlarge a mobile build', (tester) async {
    _useWindow(tester);
    late Size logicalSize;
    await tester.pumpWidget(
      _host(
        percent: 150,
        child: Builder(
          builder: (context) {
            logicalSize = MediaQuery.sizeOf(context);
            return const SizedBox.expand();
          },
        ),
      ),
    );
    // The layout keeps the whole window: mobile follows the system font size.
    expect(logicalSize, const Size(1000, 700));
  }, variant: TargetPlatformVariant.only(TargetPlatform.android));
}
