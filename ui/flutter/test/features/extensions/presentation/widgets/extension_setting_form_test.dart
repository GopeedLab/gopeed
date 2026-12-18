import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/api/model/extension.dart';
import 'package:gopeed/features/extensions/presentation/widgets/extension_setting_form.dart';

void main() {
  Extension extensionWith(List<Setting> settings) => Extension(
    identity: 'gopeed@test',
    name: 'test',
    author: 'gopeed',
    title: 'Test',
    description: '',
    icon: '',
    version: '1.0.0',
    homepage: '',
    repository: null,
    disabled: false,
    devMode: false,
    devPath: '',
  )..settings = settings;

  Setting setting(String name, SettingType type) =>
      Setting(name: name, title: name, description: '', required: false, type: type);

  test('password values are submitted raw while other types keep their mapping', () {
    final extension = extensionWith([
      setting('token', SettingType.password),
      setting('plain', SettingType.string),
      setting('count', SettingType.number),
      setting('enabled', SettingType.boolean),
    ]);
    final controllers = {
      'token': TextEditingController(text: ' new secret '),
      'plain': TextEditingController(text: ' updated '),
      'count': TextEditingController(text: ' 12.5 '),
      'enabled': TextEditingController(text: 'true'),
    };
    addTearDown(() {
      for (final controller in controllers.values) {
        controller.dispose();
      }
    });

    final values = buildExtensionSettingValues(extension, controllers);

    expect(values, {'token': ' new secret ', 'plain': 'updated', 'count': 12.5, 'enabled': true});
  });

  test('an untouched password mask is echoed back unchanged', () {
    final extension = extensionWith([setting('token', SettingType.password)]);
    final controller = TextEditingController(text: '********');
    addTearDown(controller.dispose);

    expect(buildExtensionSettingValues(extension, {'token': controller}), {'token': '********'});
  });

  test('an empty password field keeps the stored value by sending the mask', () {
    final extension = extensionWith([setting('token', SettingType.password)]);
    final blank = TextEditingController();
    final spaces = TextEditingController(text: '   ');
    addTearDown(blank.dispose);
    addTearDown(spaces.dispose);

    expect(buildExtensionSettingValues(extension, {'token': blank}), {'token': extensionPasswordMask});
    expect(buildExtensionSettingValues(extension, {'token': spaces}), {'token': extensionPasswordMask});
  });
}
