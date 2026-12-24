import 'package:flutter/material.dart' show Icons;
import 'package:flutter/widgets.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' as shad;

import '../../api/model/downloader_config.dart';
import '../../l10n/l10n.dart';
import '../theme/app_design_tokens.dart';
import '../theme/app_palette.dart';
import 'app_tooltip.dart';

/// Opens a popover listing the recently used download directories, newest
/// first, with an entry that hands over to the directory picker.
///
/// The list is normalized before it is shown so a config written by an older
/// client or hand edited cannot show duplicate, blank or over-limit entries.
class RecentDownloadDirectoriesDropdown extends StatelessWidget {
  const RecentDownloadDirectoriesDropdown({
    super.key,
    required this.directories,
    required this.onSelected,
    this.onBrowse,
    this.buttonKey,
    this.browseKey,
    this.itemKeyPrefix = 'recent-download-directory',
  });

  final List<String> directories;
  final ValueChanged<String> onSelected;

  /// Invoked after the popover closes when the user picks the browse entry.
  final VoidCallback? onBrowse;
  final Key? buttonKey;
  final Key? browseKey;
  final String itemKeyPrefix;

  void _showDirectories(BuildContext context) {
    final items = normalizeRecentDownloadDirectories(directories);
    const shad.PopoverOverlayHandler().show<void>(
      context: context,
      alignment: Alignment.topRight,
      anchorAlignment: Alignment.bottomRight,
      offset: const Offset(0, AppDesignTokens.space4),
      builder: (popoverContext) {
        final palette = AppPalette.of(popoverContext);
        final l10n = popoverContext.l10n;
        return shad.Card(
          padding: const EdgeInsets.all(AppDesignTokens.space8),
          child: SizedBox(
            width: 320,
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxHeight: 320),
              child: SingleChildScrollView(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    if (items.isEmpty)
                      Padding(
                        padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 10),
                        child: Text(
                          key: const ValueKey('recent-download-directories-empty'),
                          l10n.noRecentDownloadDirectories,
                          style: TextStyle(color: palette.textMuted, fontSize: 12),
                        ),
                      )
                    else
                      for (final entry in items.indexed)
                        shad.GhostButton(
                          key: ValueKey('$itemKeyPrefix-${entry.$1}'),
                          onPressed: () {
                            shad.closeOverlay(popoverContext);
                            onSelected(entry.$2);
                          },
                          child: SizedBox(
                            width: double.infinity,
                            child: Row(
                              children: [
                                Icon(Icons.folder_outlined, size: 15, color: palette.textMuted),
                                const SizedBox(width: 8),
                                Expanded(
                                  child: AppTooltip(
                                    message: entry.$2,
                                    child: Text(
                                      entry.$2,
                                      maxLines: 1,
                                      overflow: TextOverflow.ellipsis,
                                      textAlign: TextAlign.start,
                                      style: TextStyle(color: palette.textPrimary, fontSize: 12.5),
                                    ),
                                  ),
                                ),
                              ],
                            ),
                          ),
                        ),
                    if (onBrowse != null) ...[
                      if (items.isNotEmpty)
                        Padding(
                          padding: const EdgeInsets.symmetric(vertical: 4),
                          child: Container(height: 1, color: palette.border),
                        ),
                      shad.GhostButton(
                        key: browseKey ?? const ValueKey('recent-download-directories-browse'),
                        onPressed: () {
                          shad.closeOverlay(popoverContext);
                          onBrowse!();
                        },
                        child: SizedBox(
                          width: double.infinity,
                          child: Row(
                            children: [
                              Icon(Icons.folder_open_outlined, size: 15, color: palette.textSecondary),
                              const SizedBox(width: 8),
                              Text(
                                l10n.browseDirectories,
                                style: TextStyle(color: palette.textPrimary, fontSize: 12.5),
                              ),
                            ],
                          ),
                        ),
                      ),
                    ],
                  ],
                ),
              ),
            ),
          ),
        );
      },
    );
  }

  @override
  Widget build(BuildContext context) {
    return AppTooltip(
      message: context.l10n.recentDownloadDirectories,
      child: shad.IconButton.outline(
        key: buttonKey,
        onPressed: () => _showDirectories(context),
        icon: const Icon(Icons.expand_more, size: 18),
      ),
    );
  }
}
