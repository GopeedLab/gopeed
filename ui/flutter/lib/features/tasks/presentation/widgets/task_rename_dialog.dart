import 'package:flutter/widgets.dart';
import 'package:path/path.dart' as path;
import 'package:shadcn_flutter/shadcn_flutter.dart' hide Column, Expanded, Row;

import '../../../../shared/theme/app_palette.dart';
import '../../../../shared/widgets/app_dialog.dart';
import '../../../../shared/widgets/app_primary_button.dart';
import '../../../../shared/widgets/app_text_field.dart';
import '../../../../l10n/l10n.dart';
import '../../domain/file_name_validation.dart';
import '../../domain/task_record.dart';

Future<void> showTaskRenameDialog(
  BuildContext context,
  TaskRecord task, {
  required Future<void> Function(String name) onRename,
}) async {
  final controller = TextEditingController(text: task.name);
  final focusNode = FocusNode();
  final dialog = showAppDialog<void>(
    context: context,
    barrierDismissable: false,
    builder: (_) => _TaskRenameDialog(task: task, controller: controller, focusNode: focusNode, onRename: onRename),
  );
  try {
    await dialog.future;
  } finally {
    controller.dispose();
    focusNode.dispose();
  }
}

class _TaskRenameDialog extends StatefulWidget {
  const _TaskRenameDialog({required this.task, required this.controller, required this.focusNode, required this.onRename});

  final TaskRecord task;
  final TextEditingController controller;
  final FocusNode focusNode;
  final Future<void> Function(String name) onRename;

  @override
  State<_TaskRenameDialog> createState() => _TaskRenameDialogState();
}

class _TaskRenameDialogState extends State<_TaskRenameDialog> {
  String? _errorText;
  bool _selectStarted = false;
  bool _submitting = false;

  @override
  void initState() {
    super.initState();
    widget.focusNode.addListener(_selectInitialName);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) widget.focusNode.requestFocus();
    });
  }

  @override
  void dispose() {
    widget.focusNode.removeListener(_selectInitialName);
    super.dispose();
  }

  void _selectInitialName() {
    if (!widget.focusNode.hasFocus || _selectStarted) return;
    _selectStarted = true;
    final name = widget.controller.text;
    final end = widget.task.isFolder ? name.length : name.length - path.extension(name).length;
    widget.controller.selection = TextSelection(baseOffset: 0, extentOffset: end);
  }

  Future<void> _submit() async {
    if (_submitting) return;
    final name = widget.controller.text.trim();
    final validationError = validateFileName(name);
    if (validationError != null) {
      setState(() => _errorText = _validationMessage(context.l10n, validationError));
      return;
    }
    if (name == widget.task.name) {
      closeOverlay(context);
      return;
    }
    setState(() {
      _submitting = true;
      _errorText = null;
    });
    try {
      await widget.onRename(name);
      if (mounted) closeOverlay(context);
    } catch (error) {
      if (!mounted) return;
      setState(() {
        _submitting = false;
        _errorText = _submitErrorMessage(context.l10n, error);
      });
    }
  }

  String _validationMessage(AppLocalizations l10n, FileNameValidationError error) {
    return switch (error) {
      FileNameValidationError.empty => l10n.renameTaskNameEmpty,
      FileNameValidationError.invalidName => l10n.renameTaskNameInvalid,
      FileNameValidationError.pathSeparator => l10n.renameTaskNamePathSeparator,
      FileNameValidationError.invalidCharacter => l10n.renameTaskNameInvalidCharacter,
      FileNameValidationError.trailingDot => l10n.renameTaskNameInvalidCharacter,
      FileNameValidationError.reservedDeviceName => l10n.renameTaskNameReserved,
    };
  }

  String _submitErrorMessage(AppLocalizations l10n, Object error) {
    final message = error.toString().toLowerCase();
    if (message.contains('already exists')) return l10n.renameTaskNameExists;
    if (message.contains('reserved device name')) return l10n.renameTaskNameReserved;
    return l10n.renameTaskFailed;
  }

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    return AlertDialog(
      barrierColor: Colors.transparent,
      title: Text(context.l10n.rename),
      content: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 520),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Text(context.l10n.name, style: TextStyle(color: palette.textPrimary, fontSize: 12)),
            const SizedBox(height: 6),
            AppTextField(key: const ValueKey('rename-task-input'), controller: widget.controller, focusNode: widget.focusNode),
            if (_errorText != null) ...[
              const SizedBox(height: 10),
              Text(_errorText!, key: const ValueKey('rename-task-error'), style: TextStyle(color: palette.error, fontSize: 12)),
            ],
          ],
        ),
      ),
      actions: [
        SecondaryButton(onPressed: _submitting ? null : () => closeOverlay(context), child: Text(context.l10n.cancel)),
        AppPrimaryButton(
          key: const ValueKey('rename-task-confirm'),
          onPressed: _submitting ? null : _submit,
          child: Text(context.l10n.confirm),
        ),
      ],
    );
  }
}
