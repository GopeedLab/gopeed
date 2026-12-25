import 'dart:async';
import 'dart:convert';
import 'dart:math' as math;

import 'package:flutter/widgets.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' hide Column, Expanded, Row, Stack;

import '../../../../api/model/resource.dart';
import '../../../../core/icons/gopeed_icons.dart';
import '../../../../shared/widgets/app_search_field.dart';
import '../../../../shared/widgets/app_tooltip.dart';
import '../../application/pending_download.dart';
import '../../../../l10n/l10n.dart';
import '../../../../shared/theme/app_design_tokens.dart';
import '../../../../shared/theme/app_palette.dart';
import '../../../../shared/widgets/file_tree_view.dart';
import '../../../../util/util.dart';
import '../../domain/task_record.dart';
import 'download_option_picker.dart';

typedef PendingFileKey = (String, int);

class ResolveFileTree extends StatefulWidget {
  const ResolveFileTree({super.key, required this.sources, required this.onSelectionChanged, this.onOptionsChanged});

  final List<PendingDownload> sources;
  final ValueChanged<Set<PendingFileKey>> onSelectionChanged;
  final VoidCallback? onOptionsChanged;

  @override
  State<ResolveFileTree> createState() => _ResolveFileTreeState();
}

class _ResolveFileTreeState extends State<ResolveFileTree> {
  late List<FileTreeItem<PendingFileKey>> _treeItems;
  late Map<PendingFileKey, FileInfo> _files;
  late Map<String, String> _labels;
  late Map<String, PendingDownload> _sourcesById;
  late Map<String, PendingDownload> _sourcesByRootKey;
  bool _hasOptions = false;
  double _optionWidth = 0;
  bool _hasThumbnails = false;
  final _searchController = TextEditingController();
  String _query = '';
  final Set<PendingFileKey> _selected = {};
  final Set<_FileTypeFilter> _activeTypeFilters = {};

  @override
  void initState() {
    super.initState();
    _rebuildTreeItems();
  }

  @override
  void dispose() {
    _searchController.dispose();
    super.dispose();
  }

  @override
  void didUpdateWidget(covariant ResolveFileTree oldWidget) {
    super.didUpdateWidget(oldWidget);
    final previousFiles = _files;
    _rebuildTreeItems();
    if (previousFiles.length != _files.length || !previousFiles.keys.every(_files.containsKey)) {
      _activeTypeFilters.clear();
    }
  }

  void _rebuildTreeItems() {
    _hasOptions = false;
    _optionWidth = 0;
    _hasThumbnails = false;
    _files = {};
    _labels = {};
    _treeItems = [];
    _sourcesById = {for (final source in widget.sources) source.id: source};
    _sourcesByRootKey = {for (final source in widget.sources) 'folder:${source.id}': source};
    _selected.clear();
    for (final source in widget.sources) {
      if (source.result == null) {
        _labels[source.id] = source.name;
        _treeItems.add(
          FileTreeItem(
            key: source.id,
            path: source.id,
            name: source.name,
            size: 0,
            data: (source.id, -1),
            directoryOnly: true,
          ),
        );
        continue;
      }
      final files = source.files.isEmpty ? [FileInfo(name: source.name)] : source.files;
      // A non-empty resource name is a real directory, even for one file.
      final hasRoot = source.result!.res.name.trim().isNotEmpty;
      if (hasRoot) _labels[source.id] = source.name;
      for (final entry in files.indexed) {
        final key = (source.id, entry.$1);
        final file = entry.$2;
        final configurable = source.hasFileOptions(entry.$1);
        _hasOptions |= configurable;
        if (configurable) _optionWidth = math.max(_optionWidth, DownloadOptionPicker.inlineWidth(file.options));
        _hasThumbnails |= file.thumbnail != null;
        if (!source.created) {
          _files[key] = file;
          if (source.selected.contains(entry.$1)) _selected.add(key);
        }
        _treeItems.add(
          FileTreeItem<PendingFileKey>(
            key: '${source.id}:${entry.$1}',
            path: hasRoot ? '${source.id}/${file.path}' : file.path,
            namespace: hasRoot ? '' : source.id,
            name: source.rowErrors.containsKey(entry.$1)
                ? '${file.name} · ${source.rowErrors[entry.$1]}'
                : configurable && _selected.contains(key)
                ? source.fileName(entry.$1)
                : file.name,
            size: file.size,
            data: key,
          ),
        );
      }
    }
  }

