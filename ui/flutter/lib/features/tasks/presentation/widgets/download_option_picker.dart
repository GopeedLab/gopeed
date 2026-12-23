import 'dart:convert';

import 'package:flutter/widgets.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' hide Column, Expanded, Flexible, Row;

import '../../../../api/model/extension.dart';
import '../../../../l10n/l10n.dart';
import '../../../../shared/theme/app_design_tokens.dart';
import '../../../../shared/theme/app_palette.dart';
import '../../../../shared/widgets/app_dialog.dart';
import '../../../../shared/widgets/app_tooltip.dart';
import '../../application/download_options.dart';
import '../../application/pending_download.dart';
import 'download_option_input.dart';

/// Show simple controls in the tree whenever the column can fit them.
/// Larger forms use a draft so that cancelling keeps the pending request intact.
class DownloadOptionPicker extends StatelessWidget {
  const DownloadOptionPicker({super.key, required this.source, required this.onChanged, this.index, this.group});

  final PendingDownload source;
  final List<PendingDownload>? group;
  Iterable<PendingDownload> get members => group ?? [source];
  final int? index;
  final VoidCallback onChanged;

  bool get batch => index == null;
  OptionValues get edits => batch
      ? {for (final member in members) ...member.downloadOptions.batch}
      : source.downloadOptions.overrides[index] ?? const {};

  List<DownloadField> _fields(OptionValues draft) {
    if (!batch) return source.downloadOptions.evaluate(source.result!.res, index!, draft: draft).fields;
    final fields = <String, DownloadField>{};
    for (final member in members) {
      for (final field in member.downloadOptions.batchFields(member.result!.res, member.selected, draft)) {
        fields.putIfAbsent(field.setting.name, () => field);
      }
    }
    return fields.values.toList();
  }

  void _commit(OptionValues draft) {
    if (batch) {
      for (final member in members) {
        for (final field in member.result!.res.options!) {
          if (draft.containsKey(field.name)) member.downloadOptions.batch[field.name] = draft[field.name];
        }
      }
    } else {
      source.downloadOptions.overrides[index!] = draft;
    }
    onChanged();
  }

  static const double _maxWidth = 400;
  static const double _moreWidth = 36;

  static double _controlWidth(Setting field) {
    if (field.type == SettingType.boolean) return 128;
    if (field.multiple) return 144;
    return field.options?.isNotEmpty == true ? 104 : 168;
  }

  // Size the column from the declared fields so the file names do not shift
  // when a switch changes which choices are available.
  static double inlineWidth(List<Setting>? fields) {
    if (fields == null || fields.isEmpty) return 0;
    double width = (fields.length - 1) * AppDesignTokens.space8;
    for (final field in fields) {
      width += _controlWidth(field);
      if (width >= _maxWidth) return _maxWidth;
    }
    return width;
  }

  static int _visibleCount(List<DownloadField> fields, double width) {
    for (final (i, field) in fields.indexed) {
      final reserve = i == fields.length - 1 ? 0 : _moreWidth + AppDesignTokens.space8;
      width -= _controlWidth(field.setting);
      if (width < reserve) return i;
      width -= AppDesignTokens.space8;
    }
    return fields.length;
  }

  void _edit(Setting field, Object? value) => _commit({...edits, field.name: value});

  Widget _control(DownloadField state) {
    final field = state.setting;
    if (field.type == SettingType.boolean) {
      return Switch(
        value: state.value == true,
        gap: AppDesignTokens.space4,
        onChanged: (value) => _edit(field, value),
        leading: Flexible(
          child: Text(field.title, maxLines: 1, overflow: TextOverflow.ellipsis, style: const TextStyle(fontSize: 12)),
        ),
      );
    }
    if (field.options?.isNotEmpty != true) {
      return Row(
        children: [
          Flexible(
            child: Text(
              field.title,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: const TextStyle(fontSize: 12),
            ),
          ),
          const SizedBox(width: AppDesignTokens.space4),
          Expanded(
            child: DownloadOptionText(state: state, onChange: (value) => _edit(field, value)),
          ),
        ],
      );
    }
    return DownloadChoiceSelect(
      state: state,
      batch: batch,
      placeholder: field.title,
      matching: batch
          ? () => [
              for (final member in members)
                if (member.result!.res.options!.any((f) => f.name == field.name))
                  ...member.downloadOptions.matching(member.result!.res, member.selected, field),
            ]
          : null,
      onChange: (value) => _edit(field, value),
    );
  }

