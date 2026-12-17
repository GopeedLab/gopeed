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
  const DownloadOptionPicker({super.key, required this.source, required this.onChanged, this.index});

  final PendingDownload source;
  final int? index;
  final VoidCallback onChanged;

  bool get batch => index == null;
  OptionValues get edits => batch ? source.downloadOptions.batch : source.downloadOptions.overrides[index] ?? const {};

  List<DownloadField> _fields(OptionValues draft) {
    final resource = source.result!.res;
    return batch
        ? source.downloadOptions.batchFields(resource, source.selected, draft)
        : source.downloadOptions.evaluate(resource, index!, draft: draft).fields;
  }

  void _commit(OptionValues draft) {
    if (batch) {
      source.downloadOptions.batch
        ..clear()
        ..addAll(draft);
    } else {
      source.downloadOptions.overrides[index!] = draft;
    }
    onChanged();
  }

  void _reset(OptionValues draft, Setting field) {
    if (batch) {
      draft[field.name] = null;
    } else {
      draft.remove(field.name);
    }
  }

  static const double _maxWidth = 400;
  static const double _moreWidth = 58;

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
    if (fields.length == 1) return 1;
    for (final (i, field) in fields.indexed) {
      final reserve = i == fields.length - 1 ? 0 : _moreWidth + AppDesignTokens.space8;
      width -= _controlWidth(field.setting);
      if (width < reserve) return i;
      width -= AppDesignTokens.space8;
    }
    return fields.length;
  }

  void _edit(Setting field, Object? value) {
    final draft = {...edits};
    if (value == null) {
      _reset(draft, field);
    } else {
      draft[field.name] = value;
    }
    _commit(draft);
  }

  Widget _control(BuildContext context, DownloadField state) {
    final field = state.setting;
    final reset = batch ? context.l10n.fileDefaults : context.l10n.followSettings;
    if (field.type == SettingType.boolean) {
      final shared = source.downloadOptions.batch;
      final hasBatchValue = shared.containsKey(field.name)
          ? shared[field.name] != null
          : source.result!.res.options?.any((f) => f.name == field.name && f.value != null) == true;
      final reversible = !batch && !hasBatchValue && field.value != null;
      final edited = batch ? state.value != null : edits.containsKey(field.name);
      return Row(
        mainAxisAlignment: MainAxisAlignment.end,
        children: [
          if (edited && !(reversible && state.value != field.value))
            Padding(
              padding: const EdgeInsetsDirectional.only(end: AppDesignTokens.space4),
              child: AppTooltip(
                message: reset,
                child: GhostButton(
                  density: ButtonDensity.compact,
                  onPressed: () => _edit(field, null),
                  child: const Icon(Icons.refresh, size: 14),
                ),
              ),
            ),
          Flexible(
            child: Switch(
              value: state.value == true,
              gap: AppDesignTokens.space4,
              onChanged: (value) => _edit(field, reversible && value == field.value ? null : value),
              leading: Flexible(
                child: Text(
                  field.title,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(fontSize: 12),
                ),
              ),
            ),
          ),
        ],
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
          if (batch ? state.value != null : edits.containsKey(field.name))
            AppTooltip(
              message: reset,
              child: GhostButton(
                density: ButtonDensity.compact,
                onPressed: () => _edit(field, null),
                child: const Icon(Icons.refresh, size: 14),
              ),
            ),
        ],
      );
    }
    return DownloadChoiceSelect(
      state: state,
      batch: batch,
      placeholder: field.title,
      matching: batch ? () => source.downloadOptions.matching(source.result!.res, source.selected, field) : null,
      resetLabel: reset,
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
        final summary = hidden.expand((field) => field.summary).join(' · ');
        final description = summary.isEmpty ? title : '$title · $summary';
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
                      Expanded(child: _control(context, state)),
                    ],
                  ),
                ),
              ),
            ],
            if (hidden.isNotEmpty) ...[
              if (count > 0) const SizedBox(width: AppDesignTokens.space8),
              SizedBox(
                width: count > 0 ? _moreWidth : constraints.maxWidth,
                child: AppTooltip(
                  message: warning ?? hidden.map((state) => state.setting.title).join(' · '),
                  child: OutlineButton(
                    key: const ValueKey('more-options'),
                    density: ButtonDensity.compact,
                    onPressed: () => _open(context, title, controls.take(count).map((s) => s.setting.name).toSet()),
                    child: Padding(
                      padding: const EdgeInsets.symmetric(
                        horizontal: AppDesignTokens.space4,
                        vertical: AppDesignTokens.space4,
                      ),
                      child: Row(
                        children: [
                          if (count == 0 && warning != null) ...[
                            Icon(Icons.info_outline, size: 14, color: invalid ? palette.error : palette.textSecondary),
                            const SizedBox(width: AppDesignTokens.space4),
                          ],
                          Expanded(
                            child: Text(
                              count > 0
                                  ? '+${hidden.length}'
                                  : batch || summary.isEmpty
                                  ? description
                                  : summary,
                              maxLines: count > 0 ? 1 : 2,
                              textAlign: count > 0 ? TextAlign.center : TextAlign.start,
                              overflow: TextOverflow.ellipsis,
                              style: TextStyle(fontSize: 12, height: 1.2, color: invalid ? palette.error : null),
                            ),
                          ),
                          const Icon(Icons.expand_more, size: 14),
                        ],
                      ),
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
    final resets = <String, int>{};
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
                          key: ValueKey((state.setting.name, resets[state.setting.name])),
                          state: state,
                          batch: batch,
                          edited: draft.containsKey(state.setting.name),
                          onReset: () => update(() {
                            _reset(draft, state.setting);
                            resets.update(state.setting.name, (count) => count + 1, ifAbsent: () => 1);
                          }),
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