  bool _matchesSearch(FileTreeItem<PendingFileKey> item) {
    // Keep pending and failed sources visible. Row labels may include an error or option suffix.
    if (item.directoryOnly) return true;
    final name = _files[item.data]?.name ?? item.name;
    return name.toLowerCase().contains(_query);
  }

  @override
  Widget build(BuildContext context) {
    final searching = _query.isNotEmpty;
    final items = searching ? _treeItems.where(_matchesSearch).toList() : _treeItems;
    // Keep the full selection for submission, even when only a subset is visible.
    final visibleKeys = searching ? items.map((item) => item.data).where(_files.containsKey).toList() : _files.keys;
    final selectedCount = searching ? visibleKeys.where(_selected.contains).length : _selected.length;
    final allSelected = visibleKeys.isNotEmpty && selectedCount == visibleKeys.length;
    final partial = selectedCount > 0 && !allSelected;
    return Column(
      children: [
        if (_treeItems.length > 1 || searching) ...[
          AppSearchField(
            key: const ValueKey('resolve-search-input'),
            controller: _searchController,
            padding: AppDesignTokens.compactTextFieldPadding,
            placeholder: Text(
              context.l10n.searchFiles,
              style: TextStyle(color: AppPalette.of(context).searchHint),
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
            onChanged: (value) {
              final query = value.trim().toLowerCase();
              if (_query == query) return;
              setState(() {
                _query = query;
                _activeTypeFilters.clear();
              });
            },
          ),
          const SizedBox(height: AppDesignTokens.space8),
        ],
        Expanded(
          child: FileTreeView<PendingFileKey>(
            // Reveal nested matches on a new search and when another source resolves.
            filterKey: searching ? (_query, visibleKeys.length) : null,
            items: items,
            directoryLabels: _labels,
            emptyLabel: searching ? context.l10n.noMatchingFiles : null,
            initialExpandedDepth: 2,
            keyPrefix: 'resolve-tree',
            middleEllipsis: true,
            iconWidgetBuilder: _sourceIcon,
            iconSize: _hasThumbnails ? 40 : 18,
            rowHeight: _hasOptions || _hasThumbnails
                ? math.max(44.0, AppDensity.of(context).rowHeight)
                : AppDensity.of(context).rowHeight,
            trailingBuilder: _hasOptions ? _optionPicker : null,
            pinTrailingColumn: _hasOptions,
            preferredTrailingWidth: _optionWidth,
            contentTextStyle: TextStyle(fontSize: AppDensity.of(context).bodyFontSize, height: 1.25),
            headerLeading: ExcludeFocus(
              child: Checkbox(
                state: allSelected
                    ? CheckboxState.checked
                    : partial
                    ? CheckboxState.indeterminate
                    : CheckboxState.unchecked,
                onChanged: visibleKeys.isEmpty ? null : (_) => _setSelection(visibleKeys, !allSelected),
              ),
            ),
            leadingBuilder: (context, node) {
              final keys = node.leafItems.map((item) => item.data).where(_files.containsKey).toList();
              final count = keys.where(_selected.contains).length;
              return ExcludeFocus(
                child: Checkbox(
                  key: ValueKey('resolve-check-${node.key}'),
                  state: keys.isNotEmpty && count == keys.length
                      ? CheckboxState.checked
                      : count > 0
                      ? CheckboxState.indeterminate
                      : CheckboxState.unchecked,
                  onChanged: keys.isEmpty ? null : (_) => _setSelection(keys, count != keys.length),
                ),
              );
            },
            onNodePressed: (node) {
              final keys = node.leafItems.map((item) => item.data).where(_files.containsKey).toList();
              if (keys.isNotEmpty) _setSelection(keys, !keys.every(_selected.contains));
            },
          ),
        ),
        const SizedBox(height: 12),
        _TreeFooter(
          selectedCount: _selected.length,
          totalCount: _files.length,
          selectedSize: _selected.fold(0, (sum, key) => sum + _files[key]!.size),
          unknownSize: _selected.any((key) => _files[key]!.size <= 0),
          activeTypeFilters: _activeTypeFilters,
          onSelectVideo: () => _toggleTypeFilter(_FileTypeFilter.video, visibleKeys),
          onSelectAudio: () => _toggleTypeFilter(_FileTypeFilter.audio, visibleKeys),
          onSelectImage: () => _toggleTypeFilter(_FileTypeFilter.image, visibleKeys),
        ),
      ],
    );
  }

  Widget _optionPicker(BuildContext context, FileTreeNode<PendingFileKey> node) {
    final key = node.item?.data;
    if (key == null || !_selected.contains(key)) return const SizedBox.shrink();
    final source = _sourcesById[key.$1];
    if (source == null || source.created || key.$2 < 0 || !source.hasFileOptions(key.$2)) {
      return const SizedBox.shrink();
    }
    return DownloadOptionPicker(
      key: ValueKey('resolve-options-${node.key}'),
      source: source,
      index: key.$2,
      onChanged: () {
        setState(_rebuildTreeItems);
        widget.onOptionsChanged?.call();
      },
    );
  }

  Widget _sourceIcon(BuildContext context, FileTreeNode<PendingFileKey> node) {
    final source = node.item == null ? _sourcesByRootKey[node.key] : _sourcesById[node.item!.data.$1];
    final palette = AppPalette.of(context);
    final defaultIcon = node.isFolder ? BootstrapIcons.folder2 : taskFileTypeIcon(node.label);
    if (source == null) {
      return Icon(defaultIcon, size: 18, color: palette.textSecondary);
    }
    final thumbnail = _files[node.item?.data]?.thumbnail;
    final number = node.item?.data.$2;
    final screenWidth = MediaQuery.sizeOf(context).width;
    final showNumber = screenWidth < 520 && number != null && number >= 0 && source.files.length > 1 && _hasOptions;
    if (showNumber && (thumbnail == null || screenWidth < 360)) {
      return SizedBox(
        width: 18,
        child: FittedBox(fit: BoxFit.scaleDown, child: Text('${number + 1}')),
      );
    }
    if (thumbnail != null) {
      Widget fallback() => Icon(defaultIcon, size: 18, color: palette.textSecondary);
      return ClipRRect(
        borderRadius: BorderRadius.circular(AppDesignTokens.controlRadius),
        child: SizedBox(
          width: 40,
          height: 26,
          child: Stack(
            fit: StackFit.expand,
            children: [
              _FileThumbnail(key: ValueKey(thumbnail), url: thumbnail, fallback: fallback),
              if (showNumber)
                Align(
                  alignment: AlignmentDirectional.bottomStart,
                  child: Container(
                    color: palette.primaryActionBg.withValues(alpha: .85),
                    padding: const EdgeInsets.symmetric(horizontal: AppDesignTokens.space4),
                    child: Text(
                      '${number + 1}',
                      style: TextStyle(
                        fontSize: 10,
                        height: 1.3,
                        color: palette.primaryActionForeground,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                  ),
                ),
            ],
          ),
        ),
      );
    }
    final pending = source;
    final message = pending.loading
        ? (pending.resolving ? context.l10n.resolvingResource : context.l10n.waitingToResolve)
        : pending.resolveError ?? pending.request.url;
    return AppTooltip(
      focusable: true,
      message: message,
      child: Semantics(
        label: message,
        child: pending.loading
            ? const SizedBox(width: 18, height: 18, child: CircularProgressIndicator())
            : Icon(
                pending.resolveError != null
                    ? Icons.error_outline
                    : node.isFolder && pending.isBt
                    ? GopeedIcons.folderBt
                    : defaultIcon,
                size: 18,
                color: pending.resolveError != null ? palette.error : palette.textSecondary,
              ),
      ),
    );
  }

  void _setSelection(Iterable<PendingFileKey> keys, bool selected) {
    setState(() {
      _activeTypeFilters.clear();
      if (selected) {
        _selected.addAll(keys);
      } else {
        _selected.removeAll(keys);
      }
    });
    widget.onSelectionChanged(Set.of(_selected));
  }

  void _toggleTypeFilter(_FileTypeFilter filter, Iterable<PendingFileKey> visibleKeys) {
    if (visibleKeys.isEmpty) return;
    setState(() {
      if (!_activeTypeFilters.remove(filter)) _activeTypeFilters.add(filter);
      final extensions = {for (final active in _activeTypeFilters) ...active.extensions};
      _selected
        ..removeAll(visibleKeys)
        ..addAll(visibleKeys.where((key) => extensions.contains(_extensionOf(_files[key]!.name))));
    });
    widget.onSelectionChanged(Set.of(_selected));
  }
}

class _TreeFooter extends StatelessWidget {
  const _TreeFooter({
    required this.selectedCount,
    required this.totalCount,
    required this.selectedSize,
    required this.unknownSize,
    required this.activeTypeFilters,
    required this.onSelectVideo,
    required this.onSelectAudio,
    required this.onSelectImage,
  });

  final int selectedCount;
  final int totalCount;
  final int selectedSize;
  final bool unknownSize;
  final Set<_FileTypeFilter> activeTypeFilters;
  final VoidCallback onSelectVideo;
  final VoidCallback onSelectAudio;
  final VoidCallback onSelectImage;

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    final filters = KeyedSubtree(
      key: const ValueKey('resolve-tree-filters'),
      child: _FileTypeFilterGroup(
        videoActive: activeTypeFilters.contains(_FileTypeFilter.video),
        audioActive: activeTypeFilters.contains(_FileTypeFilter.audio),
        imageActive: activeTypeFilters.contains(_FileTypeFilter.image),
        onSelectVideo: onSelectVideo,
        onSelectAudio: onSelectAudio,
        onSelectImage: onSelectImage,
      ),
    );
    final statsStyle = TextStyle(color: palette.textSecondary, fontSize: 12, fontWeight: FontWeight.w600);
    final selectedLabel = context.l10n.selectedCount(selectedCount, totalCount);
    final baseline = MediaQuery.textScalerOf(context).scale(statsStyle.fontSize!);
    final stats = Wrap(
      key: const ValueKey('resolve-tree-selection-stats'),
      alignment: WrapAlignment.end,
      spacing: AppDesignTokens.space8,
      runSpacing: AppDesignTokens.space4,
      crossAxisAlignment: WrapCrossAlignment.start,
      children: [
        Baseline(
          baseline: baseline,
          baselineType: TextBaseline.alphabetic,
          child: Text(key: const ValueKey('resolve-tree-selected-count'), selectedLabel, style: statsStyle),
        ),
        if (!unknownSize && selectedSize > 0)
          Baseline(
            baseline: baseline,
            baselineType: TextBaseline.alphabetic,
            child: Text(
              key: const ValueKey('resolve-tree-selected-size'),
              Util.fmtByte(selectedSize),
              style: statsStyle,
            ),
          ),
      ],
    );

    return OverflowBar(
      key: const ValueKey('resolve-tree-footer'),
      spacing: AppDesignTokens.space8,
      alignment: MainAxisAlignment.spaceBetween,
      overflowAlignment: OverflowBarAlignment.end,
      overflowSpacing: AppDesignTokens.space4,
      children: [filters, stats],
    );
  }
}

class _FileTypeFilterGroup extends StatelessWidget {
  const _FileTypeFilterGroup({
    required this.videoActive,
    required this.audioActive,
    required this.imageActive,
    required this.onSelectVideo,
    required this.onSelectAudio,
    required this.onSelectImage,
  });

  final bool videoActive;
  final bool audioActive;
  final bool imageActive;
  final VoidCallback onSelectVideo;
  final VoidCallback onSelectAudio;
  final VoidCallback onSelectImage;

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    return DecoratedBox(
      decoration: BoxDecoration(
        border: Border.all(color: palette.border),
        borderRadius: BorderRadius.circular(AppDesignTokens.controlRadius),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          _FilterButton(
            key: const ValueKey('resolve-tree-filter-video'),
            icon: Icons.movie_outlined,
            active: videoActive,
            onPressed: onSelectVideo,
          ),
          _FilterDivider(color: palette.border),
          _FilterButton(
            key: const ValueKey('resolve-tree-filter-audio'),
            icon: Icons.audiotrack_outlined,
            active: audioActive,
            onPressed: onSelectAudio,
          ),
          _FilterDivider(color: palette.border),
          _FilterButton(
            key: const ValueKey('resolve-tree-filter-image'),
            icon: Icons.image_outlined,
            active: imageActive,
            onPressed: onSelectImage,
          ),
        ],
      ),
    );
  }
}

