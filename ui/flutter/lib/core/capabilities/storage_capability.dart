import 'capability_rpc.dart';

abstract final class StorageMethods {
  static const getLastDeleteTaskKeep = RpcMethod<RpcUnit, bool>('storage.lastDeleteTaskKeep.get');
  static const saveLastDeleteTaskKeep = RpcMethod<bool, RpcUnit>('storage.lastDeleteTaskKeep.save');
  static const getCreateHistory = RpcMethod<RpcUnit, List<String>>('storage.createHistory.get');
  static const saveCreateHistory = RpcMethod<List<String>, RpcUnit>('storage.createHistory.save');
  static const removeCreateHistory = RpcMethod<String, RpcUnit>('storage.createHistory.remove');
  static const clearCreateHistory = RpcMethod<RpcUnit, RpcUnit>('storage.createHistory.clear');
  static const getRecentDownloadDirectories = RpcMethod<RpcUnit, List<String>>('storage.recentDownloadDirectories.get');
  static const saveRecentDownloadDirectory = RpcMethod<String, RpcUnit>('storage.recentDownloadDirectories.save');
}

class AppStorageService {
  const AppStorageService(this._invoker);

  final CapabilityInvoker _invoker;

  Future<bool> getLastDeleteTaskKeep() => _invoker.invoke(StorageMethods.getLastDeleteTaskKeep, const RpcUnit());

  Future<void> saveLastDeleteTaskKeep(bool keepFiles) async {
    await _invoker.invoke(StorageMethods.saveLastDeleteTaskKeep, keepFiles);
  }

  Future<List<String>> getCreateHistory() => _invoker.invoke(StorageMethods.getCreateHistory, const RpcUnit());

  Future<void> saveCreateHistory(List<String> urls) async {
    if (urls.isEmpty) return;
    await _invoker.invoke(StorageMethods.saveCreateHistory, urls);
  }

  Future<void> removeCreateHistory(String url) async {
    await _invoker.invoke(StorageMethods.removeCreateHistory, url);
  }

  Future<void> clearCreateHistory() async {
    await _invoker.invoke(StorageMethods.clearCreateHistory, const RpcUnit());
  }

  Future<List<String>> getRecentDownloadDirectories() =>
      _invoker.invoke(StorageMethods.getRecentDownloadDirectories, const RpcUnit());

  /// Records [directory] as the most recently used download directory. Empty
  /// values are ignored.
  Future<void> saveRecentDownloadDirectory(String directory) async {
    final value = directory.trim();
    if (value.isEmpty) return;
    await _invoker.invoke(StorageMethods.saveRecentDownloadDirectory, value);
  }
}
