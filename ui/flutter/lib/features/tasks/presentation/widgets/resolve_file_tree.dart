import 'dart:convert';
import 'dart:math' as math;

import 'package:flutter/widgets.dart';
import 'package:shadcn_flutter/shadcn_flutter.dart' hide Column, Expanded, Row, Stack;

import '../../../../api/model/resource.dart';
import '../../../../core/icons/gopeed_icons.dart';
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
  final Set<PendingFileKey> _selected = {};
  final Set<_FileTypeFilter> _activeTypeFilters = {};

  @override
  void initState() {
    super.initState();
    _rebuildTreeItems();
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
      final hasRoot = source.result!.res.name.trim().isNotEmpty || source.hasBatchOptions;
      _hasOptions |= source.hasBatchOptions;
      _optionWidth = math.max(_optionWidth, DownloadOptionPicker.inlineWidth(source.result!.res.options));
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
            size: configurable ? 0 : file.size,
            data: key,
          ),
        );
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final allSelected = _files.isNotEmpty && _selected.length == _files.length;
    final partial = _selected.isNotEmpty && !allSelected;
    return Column(
      children: [
        Expanded(
          child: FileTreeView<PendingFileKey>(
            items: _treeItems,
            directoryLabels: _labels,
            initialExpandedDepth: 2,
            keyPrefix: 'resolve-tree',
            iconWidgetBuilder: _sourceIcon,
            iconSize: _hasThumbnails ? 40 : 18,
            rowHeight: _hasOptions || _hasThumbnails
                ? math.max(44.0, AppDensity.of(context).rowHeight)
                : AppDensity.of(context).rowHeight,
            trailingHeader: _hasOptions
                ? Text(context.l10n.downloadSettings, maxLines: 1, overflow: TextOverflow.ellipsis)
                : null,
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
                onChanged: _files.isEmpty ? null : (_) => _setSelection(_files.keys, !allSelected),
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
          unknownSize: _selected.any((key) => _files[key]!.size <= 0 || _sourcesById[key.$1]!.hasFileOptions(key.$2)),
          activeTypeFilters: _activeTypeFilters,
          onSelectVideo: () => _toggleTypeFilter(_FileTypeFilter.video),
          onSelectAudio: () => _toggleTypeFilter(_FileTypeFilter.audio),
          onSelectImage: () => _toggleTypeFilter(_FileTypeFilter.image),
        ),
      ],
    );
  }

  Widget _optionPicker(BuildContext context, FileTreeNode<PendingFileKey> node) {
    final key = node.item?.data;
    final source = key == null ? _sourcesByRootKey[node.key] : _sourcesById[key.$1];
    if (source == null ||
        source.created ||
        (key == null ? !source.hasBatchOptions : key.$2 < 0 || !source.hasFileOptions(key.$2))) {
      return node.size > 0 ? Text(Util.fmtByte(node.size)) : const SizedBox.shrink();
    }
    if (key != null && !_selected.contains(key)) return const SizedBox.shrink();
    return DownloadOptionPicker(
      key: ValueKey('resolve-options-${node.key}'),
      source: source,
      index: key?.$2,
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
              _thumbnail(thumbnail, fallback),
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

  Widget _thumbnail(String url, Widget Function() fallback) {
    Widget onError(BuildContext context, Object error, StackTrace? stack) => fallback();
    if (url.startsWith('data:')) {
      final prefix = RegExp(r'^data:image/(png|jpeg|webp);base64,').firstMatch(url);
      if (prefix == null) return fallback();
      try {
        return Image.memory(
          base64.decoder.convert(url, prefix.end),
          fit: BoxFit.cover,
          cacheWidth: 120,
          errorBuilder: onError,
        );
      } on FormatException {
        return fallback();
      }
    }
    final uri = Uri.tryParse(url);
    if (uri != null && uri.isScheme('https') && uri.userInfo.isEmpty && uri.host.isNotEmpty) {
      return Image.network(url, fit: BoxFit.cover, cacheWidth: 120, errorBuilder: onError);
    }
    return fallback();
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

  void _toggleTypeFilter(_FileTypeFilter filter) {
    setState(() {
      if (!_activeTypeFilters.remove(filter)) _activeTypeFilters.add(filter);
      final extensions = {for (final active in _activeTypeFilters) ...active.extensions};
      _selected
        ..clear()
        ..addAll(
          _files.entries
              .where((entry) => extensions.contains(_extensionOf(entry.value.name)))
              .map((entry) => entry.key),
        );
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
    final sizeLabel = unknownSize ? context.l10n.unknownSize : Util.fmtByte(selectedSize);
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
        Baseline(
          baseline: baseline,
          baselineType: TextBaseline.alphabetic,
          child: Text(key: const ValueKey('resolve-tree-selected-size'), sizeLabel, style: statsStyle),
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
