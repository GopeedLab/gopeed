import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

import '../app/application/app_appearance_controller.dart';
import '../core/window/app_window_bootstrap.dart';
import '../core/window/app_window_frame.dart';
import '../core/window/app_window_payload.dart';
import '../core/window/window_capability_transport.dart';
import 'router/app_window_content.dart';
import '../l10n/l10n.dart';
import '../shared/theme/app_component_themes.dart';
import '../shared/theme/app_theme.dart';
import '../shared/theme/app_theme_color.dart';
import '../shared/widgets/app_ui_scale.dart';

class ChildWindowApp extends ConsumerStatefulWidget {
  const ChildWindowApp({super.key, required this.payload, required this.session});

  final AppWindowPayload payload;
  final ChildWindowSession session;

  @override
  ConsumerState<ChildWindowApp> createState() => _ChildWindowAppState();
}

class _ChildWindowAppState extends ConsumerState<ChildWindowApp> with WidgetsBindingObserver {
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    widget.session.appearance.addListener(_appearanceChanged);
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    widget.session.appearance.removeListener(_appearanceChanged);
    widget.session.dispose();
    super.dispose();
  }

  @override
  void didChangePlatformBrightness() {
    setState(() {});
  }

  void _appearanceChanged() {
    if (mounted) setState(() {});
  }

  @override
  Widget build(BuildContext context) {
    final appearance = widget.session.appearance.value;
    final themeColor = AppThemeColor.fromKey(appearance.themeColor);
    final themeMode = AppThemeMode.fromKey(appearance.themeMode);
    final isLightTheme = switch (themeMode) {
      AppThemeMode.system => WidgetsBinding.instance.platformDispatcher.platformBrightness == Brightness.light,
      AppThemeMode.light => true,
      AppThemeMode.dark => false,
    };
    final shadThemeMode = switch (themeMode) {
      AppThemeMode.system => shad.ThemeMode.system,
      AppThemeMode.light => shad.ThemeMode.light,
      AppThemeMode.dark => shad.ThemeMode.dark,
    };
    final locale = supportedLocaleFromConfig(appearance.locale);

    final type = widget.payload.type;
    return shad.ShadcnApp(
      debugShowCheckedModeBanner: false,
      onGenerateTitle: (context) => AppWindowBootstrap.subWindowTitle(type, context.l10n),
      theme: AppTheme.light(themeColor),
      darkTheme: AppTheme.dark(themeColor),
      materialTheme: isLightTheme ? AppTheme.materialLight(themeColor) : AppTheme.materialDark(themeColor),
      themeMode: shadThemeMode,
      locale: locale,
      localizationsDelegates: AppLocalizations.localizationsDelegates,
      supportedLocales: AppLocalizations.supportedLocales,
      builder: (context, child) => AppUiScale(
        percent: appearance.uiScalePercent,
        child: AppComponentThemes(child: child ?? const SizedBox.shrink()),
      ),
      home: Builder(
        builder: (context) => AppWindowFrame(
          title: type == AppWindowType.downloadProgress ? AppWindowBootstrap.subWindowTitle(type, context.l10n) : null,
          resizable: type != AppWindowType.downloadProgress,
          child: Builder(builder: _buildPage),
        ),
      ),
    );
  }

  Widget _buildPage(BuildContext context) {
    return switch (widget.payload.type) {
      AppWindowType.createTask || AppWindowType.downloadProgress => AppWindowContent.build(
        widget.payload,
        windowController: widget.session.controller,
      ),
      _ => shad.Scaffold(child: Center(child: Text(context.l10n.unsupportedWindowPayload))),
    };
  }
}