class _FilterDivider extends StatelessWidget {
  const _FilterDivider({required this.color});

  final Color color;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      width: _fileTypeFilterDividerWidth,
      height: 18,
      child: ColoredBox(color: color),
    );
  }
}

class _FilterButton extends StatelessWidget {
  const _FilterButton({super.key, required this.icon, required this.active, required this.onPressed});

  final IconData icon;
  final bool active;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    final palette = AppPalette.of(context);
    return SizedBox(
      width: _fileTypeFilterButtonWidth,
      height: 28,
      child: DecoratedBox(
        decoration: BoxDecoration(color: active ? palette.filterActiveBg : null),
        child: GhostButton(
          density: ButtonDensity.compact,
          onPressed: onPressed,
          child: Icon(icon, size: 14, color: active ? palette.brand : palette.textSecondary),
        ),
      ),
    );
  }
}

String _extensionOf(String name) {
  final index = name.lastIndexOf('.');
  if (index < 0 || index == name.length - 1) return '';
  return name.substring(index + 1).toLowerCase();
}

enum _FileTypeFilter { video, audio, image }

extension on _FileTypeFilter {
  Set<String> get extensions => switch (this) {
    _FileTypeFilter.video => _videoExts,
    _FileTypeFilter.audio => _audioExts,
    _FileTypeFilter.image => _imageExts,
  };
}

