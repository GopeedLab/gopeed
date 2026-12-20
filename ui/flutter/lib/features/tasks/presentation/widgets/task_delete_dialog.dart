import 'package:flutter/widgets.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' hide Column, Expanded, Row;

import '../../../../core/capabilities/storage_capability.dart';
import '../../../../shared/theme/app_palette.dart';
import '../../../../shared/theme/app_design_tokens.dart';
import '../../../../l10n/l10n.dart';
import '../../../../shared/widgets/app_dialog.dart';

Future<bool?> showRememberedTaskDeleteDialog(
  BuildContext context, {
  required AppStorageService storage,
  required int taskCount,
  int? memberCount,
  int? fileCount,
}) async {
  final saved = await storage.getLastDeleteTaskKeep();
  if (!context.mounted) return null;
  final keepFiles = await showTaskDeleteDialog(
    context,
    taskCount: taskCount,
    keepFiles: saved,
    memberCount: memberCount,
    fileCount: fileCount,
  );
  if (keepFiles == null || !context.mounted) return null;
  await storage.saveLastDeleteTaskKeep(keepFiles);
  return keepFiles;
}

Future<bool?> showTaskDeleteDialog(
  BuildContext context, {
  required int taskCount,
  required bool keepFiles,
  int? memberCount,
  int? fileCount,
}) async {
  var deleteFiles = !keepFiles;
  final dialog = showAppDialog<bool?>(
    context: context,
    barrierDismissable: false,
    builder: (dialogContext) {
      return StatefulBuilder(
        builder: (dialogContext, setDialogState) {
          final palette = AppPalette.of(dialogContext);
          final contentWidth = (MediaQuery.sizeOf(dialogContext).width - 128).clamp(180.0, 380.0);
          return AlertDialog(
            barrierColor: Colors.transparent,
            leading: Container(
              key: const ValueKey('task-delete-dialog-icon'),
              width: 40,
              height: 40,
              decoration: BoxDecoration(
                color: palette.error.withValues(alpha: 0.08),
                border: Border.all(color: palette.error.withValues(alpha: 0.16)),
                borderRadius: BorderRadius.circular(10),
              ),
              alignment: Alignment.center,
              child: Icon(Icons.delete_outline, size: 20, color: palette.error),
            ),
            title: Text(dialogContext.l10n.deleteTasksTitle(taskCount)),
            content: SizedBox(
              width: contentWidth,
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  if (memberCount != null) ...[
                    Text(dialogContext.l10n.taskGroupDeleteImpact(memberCount, fileCount ?? 0)),
                    const SizedBox(height: AppDesignTokens.space16),
                  ],
                  AnimatedContainer(
                    key: const ValueKey('task-delete-files-option'),
                    duration: const Duration(milliseconds: 160),
                    padding: const EdgeInsets.symmetric(
                      horizontal: AppDesignTokens.space16,
                      vertical: AppDesignTokens.space12,
                    ),
                    decoration: BoxDecoration(
                      color: deleteFiles ? palette.error.withValues(alpha: 0.08) : palette.surfaceSoft,
                      border: Border.all(color: deleteFiles ? palette.error.withValues(alpha: 0.35) : palette.border),
                      borderRadius: BorderRadius.circular(8),
                    ),
                    child: Row(
                      children: [
                        Expanded(
                          child: Text(
                            dialogContext.l10n.deleteTaskTip,
                            style: TextStyle(color: palette.textPrimary, fontSize: 14, fontWeight: FontWeight.w500),
                          ),
                        ),
                        const SizedBox(width: AppDesignTokens.space16),
                        Switch(
                          key: const ValueKey('task-delete-files-switch'),
                          value: deleteFiles,
                          onChanged: (value) => setDialogState(() => deleteFiles = value),
                        ),
                      ],
                    ),
                  ),
                ],
              ),
            ),
            actions: [
              SecondaryButton(onPressed: () => closeOverlay(dialogContext), child: Text(dialogContext.l10n.cancel)),
              DestructiveButton(
                onPressed: () => closeOverlay(dialogContext, !deleteFiles),
                child: Text(dialogContext.l10n.delete),
              ),
            ],
          );
        },
      );
    },
  );
  return dialog.future;
}
