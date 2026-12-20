import 'dart:async';

import 'package:flutter_local_notifications/flutter_local_notifications.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:xdg_desktop_portal/xdg_desktop_portal.dart';

import '../../util/log_util.dart';
import '../../util/updater.dart';
import '../../util/util.dart';

bool usesFlatpakNotifications({required bool isLinux, required UpdateChannel? channel}) =>
    isLinux && channel == UpdateChannel.linuxFlathub;

final flatpakNotificationsProvider = Provider<FlatpakNotifications?>((ref) {
  if (!usesFlatpakNotifications(isLinux: Util.isLinux(), channel: updateChannel)) return null;
  final notifications = FlatpakNotifications(XdgDesktopPortalClient.new);
  ref.onDispose(() => unawaited(notifications.close()));
  return notifications;
});

/// The portal returns an ID and action, without the plugin's path payload.
/// Keep paths local and bound the cache since dismissals aren't signalled.
class FlatpakNotifications {
  FlatpakNotifications(this._createClient);

  final XdgDesktopPortalClient Function() _createClient;
  XdgDesktopPortalClient? _client;
  final _pending =
      <String, ({String payload, Set<String> actions, Future<void> Function(NotificationResponse) onResponse})>{};
  StreamSubscription<XdgNotificationActionInvokedEvent>? _subscription;
  final _session = DateTime.now().microsecondsSinceEpoch;
  int _nextId = 0;

  Future<void> show({
    required String title,
    required String body,
    required String payload,
    required List<LinuxNotificationAction> actions,
    required Future<void> Function(NotificationResponse) onResponse,
  }) async {
    final portal = (_client ??= _createClient()).notification;
    _subscription ??= portal.actionInvoked.listen(
      (event) async {
        final pending = _pending[event.id];
        if (pending == null || !pending.actions.contains(event.action)) return;
        _pending.remove(event.id);
        try {
          await pending.onResponse(
            NotificationResponse(
              notificationResponseType: event.action == 'default'
                  ? NotificationResponseType.selectedNotification
                  : NotificationResponseType.selectedNotificationAction,
              actionId: event.action,
              payload: pending.payload,
            ),
          );
        } catch (error, stackTrace) {
          logger.w('handle portal notification action failed', error, stackTrace);
        }
      },
      onError: (Object error, StackTrace stackTrace) {
        logger.w('listen for portal notification actions failed', error, stackTrace);
      },
    );

    final id = 'gopeed-$_session-${_nextId++}';
    _pending[id] = (payload: payload, actions: {'default', for (final a in actions) a.key}, onResponse: onResponse);
    if (_pending.length > 256) _pending.remove(_pending.keys.first);
    try {
      await portal.addNotification(
        id,
        title: title,
        body: body,
        defaultAction: 'default',
        buttons: [for (final a in actions) XdgNotificationButton(label: a.label, action: a.key)],
      );
    } catch (_) {
      _pending.remove(id);
      rethrow;
    }
  }

  Future<void> close() async {
    _pending.clear();
    try {
      await _subscription?.cancel();
    } finally {
      await _client?.close();
    }
  }
}