const _videoExts = <String>{'mp4', 'mkv', 'avi', 'mov', 'wmv', 'flv', 'webm', 'm4v'};
const _audioExts = <String>{'mp3', 'flac', 'wav', 'aac', 'm4a', 'ogg', 'ape'};
const _imageExts = <String>{'jpg', 'jpeg', 'png', 'gif', 'bmp', 'webp', 'svg'};
const _fileTypeFilterButtonWidth = 40.0;
const _fileTypeFilterDividerWidth = 1.0;

class _FileThumbnail extends StatefulWidget {
  const _FileThumbnail({super.key, required this.url, required this.fallback});

  final String url;
  final Widget Function() fallback;

  @override
  State<_FileThumbnail> createState() => _FileThumbnailState();
}

class _FileThumbnailState extends State<_FileThumbnail> {
  final _portal = OverlayPortalController();
  late final ImageProvider? _image = _provider(widget.url);
  Timer? _hover;
  ScrollPosition? _scroll;

  static ImageProvider? _provider(String url) {
    if (url.startsWith('data:')) {
      final prefix = RegExp(r'^data:image/(png|jpeg|webp);base64,').firstMatch(url);
      if (prefix == null) return null;
      try {
        return MemoryImage(base64.decoder.convert(url, prefix.end));
      } on FormatException {
        return null;
      }
    }
    final uri = Uri.tryParse(url);
    return uri != null && uri.isScheme('https') && uri.userInfo.isEmpty && uri.host.isNotEmpty
        ? NetworkImage(url)
        : null;
  }

