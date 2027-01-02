import '../../../api/model/extension.dart';
import '../../../api/model/resource.dart';

typedef OptionValues = Map<String, Object?>;

class DownloadField {
  DownloadField(this.setting, this.choices, this.value, {this.unavailable = false});

  final Setting setting;
  final List<Option> choices;
  final Object? value;
  final bool unavailable;

  bool get valid => supports(value);
  bool supports(Object? proposed) => _accepts(setting, choices, proposed);
  Option? get selected => choices.where((item) => item.value == value).firstOrNull;

  Iterable<String> get summary sync* {
    if (setting.type == SettingType.boolean) {
      if (value == true) yield setting.title;
      return;
    }
    final selected = value is List ? value as List : [value];
    for (final option in choices) {
      if (selected.contains(option.value)) yield option.label;
    }
  }
}

class FileChoices {
  FileChoices(this.fileName);

  String fileName;
  final fields = <DownloadField>[];
  final values = <String, Object>{};

  bool get valid => fields.every((field) => field.valid);
}

bool _compatible(Setting field, Setting other) =>
    field.name == other.name && field.type == other.type && field.multiple == other.multiple;

bool _accepts(Setting field, List<Option> choices, Object? value) {
  if (value == null || value == '') return !field.required;
  if (field.multiple != (value is List)) return false;
  final items = value is List ? value : [value];
  if ((field.required && items.isEmpty) || items.toSet().length != items.length) return false;
  return items.every((item) {
    final typed = switch (field.type) {
      SettingType.string => item is String,
      SettingType.password => false, // Credentials belong to extension settings only.
      SettingType.number => item is num && item.isFinite,
      SettingType.boolean => item is bool,
    };
    return typed && (field.options?.isNotEmpty != true || choices.any((choice) => choice.value == item));
  });
}

/// Values live only in this resolve dialog. A file override survives deselection
/// and takes precedence over a compatible batch value and then the file default.
class DownloadOptions {
  bool confirmed = false;
  final OptionValues batch = {};
  final overrides = <int, OptionValues>{};

  List<DownloadField> batchFields(Resource resource, Iterable<int> selected, OptionValues draft) {
    // The individual files own the conditions. A batch edit can change the
    // available fields before the user saves the dialog.
    final active = [
      for (final index in selected)
        if (index < resource.files.length) ...evaluate(resource, index, batchDraft: draft).fields,
    ];
    return [
      for (final field in resource.options ?? const <Setting>[])
        if (selected.isEmpty ||
            active.any((state) => _compatible(field, state.setting)) ||
            !resource.files.any((file) => file.options?.any((option) => _compatible(field, option)) == true))
          DownloadField(
            field,
            field.options ?? const [],
            draft.containsKey(field.name) ? draft[field.name] : field.value,
          ),
    ];
  }

  // Count compatible, enabled fields in the checked files, including individual overrides.
  List<DownloadField> matching(Resource resource, Iterable<int> selected, Setting field) => [
    for (final index in selected)
      if (index < resource.files.length)
        ...evaluate(resource, index).fields.where((state) => _compatible(field, state.setting)),
  ];

  FileChoices evaluate(Resource resource, int index, {OptionValues? draft, OptionValues? batchDraft}) {
    final file = resource.files[index];
    final result = FileChoices(file.name);
    final edits = draft ?? overrides[index] ?? const <String, Object?>{};
    final sharedValues = batchDraft ?? batch;
    bool enabled(Map<String, List<Object>>? when) =>
        when == null || when.entries.every((entry) => entry.value.contains(result.values[entry.key]));

    for (final field in file.options ?? const <Setting>[]) {
      if (!enabled(field.enabledWhen)) continue;
      final choices = [
        for (final option in field.options ?? const <Option>[])
          if (enabled(option.enabledWhen)) option,
      ];
      final key = field.name;
      var value = confirmed ? field.value : field.value ?? file.req?.extension?.options?[key];
      var unavailable = false;
      if (confirmed && draft == null && batchDraft == null) {
        // The callback may normalize or remove a proposed value.
      } else if (edits.containsKey(key)) {
        value = edits[key];
      } else {
        final shared = resource.options?.where((other) => _compatible(field, other)).firstOrNull;
        final proposed = sharedValues.containsKey(key) ? sharedValues[key] : shared?.value;
        if (shared != null && proposed != null) {
          if (_accepts(field, choices, proposed)) {
            value = proposed;
          } else {
            unavailable = true;
          }
        }
      }
      final state = DownloadField(field, choices, value, unavailable: unavailable);
      result.fields.add(state);
      if (!state.valid || value == null || value == '') continue;
      result.values[key] = value;
      final name = state.selected?.fileName;
      if (name != null && name.isNotEmpty && name != '.' && name != '..' && !name.contains(RegExp(r'[/\\\x00]'))) {
        result.fileName = name;
      }
    }
    return result;
  }
}