  @override
  Widget build(BuildContext context) {
    final fields = _fields(edits);
    if (fields.isEmpty) return const SizedBox.shrink();
    final title = batch ? context.l10n.batchOptions : context.l10n.downloadSettings;
    final palette = AppPalette.of(context);
    // Keep common controls first without changing evaluation order.
    final controls = [
      ...fields.where((s) => s.setting.type != SettingType.boolean && s.setting.options?.isNotEmpty == true),
      ...fields.where((s) => s.setting.type == SettingType.boolean),
      ...fields.where((s) => s.setting.type != SettingType.boolean && s.setting.options?.isNotEmpty != true),
    ];
    return LayoutBuilder(
      builder: (context, constraints) {
        final count = _visibleCount(controls, constraints.maxWidth.clamp(0, _maxWidth));
        final hidden = controls.skip(count);
        final invalid = hidden.any((state) => !state.valid && !(batch && state.value == null));
        final unavailable = hidden.any((state) => state.unavailable);
        final warning = invalid
            ? context.l10n.invalidOption
            : unavailable
            ? context.l10n.batchOptionUnavailable
            : null;
        return Row(
          mainAxisAlignment: MainAxisAlignment.end,
          children: [
            for (final (i, state) in controls.take(count).indexed) ...[
              if (i > 0) const SizedBox(width: AppDesignTokens.space8),
              SizedBox(
                key: ValueKey(state.setting.name),
                width: _controlWidth(state.setting).clamp(0.0, constraints.maxWidth),
                child: AppTooltip(
                  message: state.unavailable
                      ? context.l10n.batchOptionUnavailable
                      : !state.valid && !(batch && state.value == null)
                      ? context.l10n.invalidOption
                      : state.setting.title,
                  child: Row(
                    children: [
                      if (!state.valid && !(batch && state.value == null) || state.unavailable)
                        Icon(
                          Icons.info_outline,
                          size: 14,
                          color: state.unavailable ? palette.textSecondary : palette.error,
                        ),
                      Expanded(
                        child: batch && state.setting.type == SettingType.boolean
                            ? Align(alignment: Alignment.centerRight, child: _control(state))
                            : _control(state),
                      ),
                    ],
                  ),
                ),
              ),
            ],
            if (hidden.isNotEmpty) ...[
              if (count > 0) const SizedBox(width: AppDesignTokens.space8),
              SizedBox(
                width: _moreWidth,
                child: AppTooltip(
                  message: warning ?? hidden.map((state) => state.setting.title).join(' · '),
                  child: Semantics(
                    label: warning ?? title,
                    child: IconButton.ghost(
                      key: const ValueKey('more-options'),
                      size: ButtonSize.small,
                      onPressed: () => _open(context, title, controls.take(count).map((s) => s.setting.name).toSet()),
                      icon: Icon(Icons.tune, size: 18, color: invalid ? palette.error : palette.textSecondary),
                    ),
                  ),
                ),
              ),
            ],
          ],
        );
      },
    );
  }

  Future<void> _open(BuildContext context, String title, Set<String> inline) async {
    final draft = {...edits};
    final dialog = showAppDialog<bool>(
      // A new route must not inherit the previous dialog's mobile drawer.
      context: ModalRoute.of(context)?.subtreeContext ?? context,
      builder: (context) => DrawerOverlay(
        child: StatefulBuilder(
          builder: (context, update) {
            final fields = _fields(draft).where((state) => !inline.contains(state.setting.name));
            final valid = fields.every((state) => state.valid || (batch && state.value == null));
            return AlertDialog(
              title: Text(title),
              content: ConstrainedBox(
                constraints: BoxConstraints(maxHeight: MediaQuery.sizeOf(context).height * .52, maxWidth: 400),
                child: SingleChildScrollView(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      for (final state in fields)
                        DownloadOptionEditor(
                          key: ValueKey(state.setting.name),
                          state: state,
                          batch: batch,
                          onChange: (value) => update(() => draft[state.setting.name] = value),
                        ),
                    ],
                  ),
                ),
              ),
              actions: [
                GhostButton(onPressed: () => closeOverlay(context, false), child: Text(context.l10n.cancel)),
                PrimaryButton(
                  onPressed: valid ? () => closeOverlay(context, true) : null,
                  child: Text(context.l10n.save),
                ),
              ],
            );
          },
        ),
      ),
    );
    if (await dialog.future == true && context.mounted) _commit(draft);
  }
}

