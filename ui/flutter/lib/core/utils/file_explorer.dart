import 'file_explorer_stub.dart' if (dart.library.io) 'file_explorer_native.dart' as implementation;

abstract final class FileExplorer {
  static Future<bool> open(String filePath) => implementation.open(filePath);

  static Future<bool> reveal(String filePath) => implementation.reveal(filePath);

  /// Opens [filePath] where the platform can: desktop reveals the file in its
  /// file manager, mobile hands it to the registered viewer because there is no
  /// folder to show.
  static Future<bool> openOrReveal(String filePath) => implementation.openOrReveal(filePath);
}
