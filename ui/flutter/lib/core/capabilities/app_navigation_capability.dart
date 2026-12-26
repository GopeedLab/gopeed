import 'capability_rpc.dart';

abstract final class NavigationMethods {
  static const panelEvent = RpcMethod<Map<String, dynamic>, bool>('navigation.createPanel.event');
  static const showDownloadingTasks = RpcMethod<RpcUnit, RpcUnit>('navigation.tasks.downloading');
  static const openDownloadProgress = RpcMethod<String, bool>('navigation.downloadProgress.open');
}

class AppNavigationService {
  const AppNavigationService(this._invoker);

  final CapabilityInvoker _invoker;

  Future<bool> sendPanelEvent(String requestId, String event, {Object? data}) => _invoker.invoke(
    NavigationMethods.panelEvent,
    {'requestId': requestId, 'event': event, 'data': ?data},
  );

  Future<void> showDownloadingTasks() async {
    await _invoker.invoke(NavigationMethods.showDownloadingTasks, const RpcUnit());
  }

  Future<bool> openDownloadProgress(String taskId) =>
      _invoker.invoke(NavigationMethods.openDownloadProgress, taskId);
}
