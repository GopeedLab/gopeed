import 'dart:convert';

import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/extension.dart';
import 'package:gopeed/api/model/update_extension_settings.dart';
import 'package:gopeed/features/extensions/presentation/widgets/extension_settings_panel.dart';
import 'package:gopeed/shared/theme/app_theme.dart';
import 'package:gopeed/shared/widgets/app_primary_button.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

void main() {
  for (final width in [320.0, 768.0, 1024.0]) {
    testWidgets(
      'long-term multi-select settings save typed arrays and reopen at $width',
      (tester) async {
        final extension = Extension.fromJson({
          'name': 'media',
          'title': 'Media',
          'version': '1.0.0',
          'identity': 'media',
          'author': 'Test',
          'description': '',
          'homepage': '',
          'icon': '',
          'disabled': false,
          'devMode': true,
          'devPath': '',
          'settings': [
            {
              'name': 'languages',
              'title': 'Languages',
              'type': 'string',
              'multiple': true,
              'required': true,
              'value': ['zh'],
              'options': [
                {'label': 'Chinese', 'value': 'zh'},
                {'label': 'English', 'value': 'en'},
              ],
            },
            {
              'name': 'tracks',
              'title': 'Tracks',
              'type': 'number',
              'multiple': true,
              'value': [0],
              'options': [
                {'label': 'Main', 'value': 0},
                {'label': 'Commentary', 'value': 2},
              ],
            },
            {
              'name': 'quality',
              'title': 'Quality',
              'type': 'number',
              'value': 720,
              'options': [
                {'label': '720P', 'value': 720},
              ],
            },
            {'name': 'enabled', 'title': 'Enabled', 'type': 'boolean', 'value': false},
            {'name': 'token', 'title': 'Token', 'type': 'password', 'value': extensionPasswordMask},
          ],
        });
        tester.view.physicalSize = Size(width, 720);
        tester.view.devicePixelRatio = 1;
        addTearDown(tester.view.resetPhysicalSize);
        addTearDown(tester.view.resetDevicePixelRatio);
        Map<String, dynamic>? submitted;
        Future<void> open(Extension data) async {
          await tester.pumpWidget(
            shad.ShadcnApp(
              theme: AppTheme.light(),
              materialTheme: AppTheme.materialLight(),
              home: shad.Scaffold(
                child: Stack(
                  children: [
                    ExtensionSettingsPanel(
                      key: UniqueKey(),
                      extension: data,
                      onClose: () {},
                      onSave: (values) {
                        final json = jsonDecode(jsonEncode(UpdateExtensionSettings(settings: values).toJson()));
                        submitted = UpdateExtensionSettings.fromJson(json).settings;
                      },
                    ),
                  ],
                ),
              ),
            ),
          );
          await tester.pumpAndSettle();
        }

        Future<void> tapItem(Finder item) async {
          await tester.tap(item);
          await tester.pump();
          await tester.pump(const Duration(milliseconds: 500));
          await tester.pump();
        }

        Future<void> closeList() async {
          await tester.tapAt(const Offset(8, 8));
          await tester.pumpAndSettle();
        }

        final dropdowns = find.byType(shad.Select<List<Object>>);

        await open(extension);
        final password = find.byWidgetPredicate((widget) => widget is EditableText && widget.obscureText);
        expect(tester.widget<EditableText>(password).controller.text, isEmpty);
        expect(dropdowns, findsNWidgets(2));
        expect(find.text('English'), findsNothing);
        await tapItem(dropdowns.first);
        await tapItem(find.text('Chinese').last);
        expect(tester.widget<AppPrimaryButton>(find.byType(AppPrimaryButton)).onPressed, isNull);
        await tapItem(find.text('English').last);
        await tapItem(find.text('Chinese').last);
        await closeList();
        await tapItem(dropdowns.last);
        await tapItem(find.text('Commentary').last);
        await closeList();
        expect(extension.settings!.first.value, ['zh']);
        await tapItem(find.text('Save'));
        expect(submitted, {
          'languages': ['en', 'zh'],
          'tracks': [0, 2],
          'quality': 720,
          'enabled': false,
          'token': extensionPasswordMask,
        });
        for (final setting in extension.settings!) {
          setting.value = submitted![setting.name];
        }
        final reloaded = Extension.fromJson(jsonDecode(jsonEncode(extension.toJson())));
        await open(reloaded);
        expect(find.text('Chinese, English'), findsOneWidget);
        expect(find.text('Main, Commentary'), findsOneWidget);
        await tapItem(dropdowns.last);
        await tapItem(find.text('Main').last);
        await tapItem(find.text('Commentary').last);
        await closeList();
        await tester.enterText(password, ' replacement ');
        await tapItem(find.text('Save'));
        expect(submitted!['token'], ' replacement ');
        expect(submitted!['tracks'], isEmpty);
        expect(submitted!['languages'], ['en', 'zh']);
        expect(tester.takeException(), isNull);
      },
      variant: TargetPlatformVariant.only(width < 600 ? TargetPlatform.android : TargetPlatform.macOS),
    );
  }
}
