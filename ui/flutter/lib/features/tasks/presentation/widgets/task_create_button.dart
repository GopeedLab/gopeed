import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;
import 'package:flutter/material.dart' show Icons;
import 'package:flutter/widgets.dart';

import '../../../../l10n/l10n.dart';
import '../../../../shared/theme/app_design_tokens.dart';
import '../../../../shared/widgets/app_primary_button.dart';

/// Shared creation action for task headers and empty-list guidance.
class TaskCreateButton extends StatelessWidget {
  const TaskCreateButton({
    super.key,
    required this.onPressed,
    this.minHeight = 0,
    this.compact = false,
    this.iconOnly = false,
  });

  final VoidCallback onPressed;
  final double minHeight;
  final bool compact;

  /// Drops the label and keeps a plus, for a header row with no room for both
  /// the title and a labelled button. The label stays as the accessible name.
  final bool iconOnly;

  @override
  Widget build(BuildContext context) {
    final glyphSize = compact ? 16.0 : 20.0;
    final label = context.l10n.create;
    return ConstrainedBox(
      constraints: BoxConstraints(
        minHeight: minHeight,
        // A plus button is a square; a labelled one only has to be tall enough.
        minWidth: iconOnly ? minHeight : 0,
      ),
      child: AppPrimaryButton(
        onPressed: onPressed,
        size: compact ? shad.ButtonSize.small : shad.ButtonSize.normal,
        child: iconOnly
            ? Semantics(
                label: label,
                button: true,
                child: Icon(Icons.add, size: glyphSize),
              )
            : Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Icon(Icons.add, size: compact ? 16 : null),
                  SizedBox(width: compact ? AppDesignTokens.space4 : AppDesignTokens.space8),
                  Flexible(
                    child: Text(
                      label,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: compact ? const TextStyle(fontSize: 13) : null,
                    ),
                  ),
                ],
              ),
      ),
    );
  }
}
