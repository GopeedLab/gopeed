import 'dart:ui' show ImageFilter;

import 'package:shadcn_flutter/shadcn_flutter.dart';

import '../theme/app_design_tokens.dart';
import '../theme/app_palette.dart';

OverlayCompleter<T> showAppDialog<T>({
  required BuildContext context,
  required WidgetBuilder builder,
  bool barrierDismissable = true,
}) {
  final navigator = Navigator.of(context, rootNavigator: true);
  final route = AppDialogRoute<T>(
    context: context,
    barrierDismissible: barrierDismissable,
    themes: InheritedTheme.capture(from: context, to: navigator.context),
    data: Data.capture(from: context, to: navigator.context),
    alignment: Alignment.center,
    traversalEdgeBehavior: TraversalEdgeBehavior.closedLoop,
    transitionBuilder: (context, animation, secondaryAnimation, child) => buildShadcnDialogTransitions(
      context,
      BorderRadius.zero,
      Alignment.center,
      animation,
      secondaryAnimation,
      false,
      child,
    ),
    builder: (context) => MultiModel(
      data: const [Model(#shadcn_flutter_dialog_overlay, true)],
      child: DialogOverlayContent<T>(
        route: ModalRoute.of(context)! as DialogRoute<T>,
        child: Builder(builder: builder),
      ),
    ),
  );
  navigator.push(route);
  return DialogOverlayCompleter<T>(route);
}

class AppDialogRoute<T> extends DialogRoute<T> {
  AppDialogRoute({
    required super.context,
    required super.builder,
    required super.alignment,
    required super.transitionBuilder,
    super.barrierDismissible,
    super.themes,
    super.data,
    super.settings,
    super.traversalEdgeBehavior,
    super.fullScreen,
  });

  @override
  Color get barrierColor => AppPalette.of(navigator!.context).dialogBackdrop;

  @override
  ImageFilter get filter =>
      ImageFilter.blur(sigmaX: AppDesignTokens.dialogBackdropBlur, sigmaY: AppDesignTokens.dialogBackdropBlur);
}
