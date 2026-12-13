import 'dart:math' as math;

import 'package:flutter/widgets.dart';

import '../../core/utils/breakpoints.dart';
import '../theme/app_design_tokens.dart';
import '../theme/app_palette.dart';
import 'secondary_navigation_pane.dart';
import 'app_swipe_tabs.dart';
import 'single_line_text_measure.dart';

class ResponsiveNavigationItem<T> {
  const ResponsiveNavigationItem({required this.value, required this.label, this.icon, this.count});

  final T value;
  final String label;
  final IconData? icon;
  final int? count;
}

/// How a mobile tab row fits its items into the width it is given.
class MobileTabsPlan {
  const MobileTabsPlan({required this.horizontalPadding, required this.showZeroCounts});

  /// Space on each side of a tab's label.
  final double horizontalPadding;

  /// A `0` after a label says nothing a user cannot see from the tab itself, so
  /// it is the first part of a label to be dropped when the row is crowded.
  final bool showZeroCounts;
}

/// Fits the tab row by narrowing the horizontal padding first and only then by
/// dropping the zero counts: the label itself is never the first thing to give
/// way, and a selected tab stays readable rather than half scrolled out.
MobileTabsPlan planMobileTabs({
  required Iterable<({String label, int? count})> items,
  required double maxWidth,
  required double Function(String label) measureText,
}) {
  final list = items.toList(growable: false);
  bool fits(double horizontalPadding, bool showZeroCounts) {
    var width = 0.0;
    for (final item in list) {
      width += measureText(_tabLabel(item, showZeroCounts)) + horizontalPadding * 2;
    }
    return width <= maxWidth;
  }

  for (final padding in const [16.0, 12.0, 8.0]) {
    if (fits(padding, true)) return MobileTabsPlan(horizontalPadding: padding, showZeroCounts: true);
  }
  for (final padding in const [16.0, 12.0, 8.0, 4.0]) {
    if (fits(padding, false)) return MobileTabsPlan(horizontalPadding: padding, showZeroCounts: false);
  }
  // Still too wide: the row scrolls, and the selected tab is scrolled into
  // view, so the smallest padding is what keeps the most of it visible.
  return const MobileTabsPlan(horizontalPadding: 4, showZeroCounts: false);
}

String _tabLabel(({String label, int? count}) item, bool showZeroCounts) {
  final count = item.count;
  if (count == null) return item.label;
  if (count == 0 && !showZeroCounts) return item.label;
  return '${item.label} $count';
}

class ResponsiveNavigationLayout<T> extends StatelessWidget {
  const ResponsiveNavigationLayout({
    super.key,
    required this.items,
    required this.selectedValue,
    required this.onSelected,
    required this.child,
    required this.desktopTitle,
    this.desktopFooter,
    this.mobileHeader,
    this.mobileBreakpoint = Breakpoints.mobile,
  });

  final List<ResponsiveNavigationItem<T>> items;
  final T selectedValue;
  final ValueChanged<T> onSelected;
  final Widget child;
  final String desktopTitle;
  final Widget? desktopFooter;
  final Widget? mobileHeader;
  final double mobileBreakpoint;

  @override
  Widget build(BuildContext context) {
    final width = MediaQuery.sizeOf(context).width;
    final mobile = width < mobileBreakpoint;
    if (!mobile) {
      return Row(
        children: [
          SecondaryNavigationPane<T>(
            title: desktopTitle,
            items: items
                .map(
                  (item) => SecondaryNavigationPaneItem<T>(
                    value: item.value,
                    label: item.label,
                    icon: item.icon,
                    trailing: item.count?.toString(),
                  ),
                )
                .toList(),
            selectedValue: selectedValue,
            onSelected: onSelected,
            footer: desktopFooter,
          ),
          Expanded(child: child),
        ],
      );
    }

    return Column(
      children: [
        ?mobileHeader,
        _MobileNavigationTabs<T>(
          items: items,
          selectedValue: selectedValue,
          onSelected: onSelected,
          reserveTopSafeArea: mobileHeader == null,
        ),
        Expanded(
          child: AppSwipeTabs<T>(
            values: items.map((item) => item.value).toList(growable: false),
            selectedValue: selectedValue,
            onSelected: onSelected,
            child: child,
          ),
        ),
      ],
    );
  }
}

class _MobileNavigationTabs<T> extends StatefulWidget {
  const _MobileNavigationTabs({
    required this.items,
    required this.selectedValue,
    required this.onSelected,
    required this.reserveTopSafeArea,
  });

  final List<ResponsiveNavigationItem<T>> items;
  final T selectedValue;
  final ValueChanged<T> onSelected;
  final bool reserveTopSafeArea;

  @override
  State<_MobileNavigationTabs<T>> createState() => _MobileNavigationTabsState<T>();
}