  void _cancel() {
    _hover?.cancel();
    _hover = null;
    _scroll?.removeListener(_hide);
    _scroll = null;
  }

  void _hide() {
    _cancel();
    if (_portal.isShowing) _portal.hide();
  }

  void _show({required bool delayed}) {
    if (_portal.isShowing || (delayed && _hover != null)) return;
    _cancel();
    _scroll = Scrollable.maybeOf(context)?.position?..addListener(_hide);
    if (delayed) {
      _hover = Timer(const Duration(milliseconds: 220), _portal.show);
    } else {
      _portal.show();
    }
  }

  @override
  void dispose() {
    _cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final image = _image;
    if (image == null) return widget.fallback();
    return Image(
      image: ResizeImage(image, width: 120),
      fit: BoxFit.cover,
      errorBuilder: (_, _, _) => widget.fallback(),
      frameBuilder: (context, child, frame, _) {
        if (frame == null) return child;
        return OverlayPortal.overlayChildLayoutBuilder(
          controller: _portal,
          overlayLocation: OverlayChildLocation.rootOverlay,
          overlayChildBuilder: (context, info) {
            final anchor = MatrixUtils.transformRect(info.childPaintTransform, Offset.zero & info.childSize);
            return IgnorePointer(
              child: CustomSingleChildLayout(
                delegate: _CoverLayout(anchor),
                child: Image(
                  key: const ValueKey('resolve-cover-preview'),
                  image: ResizeImage(image, width: 640, height: 600, policy: ResizeImagePolicy.fit),
                  fit: BoxFit.contain,
                  excludeFromSemantics: true,
                  errorBuilder: (_, _, _) => const SizedBox.shrink(),
                  frameBuilder: (context, child, frame, _) => frame == null
                      ? const SizedBox.shrink()
                      : Container(
                          clipBehavior: Clip.antiAlias,
                          decoration: BoxDecoration(
                            color: AppPalette.of(context).cardBg,
                            borderRadius: BorderRadius.circular(12),
                            boxShadow: const [
                              BoxShadow(color: Color(0x44000000), blurRadius: 30, offset: Offset(0, 8)),
                            ],
                          ),
                          child: child,
                        ),
                ),
              ),
            );
          },
          child: TapRegion(
            onTapOutside: (_) => _hide(),
            child: MouseRegion(
              cursor: SystemMouseCursors.zoomIn,
              onHover: (_) => _show(delayed: true),
              onExit: (_) => _hide(),
              child: GestureDetector(onTap: () => _show(delayed: false), child: child),
            ),
          ),
        );
      },
    );
  }
}

class _CoverLayout extends SingleChildLayoutDelegate {
  const _CoverLayout(this.anchor);
  final Rect anchor;

  @override
  BoxConstraints getConstraintsForChild(BoxConstraints constraints) {
    final width = (constraints.maxWidth - 24).clamp(0.0, 320.0);
    final space = math.max(anchor.top, constraints.maxHeight - anchor.bottom);
    return BoxConstraints(minWidth: width, maxWidth: width, maxHeight: (space - 20).clamp(0.0, 300.0));
  }

  @override
  Offset getPositionForChild(Size size, Size childSize) {
    final left = (anchor.center.dx - childSize.width / 2).clamp(
      12.0,
      math.max(12.0, size.width - childSize.width - 12),
    );
    final above = anchor.top >= childSize.height + 20;
    return Offset(left.toDouble(), above ? anchor.top - childSize.height - 8 : anchor.bottom + 8);
  }

  @override
  bool shouldRelayout(_CoverLayout oldDelegate) => anchor != oldDelegate.anchor;
}
