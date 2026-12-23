import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

import 'package:gopeed/features/settings/presentation/widgets/settings_ui_scale_select.dart';
import 'package:gopeed/shared/theme/app_component_themes.dart';
import 'package:gopeed/shared/theme/app_theme.dart';

Widget _wrap(Widget child) => shad.ShadcnApp(
  theme: AppTheme.light(),
  materialTheme: AppTheme.materialLight(),
  home: AppComponentThemes(child: Center(child: child)),
);

void main() {
  testWidgets('the select shows the active step', (WidgetTester tester) async {
    await tester.pumpWidget(_wrap(const SettingsUiScaleSelect(value: 125, onChanged: _ignore)));
    expect(find.text('125%'), findsOneWidget);
  });

  testWidgets('a stored value that is not a step shows the snapped one', (WidgetTester tester) async {
    await tester.pumpWidget(_wrap(const SettingsUiScaleSelect(value: 120, onChanged: _ignore)));
    expect(find.text('125%'), findsOneWidget);
    expect(find.text('120%'), findsNothing);
  });

  testWidgets('the popup offers the four steps', (WidgetTester tester) async {
    await tester.pumpWidget(_wrap(const SettingsUiScaleSelect(value: 100, onChanged: _ignore)));
    final select = tester.widget<shad.Select<int>>(find.byKey(const ValueKey('settings-ui-scale-select')));
    final popup = select.popup(tester.element(find.byKey(const ValueKey('settings-ui-scale-select'))));
    await tester.pumpWidget(_wrap(popup));
    for (final percent in [100, 110, 125, 150]) {
      expect(find.text('$percent%'), findsWidgets);
    }
    expect(find.text('200%'), findsNothing);
  });
}

void _ignore(int percent) {}
