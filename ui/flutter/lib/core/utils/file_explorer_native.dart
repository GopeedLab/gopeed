import 'dart:io';

import 'package:open_dir/open_dir.dart';
import 'package:open_filex/open_filex.dart';
import 'package:path/path.dart' as path;

import '../../util/util.dart';

Future<bool> open(String filePath) async {
  try {
    if (!await FileSystemEntity.isFile(filePath) && !await FileSystemEntity.isDirectory(filePath)) {
      return false;
    }
    if (Util.isFlatpak()) return await _openWithPortal(filePath);
    final result = await OpenFilex.open(filePath);
    return result.type == ResultType.done;
  } catch (_) {
    return false;
  }
}

Future<bool> reveal(String filePath) async {
  try {
    if (!(Platform.isWindows || Platform.isMacOS || Platform.isLinux)) {
      return false;
    }

    if (await FileSystemEntity.isDirectory(filePath)) return await _openDirectory(filePath);

    final parentPath = path.dirname(filePath);
    if (!await FileSystemEntity.isDirectory(parentPath)) return false;
    return await _openDirectory(
      parentPath,
      highlightedFileName: await FileSystemEntity.isFile(filePath) ? path.basename(filePath) : null,
    );
  } catch (_) {
    return false;
  }
}

Future<bool> _openDirectory(String directory, {String? highlightedFileName}) async {
  // Flatpak's xdg-open forwards the directory to the OpenURI portal.
  if (Util.isFlatpak()) return _openWithPortal(directory);
  return await OpenDir().openNativeDir(path: directory, highlightedFileName: highlightedFileName) ?? false;
}

Future<bool> _openWithPortal(String localPath) async {
  final result = await Process.run('xdg-open', [path.absolute(localPath)]);
  return result.exitCode == 0;
}

Future<bool> openOrReveal(String filePath) async {
  if (Platform.isWindows || Platform.isMacOS || Platform.isLinux) {
    return reveal(filePath);
  }
  return open(filePath);
}
