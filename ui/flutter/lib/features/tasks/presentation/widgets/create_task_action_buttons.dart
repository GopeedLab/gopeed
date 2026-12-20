import 'package:flutter/widgets.dart' as flutter;
import 'package:shadcn_flutter/shadcn_flutter.dart';

import '../../../../shared/theme/app_design_tokens.dart';
import '../../../../shared/widgets/app_loading_button.dart';

class CreateTaskActionButtons extends StatelessWidget {
  const CreateTaskActionButtons({
    super.key,
    required this.submitting,
    required this.onCancel,
    required this.onSubmit,
    required this.cancelLabel,
    required this.submitLabel,
    this.cancelButtonKey,
    this.submitButtonKey,
  });

  final bool submitting;
  final VoidCallback onCancel;
  final VoidCallback? onSubmit;
  final String cancelLabel;
  final String submitLabel;
  final Key? cancelButtonKey;
  final Key? submitButtonKey;

  @override
  Widget build(BuildContext context) {
    return flutter.Wrap(
      // A wrap, not a row: at a large system text size the two buttons are
      // wider than a narrow window and have to move to a second line instead of
      // painting outside it.
      alignment: flutter.WrapAlignment.end,
      spacing: AppDesignTokens.space12,
      runSpacing: AppDesignTokens.space8,
      children: [
        SecondaryButton(
          key: cancelButtonKey,
          onPressed: submitting ? null : onCancel,
          // A minimum, not a fixed width: at a large system text size a fixed
          // 68 px box breaks the label in the middle of a word.
          child: ConstrainedBox(
            constraints: const BoxConstraints(minWidth: _actionContentWidth),
            child: Center(widthFactor: 1, child: Text(cancelLabel, maxLines: 1, softWrap: false)),
          ),
        ),
        AppLoadingButton(
          key: submitButtonKey,
          onPressed: onSubmit,
          loading: submitting,
          variant: AppLoadingButtonVariant.primary,
          child: ConstrainedBox(
            constraints: const BoxConstraints(minWidth: _actionContentWidth),
            child: Center(widthFactor: 1, child: Text(submitLabel, maxLines: 1, softWrap: false)),
          ),
        ),
      ],
    );
  }
}

const _actionContentWidth = 68.0;