class _MobileNavigationTabsState<T> extends State<_MobileNavigationTabs<T>> {
  /// The selected tab, so the row can scroll it fully into view instead of
  /// leaving it half outside the viewport at a large text size.
  final _selectedKey = GlobalKey();

  @override
  void initState() {
    super.initState();
    _revealSelected();
  }

  @override
  void didUpdateWidget(covariant _MobileNavigationTabs<T> oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.selectedValue != widget.selectedValue) _revealSelected();
  }

  void _revealSelected() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      final context = _selectedKey.currentContext;
      if (context == null || !context.mounted) return;
      final scrollable = Scrollable.maybeOf(context);
      final position = scrollable?.position;
      final viewport = scrollable?.context.findRenderObject() as RenderBox?;
      final item = context.findRenderObject() as RenderBox?;
      if (position == null || viewport == null || item == null || !position.hasContentDimensions) return;
      final topLeft = item.localToGlobal(Offset.zero, ancestor: viewport);
      final bottomRight = item.localToGlobal(item.size.bottomRight(Offset.zero), ancestor: viewport);
      final width = viewport.size.width;
      final delta = topLeft.dx < 0
              // A chip that starts before the viewport, or one that is wider
              // than it, is aligned to the start so its label is readable.
              ? topLeft.dx
              : bottomRight.dx > width
              ? math.min(topLeft.dx, bottomRight.dx - width)
              : 0.0;
      if (delta.abs() < 0.5) return;
      final target = (position.pixels + delta).clamp(position.minScrollExtent, position.maxScrollExtent);
      if ((target - position.pixels).abs() < 0.5) return;
      // Jump rather than animate: selecting a tab also rebuilds the list, and a
      // running scroll animation is cancelled by that rebuild.
      position.jumpTo(target);
    });
  }

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    final density = AppDensity.of(context);
    return Container(
      width: double.infinity,
      decoration: BoxDecoration(
        color: palette.bg,
        border: Border(bottom: BorderSide(color: palette.border)),
      ),
      child: SafeArea(
        top: widget.reserveTopSafeArea,
        bottom: false,
        child: LayoutBuilder(
          builder: (context, constraints) {
            // Padding around the chips (32), the inner container's own padding
            // (6) and its border (2) are not available to the labels.
            const gutter = 32 + 6 + 2;
            final measure = SingleLineTextMeasure(
              style: TextStyle(fontSize: density.navTabFontSize, fontWeight: FontWeight.w700),
              textScaler: MediaQuery.textScalerOf(context),
              textDirection: Directionality.of(context),
            );
            final MobileTabsPlan plan;
            try {
              plan = planMobileTabs(
                items: widget.items.map((item) => (label: item.label, count: item.count)),
                maxWidth: constraints.maxWidth - gutter,
                measureText: measure.text,
              );
            } finally {
              measure.dispose();
            }
            return SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              padding: const EdgeInsets.fromLTRB(16, 10, 16, 10),
              child: Container(
                padding: const EdgeInsets.all(3),
                decoration: BoxDecoration(
                  color: palette.surfaceSoft,
                  borderRadius: BorderRadius.circular(6),
                  border: Border.all(color: palette.border),
                ),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    for (final item in widget.items)
                      _MobileNavigationTab<T>(
                        key: item.value == widget.selectedValue ? _selectedKey : null,
                        item: item,
                        active: item.value == widget.selectedValue,
                        horizontalPadding: plan.horizontalPadding,
                        showZeroCounts: plan.showZeroCounts,
                        onTap: () => widget.onSelected(item.value),
                      ),
                  ],
                ),
              ),
            );
          },
        ),
      ),
    );
  }
}

class _MobileNavigationTab<T> extends StatelessWidget {
  const _MobileNavigationTab({
    super.key,
    required this.item,
    required this.active,
    required this.onTap,
    required this.horizontalPadding,
    required this.showZeroCounts,
  });

  final ResponsiveNavigationItem<T> item;
  final bool active;
  final VoidCallback onTap;
  final double horizontalPadding;
  final bool showZeroCounts;

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    final density = AppDensity.of(context);
    final label = _tabLabel((label: item.label, count: item.count), showZeroCounts);
    return GestureDetector(
      behavior: HitTestBehavior.opaque,
      onTap: onTap,
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 140),
        curve: Curves.easeOutCubic,
        constraints: BoxConstraints(minHeight: density.navTabMinHeight),
        padding: EdgeInsets.symmetric(horizontal: horizontalPadding, vertical: density.navTabPadding.top),
        alignment: Alignment.center,
        decoration: BoxDecoration(color: active ? palette.cardBg : null, borderRadius: BorderRadius.circular(4)),
        child: Text(
          label,
          maxLines: 1,
          style: TextStyle(
            color: active ? palette.textPrimary : palette.textSecondary,
            fontSize: density.navTabFontSize,
            fontWeight: active ? FontWeight.w700 : FontWeight.w500,
          ),
        ),
      ),
    );
  }
}
