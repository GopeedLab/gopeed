import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:crypto/crypto.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:path_provider/path_provider.dart';
import 'package:path/path.dart' as path;

import '../core/utils/byte_size_formatter.dart';

class Util {
  static String? _storageDir;

  static String cleanPath(String path) {
    path = path.replaceAll(RegExp(r'\\'), "/");
    if (path.startsWith(".")) {
      path = path.substring(1);
    }
    if (path.startsWith("/")) {
      path = path.substring(1);
    }
    return path;
  }

  static String safeDir(String path) {
    if (path == "." || path == "./" || path == ".\\") {
      return "";
    }
    return path;
  }

  static String safePathJoin(List<String> paths) {
    return paths.where((e) => e.isNotEmpty).map((e) => safeDir(e)).join("/").replaceAll(RegExp(r'//'), "/");
  }

  static String fmtByte(int byte) => ByteSizeFormatter.format(byte);

  static Future<void> initStorageDir() async {
    var storageDir = "";
    if (Util.isWindows()) {
      storageDir = path.join(File(Platform.resolvedExecutable).parent.path, "storage");
    } else if (!Util.isWeb()) {
      if (Util.isLinux()) {
        storageDir = File(Platform.resolvedExecutable).parent.path;
        // check has write permission, if not, fallback to application support dir
        try {
          final testFile = File(path.join(storageDir, ".test"));
          await testFile.writeAsString("test");
          await testFile.delete();
        } catch (e) {
          storageDir = (await getApplicationSupportDirectory()).path;
        }
      } else {
        storageDir = (await getApplicationSupportDirectory()).path;
      }
    }
    _storageDir = storageDir;
  }

  static String getStorageDir() {
    return _storageDir!;
  }

  static bool isAndroid() {
    return !kIsWeb && Platform.isAndroid;
  }

  static bool isIOS() {
    return !kIsWeb && Platform.isIOS;
  }

  static bool isMobile() {
    return !kIsWeb && (Platform.isAndroid || Platform.isIOS);
  }

  static bool isDesktop() {
    if (kIsWeb) {
      return false;
    }
    return Platform.isWindows || Platform.isLinux || Platform.isMacOS;
  }

  static bool isWindows() {
    return !kIsWeb && Platform.isWindows;
  }

  static bool isFlatpak() => isLinux() && Platform.environment.containsKey('FLATPAK_ID');

  static bool isMacos() {
    return !kIsWeb && Platform.isMacOS;
  }

  static bool isLinux() {
    return !kIsWeb && Platform.isLinux;
  }

  static bool isWeb() {
    return kIsWeb;
  }

  static bool supportUnixSocket() {
    if (kIsWeb) {
      return false;
    }
    return Platform.isLinux || Platform.isMacOS || Platform.isAndroid;
  }

  static List<String> textToLines(String text) {
    if (text.isEmpty) {
      return [];
    }
    const ls = LineSplitter();
    return ls.convert(text).where((line) => line.isNotEmpty).toList();
  }

  // if one future complete, return the result, only all future error, return the last error
  static Future<T> anyOk<T>(Iterable<Future<T>> futures) {
    final completer = Completer<T>();
    Object lastError;
    var count = futures.length;
    for (var future in futures) {
      future
          .then((value) {
            if (!completer.isCompleted) {
              completer.complete(value);
            }
          })
          .catchError((e) {
            lastError = e;
            count--;
            if (count == 0) {
              completer.completeError(lastError);
            }
          });
    }
    return completer.future;
  }

  static void Function() debounce(Function() fn, int ms) {
    Timer? timer;
    return () {
      timer?.cancel();
      timer = Timer(Duration(milliseconds: ms), fn);
    };
  }

  static Future<String> homePathJoin(String fileName) async {
    if (Util.isWindows()) {
      final execPath = Platform.resolvedExecutable;
      final execDir = path.dirname(execPath);
      return path.join(execDir, fileName);
    }

    final dir = await getApplicationSupportDirectory();
    return path.join(dir.path, fileName);
  }

  static Future<void> installAsset(String assetPath, String targetPath, {bool executable = false}) async {
    Future<List<int>> getAssetData() async {
      final asset = await rootBundle.load(assetPath);
      return asset.buffer.asUint8List(asset.offsetInBytes, asset.lengthInBytes);
    }

    final target = File(targetPath);
    final assetData = await getAssetData();
    if (await target.exists() && _md5(assetData) == await _md5File(target)) return;

    // Stage on the same filesystem so a failed replacement leaves the existing
    // executable usable (including when Windows has a running host locked).
    final stage = await Directory(path.join(target.parent.path, '.gopeed-install-')).createTemp();
    try {
      final staged = File(path.join(stage.path, path.basename(targetPath)));
      await staged.writeAsBytes(assetData, flush: true);
      if (executable && !Platform.isWindows) {
        final result = await Process.run('chmod', ['+x', staged.path]);
        if (result.exitCode != 0) throw FileSystemException(result.stderr.toString(), staged.path);
      }
      await staged.rename(targetPath);
    } finally {
      await stage.delete(recursive: true);
    }
  }

  static String _md5(List<int> data) {
    return md5.convert(data).toString();
  }

  static Future<String> _md5File(File file) async {
    return file.openRead().transform(md5).first.toString();
  }
}