/// A shared edit still belongs to each URL's own preview session.
class ResourceOptionBar extends StatefulWidget {
  const ResourceOptionBar({super.key, required this.sources, required this.onChanged});
  final List<PendingDownload> sources;
  final VoidCallback onChanged;

  @override
  State<ResourceOptionBar> createState() => _ResourceOptionBarState();
}

class _ResourceOptionBarState extends State<ResourceOptionBar> {
  String? _selected;

  @override
  Widget build(BuildContext context) {
    final groups = <String, List<PendingDownload>>{};
    final schemas = <String, Map<String, String>>{};
    final titles = <String, String>{};
    for (final source in widget.sources) {
      if (source.created || !source.hasBatchOptions) continue;
      final result = source.result!;
      final identity = result.extensionIdentity ?? '';
      final title = result.extensionTitle ?? '';
      final label = title.isNotEmpty
          ? title
          : identity.isNotEmpty
          ? identity
          : context.l10n.batchOptions;
      // Older servers cannot identify the provider. Keep those links separate.
      final provider = identity.isEmpty ? 'link:${source.id}' : 'ext:$identity';
      final fields = {for (final f in result.res.options!) f.name: jsonEncode(f.toJson()..remove('value'))};
      var key = provider;
      var number = 1;
      while (schemas.containsKey(key) &&
          fields.entries.any((e) => schemas[key]!.containsKey(e.key) && schemas[key]![e.key] != e.value)) {
        key = '$provider#${++number}';
      }
      (schemas[key] ??= {}).addAll(fields);
      (groups[key] ??= []).add(source);
      titles[key] = label;
    }
    if (groups.isEmpty) return const SizedBox.shrink();
    final active = groups.containsKey(_selected) ? _selected! : groups.keys.first;
    final members = groups[active]!;
    String label(String key) {
      final name = titles[key]!;
      final same = titles.keys.where((k) => titles[k] == name).toList();
      return same.length == 1 ? name : '$name ${same.indexOf(key) + 1}';
    }

    return LayoutBuilder(
      builder: (context, bounds) {
        final width = bounds.maxWidth;
        final selectorWidth = groups.length > 1 ? (width - 136).clamp(72.0, 132.0) : 0.0;
        final fields = {
          for (final m in members)
            for (final f in m.result!.res.options!) f.name: f,
        };
        final available = width - selectorWidth - (groups.length > 1 ? 8 : 0);
        final preferred = fields.length > 1 && MediaQuery.sizeOf(context).width < 720
            ? 36.0
            : DownloadOptionPicker.inlineWidth(fields.values.toList());
        return Row(
          mainAxisAlignment: MainAxisAlignment.end,
          children: [
            if (groups.length > 1) ...[
              Select<String>(
                key: const ValueKey('resolve-option-provider'),
                value: active,
                constraints: BoxConstraints.tightFor(width: selectorWidth),
                padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 4),
                itemBuilder: (_, key) => Text(
                  label(key),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(fontSize: 12),
                ),
                popup: (_) => SelectPopup<String>(
                  items: SelectItemList(
                    children: [
                      for (final key in groups.keys) SelectItemButton<String>(value: key, child: Text(label(key))),
                    ],
                  ),
                ),
                onChanged: (key) => setState(() => _selected = key),
              ),
              const SizedBox(width: 8),
            ],
            SizedBox(
              width: preferred.clamp(0.0, available.clamp(0.0, 400.0)),
              child: DownloadOptionPicker(
                key: ValueKey('resolve-options-folder:${members.first.id}'),
                source: members.first,
                group: members,
                onChanged: widget.onChanged,
              ),
            ),
          ],
        );
      },
    );
  }
}
