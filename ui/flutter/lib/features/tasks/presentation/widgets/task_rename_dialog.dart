import 'package:flutter/widgets.dart';
import 'package:path/path.dart' as path;
import 'package:shadcn_flutter/shadcn_flutter.dart' hide Column, Expanded, Row;

import '../../../../shared/theme/app_palette.dart';
import '../../../../shared/widgets/app_dialog.dart';
import '../../../../shared/widgets/app_primary_button.dart';
import '../../../../shared/widgets/app_text_field.dart';
import '../../../../l10n/l10n.dart';
import '../../domain/task_record.dart';

Future<String?> showTaskRenameDialog(BuildContext context, TaskRecord task) async {
  final controller = TextEditingController(text: task.name);
  final focusNode = FocusNode();
  final dialog = showAppDialog<String?>(
    context: context,
    barrierDismissable: false,
    builder: (_) => _TaskRenameDialog(controller: controller, focusNode: focusNode),
  );
  try {
    return await dialog.future;
  } finally {
    controller.dispose();
    focusNode.dispose();
  }
}

class _TaskRenameDialog extends StatefulWidget {
  const _TaskRenameDialog({required this.controller, required this.focusNode});

  final TextEditingController controller;
  final FocusNode focusNode;

  @override
  State<_TaskRenameDialog> createState() => _TaskRenameDialogState();
}

class _TaskRenameDialogState extends State<_TaskRenameDialog> {
  String? _errorText;
  bool _selectStarted = false;

  @override
  void initState() {
    super.initState();
    widget.focusNode.addListener(_selectStem);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) widget.focusNode.requestFocus();
    });
  }

  @override
  void dispose() {
    widget.focusNode.removeListener(_selectStem);
    super.dispose();
  }

  void _selectStem() {
    if (!widget.focusNode.hasFocus || _selectStarted) return;
    _selectStarted = true;
    final name = widget.controller.text;
    final extension = path.extension(name);
    widget.controller.selection = TextSelection(baseOffset: 0, extentOffset: name.length - extension.length);
  }

  void _submit() {
    final name = widget.controller.text.trim();
    if (_isInvalidName(name)) {
      setState(() => _errorText = context.l10n.renameTaskInvalidName);
      return;
    }
    closeOverlay(context, name);
  }

  bool _isInvalidName(String name) => name.isEmpty || name == '.' || name == '..' || name.contains('/') || name.contains('\\');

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
        SecondaryButton(onPressed: () => closeOverlay(context), child: Text(context.l10n.cancel)),
        AppPrimaryButton(
          key: const ValueKey('rename-task-confirm'),
          onPressed: _submit,
          child: Text(context.l10n.confirm),
        ),
      ],
    );
  }
}
