// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'downloader_config.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

DownloaderConfig _$DownloaderConfigFromJson(Map<String, dynamic> json) =>
    DownloaderConfig(
        downloadDir: json['downloadDir'] as String? ?? '',
        maxRunning: (json['maxRunning'] as num?)?.toInt() ?? 0,
        autoStartTasks: json['autoStartTasks'] as bool? ?? false,
        autoDeleteMissingFileTasks: json['autoDeleteMissingFileTasks'] as bool? ?? false,
        categories:
            (json['categories'] as List<dynamic>?)
                ?.map((e) => DownloadCategory.fromJson(e as Map<String, dynamic>))
                .toList() ??
            const [],
        httpHeaderRules:
            (json['httpHeaderRules'] as List<dynamic>?)
                ?.map((e) => HttpHeaderRule.fromJson(e as Map<String, dynamic>))
                .toList() ??
            const [],
        autoCategorize: json['autoCategorize'] as bool? ?? false,
      )
      ..protocolConfig = ProtocolConfig.fromJson(json['protocolConfig'] as Map<String, dynamic>?)
      ..extra = ExtraConfig.fromJson(json['extra'] as Map<String, dynamic>?)
      ..githubMirror = GithubMirrorConfig.fromJson(json['githubMirror'] as Map<String, dynamic>?)
      ..proxy = ProxyConfig.fromJson(json['proxy'] as Map<String, dynamic>)
      ..webhook = WebhookConfig.fromJson(json['webhook'] as Map<String, dynamic>?)
      ..script = ScriptConfig.fromJson(json['script'] as Map<String, dynamic>?)
      ..autoTorrent = AutoTorrentConfig.fromJson(json['autoTorrent'] as Map<String, dynamic>?)
      ..archive = ArchiveConfig.fromJson(json['archive'] as Map<String, dynamic>?)
      ..api = ApiServerConfig.fromJson(json['api'] as Map<String, dynamic>?);

Map<String, dynamic> _$DownloaderConfigToJson(DownloaderConfig instance) => <String, dynamic>{
  'downloadDir': instance.downloadDir,
  'maxRunning': instance.maxRunning,
  'protocolConfig': instance.protocolConfig.toJson(),
  'extra': instance.extra.toJson(),
  'githubMirror': instance.githubMirror.toJson(),
  'proxy': instance.proxy.toJson(),
  'webhook': instance.webhook.toJson(),
  'script': instance.script.toJson(),
  'autoTorrent': instance.autoTorrent.toJson(),
  'archive': instance.archive.toJson(),
  'api': instance.api.toJson(),
  'autoStartTasks': instance.autoStartTasks,
  'autoDeleteMissingFileTasks': instance.autoDeleteMissingFileTasks,
  'categories': instance.categories.map((e) => e.toJson()).toList(),
  'httpHeaderRules': instance.httpHeaderRules.map((e) => e.toJson()).toList(),
  'autoCategorize': instance.autoCategorize,
};

HttpHeaderRule _$HttpHeaderRuleFromJson(Map<String, dynamic> json) => HttpHeaderRule(
  pattern: json['pattern'] as String? ?? '',
  headers: (json['headers'] as Map<String, dynamic>?)?.map((k, e) => MapEntry(k, e as String)) ?? const {},
);

Map<String, dynamic> _$HttpHeaderRuleToJson(HttpHeaderRule instance) => <String, dynamic>{
  'pattern': instance.pattern,
  'headers': instance.headers,
};

ApiServerConfig _$ApiServerConfigFromJson(Map<String, dynamic> json) => ApiServerConfig(
  enable: json['enable'] as bool? ?? false,
  mcpEnable: json['mcpEnable'] as bool? ?? false,
  network: json['network'] as String? ?? 'tcp',
  address: json['address'] as String? ?? '127.0.0.1:9999',
  token: json['token'] as String? ?? '',
);

Map<String, dynamic> _$ApiServerConfigToJson(ApiServerConfig instance) => <String, dynamic>{
  'enable': instance.enable,
  'mcpEnable': instance.mcpEnable,
  'network': instance.network,
  'address': instance.address,
  'token': instance.token,
};

ProtocolConfig _$ProtocolConfigFromJson(Map<String, dynamic> json) => ProtocolConfig()
  ..http = HttpConfig.fromJson(json['http'] as Map<String, dynamic>)
  ..bt = BtConfig.fromJson(json['bt'] as Map<String, dynamic>)
  ..ed2k = Ed2kConfig.fromJson(json['ed2k'] as Map<String, dynamic>)
  ..hls = HlsConfig.fromJson(json['hls'] as Map<String, dynamic>)
  ..ftp = _ftpConfigFromJson(json['ftp'] as Map<String, dynamic>?);

Map<String, dynamic> _$ProtocolConfigToJson(ProtocolConfig instance) => <String, dynamic>{
  'http': instance.http.toJson(),
  'bt': instance.bt.toJson(),
  'ed2k': instance.ed2k.toJson(),
  'hls': instance.hls.toJson(),
  'ftp': instance.ftp.toJson(),
};

HlsConfig _$HlsConfigFromJson(Map<String, dynamic> json) => HlsConfig(
  segmentConnections: (json['segmentConnections'] as num?)?.toInt() ?? 0,
  maxRetries: (json['maxRetries'] as num?)?.toInt() ?? 0,
  timeoutSeconds: (json['timeoutSeconds'] as num?)?.toInt() ?? 0,
  prefetchContentLength: json['prefetchContentLength'] as bool? ?? false,
);

Map<String, dynamic> _$HlsConfigToJson(HlsConfig instance) => <String, dynamic>{
  'segmentConnections': instance.segmentConnections,
  'maxRetries': instance.maxRetries,
  'timeoutSeconds': instance.timeoutSeconds,
  'prefetchContentLength': instance.prefetchContentLength,
};

FtpConfig _$FtpConfigFromJson(Map<String, dynamic> json) =>
    FtpConfig(connections: (json['connections'] as num?)?.toInt() ?? 0);

Map<String, dynamic> _$FtpConfigToJson(FtpConfig instance) => <String, dynamic>{'connections': instance.connections};

HttpConfig _$HttpConfigFromJson(Map<String, dynamic> json) => HttpConfig(
  userAgent: json['userAgent'] as String? ?? '',
  connections: (json['connections'] as num?)?.toInt() ?? 0,
  useServerCtime: json['useServerCtime'] as bool? ?? false,
  maxRetries: (json['maxRetries'] as num?)?.toInt() ?? HttpConfig.defaultMaxRetries,
);

Map<String, dynamic> _$HttpConfigToJson(HttpConfig instance) => <String, dynamic>{
  'userAgent': instance.userAgent,
  'connections': instance.connections,
  'useServerCtime': instance.useServerCtime,
  'maxRetries': instance.maxRetries,
};

TrackerSubscriptionStatus _$TrackerSubscriptionStatusFromJson(Map<String, dynamic> json) => TrackerSubscriptionStatus(
  success: json['success'] as bool,
  trackerCount: (json['trackerCount'] as num).toInt(),
  lastFetchTime: DateTime.parse(json['lastFetchTime'] as String),
);

Map<String, dynamic> _$TrackerSubscriptionStatusToJson(TrackerSubscriptionStatus instance) => <String, dynamic>{
  'success': instance.success,
  'trackerCount': instance.trackerCount,
  'lastFetchTime': instance.lastFetchTime.toIso8601String(),
};

BtState _$BtStateFromJson(Map<String, dynamic> json) => BtState(
  trackerSources:
      (json['trackerSources'] as Map<String, dynamic>?)?.map(
        (k, e) => MapEntry(k, (e as List<dynamic>).map((e) => e as String).toList()),
      ) ??
      const {},
  trackerSubscriptionStatuses:
      (json['trackerSubscriptionStatuses'] as Map<String, dynamic>?)?.map(
        (k, e) => MapEntry(k, TrackerSubscriptionStatus.fromJson(e as Map<String, dynamic>)),
      ) ??
      const {},
  lastTrackerUpdateTime: _trackerUpdateTimeFromJson(json['lastTrackerUpdateTime'] as String?),
);

Map<String, dynamic> _$BtStateToJson(BtState instance) => <String, dynamic>{
  'trackerSources': instance.trackerSources,
  'trackerSubscriptionStatuses': instance.trackerSubscriptionStatuses.map((k, e) => MapEntry(k, e.toJson())),
  'lastTrackerUpdateTime': ?instance.lastTrackerUpdateTime?.toIso8601String(),
};

BtConfig _$BtConfigFromJson(Map<String, dynamic> json) => BtConfig(
  trackerSubscribeUrls: (json['trackerSubscribeUrls'] as List<dynamic>?)?.map((e) => e as String).toList() ?? const [],
  autoUpdateTrackers: json['autoUpdateTrackers'] as bool? ?? true,
  customTrackers: (json['customTrackers'] as List<dynamic>?)?.map((e) => e as String).toList() ?? const [],
  listenPort: (json['listenPort'] as num?)?.toInt() ?? 0,
  seedKeep: json['seedKeep'] as bool? ?? false,
  seedRatio: (json['seedRatio'] as num?)?.toDouble() ?? 0,
  seedTime: (json['seedTime'] as num?)?.toInt() ?? 0,
  disableDht: json['disableDht'] as bool? ?? false,
  disablePex: json['disablePex'] as bool? ?? false,
)..state = BtState.fromJson(json['state'] as Map<String, dynamic>?);

Map<String, dynamic> _$BtConfigToJson(BtConfig instance) => <String, dynamic>{
  'state': instance.state.toJson(),
  'trackerSubscribeUrls': instance.trackerSubscribeUrls,
  'autoUpdateTrackers': instance.autoUpdateTrackers,
  'customTrackers': instance.customTrackers,
  'listenPort': instance.listenPort,
  'seedKeep': instance.seedKeep,
  'seedRatio': instance.seedRatio,
  'seedTime': instance.seedTime,
  'disableDht': instance.disableDht,
  'disablePex': instance.disablePex,
};

Ed2kConfig _$Ed2kConfigFromJson(Map<String, dynamic> json) => Ed2kConfig(
  listenPort: (json['listenPort'] as num?)?.toInt() ?? 0,
  udpPort: (json['udpPort'] as num?)?.toInt() ?? 0,
  serverAddr: json['serverAddr'] as String? ?? '',
  serverMet: json['serverMet'] as String? ?? '',
  nodesDat: json['nodesDat'] as String? ?? '',
);

Map<String, dynamic> _$Ed2kConfigToJson(Ed2kConfig instance) => <String, dynamic>{
  'listenPort': instance.listenPort,
  'udpPort': instance.udpPort,
  'serverAddr': instance.serverAddr,
  'serverMet': instance.serverMet,
  'nodesDat': instance.nodesDat,
};

ExtraConfig _$ExtraConfigFromJson(Map<String, dynamic> json) => ExtraConfig(
  themeMode: json['themeMode'] as String? ?? '',
  themeColor: json['themeColor'] as String? ?? 'green',
  uiScalePercent: json['uiScalePercent'] as int? ?? 100,
  locale: json['locale'] as String? ?? '',
  lastDeleteTaskKeep: json['lastDeleteTaskKeep'] as bool? ?? true,
  defaultDirectDownload: json['defaultDirectDownload'] as bool? ?? false,
  defaultBtClient: json['defaultBtClient'] as bool? ?? true,
  notifyWhenNewVersion: json['notifyWhenNewVersion'] as bool? ?? true,
  desktopNotification: json['desktopNotification'] as bool? ?? true,
  showDownloadProgressWindow: json['showDownloadProgressWindow'] as bool? ?? true,
  hideMenuBarIcon: json['hideMenuBarIcon'] as bool? ?? false,
  backgroundLocationKeepAlive: json['backgroundLocationKeepAlive'] as bool? ?? false,
  backgroundContinuedProcessing: json['backgroundContinuedProcessing'] as bool? ?? false,
  windowState: json['windowState'] == null
      ? null
      : WindowStateConfig.fromJson(json['windowState'] as Map<String, dynamic>?),
  bookmarks: (json['bookmarks'] as Map<String, dynamic>?)?.map((k, e) => MapEntry(k, e as String)) ?? const {},
  createHistory: (json['createHistory'] as List<dynamic>?)?.map((e) => e as String).toList() ?? const [],
  recentDownloadDirectories:
      (json['recentDownloadDirectories'] as List<dynamic>?)?.map((e) => e as String).toList() ?? const [],
  runAsMenubarApp: json['runAsMenubarApp'] as bool? ?? false,
  startupWindowMode: $enumDecodeNullable(
    _$StartupWindowModeEnumMap,
    json['startupWindowMode'],
    unknownValue: StartupWindowMode.normal,
  ),
  analyticsEnabled: json['analyticsEnabled'] as bool? ?? true,
  deviceId: json['deviceId'] as String? ?? '',
);

Map<String, dynamic> _$ExtraConfigToJson(ExtraConfig instance) => <String, dynamic>{
  'themeMode': instance.themeMode,
  'themeColor': instance.themeColor,
  'uiScalePercent': instance.uiScalePercent,
  'locale': instance.locale,
  'lastDeleteTaskKeep': instance.lastDeleteTaskKeep,
  'defaultDirectDownload': instance.defaultDirectDownload,
  'defaultBtClient': instance.defaultBtClient,
  'notifyWhenNewVersion': instance.notifyWhenNewVersion,
  'desktopNotification': instance.desktopNotification,
  'showDownloadProgressWindow': instance.showDownloadProgressWindow,
  'hideMenuBarIcon': instance.hideMenuBarIcon,
  'backgroundLocationKeepAlive': instance.backgroundLocationKeepAlive,
  'backgroundContinuedProcessing': instance.backgroundContinuedProcessing,
  'windowState': instance.windowState.toJson(),
  'bookmarks': instance.bookmarks,
  'createHistory': instance.createHistory,
  'recentDownloadDirectories': instance.recentDownloadDirectories,
  'runAsMenubarApp': instance.runAsMenubarApp,
  'startupWindowMode': ?_$StartupWindowModeEnumMap[instance.startupWindowMode],
  'analyticsEnabled': instance.analyticsEnabled,
  'deviceId': instance.deviceId,
};

const _$StartupWindowModeEnumMap = {
  StartupWindowMode.normal: 'normal',
  StartupWindowMode.minimized: 'minimized',
  StartupWindowMode.tray: 'tray',
};

WindowStateConfig _$WindowStateConfigFromJson(Map<String, dynamic> json) => WindowStateConfig(
  isMaximized: json['isMaximized'] as bool? ?? false,
  width: (json['width'] as num?)?.toDouble(),
  height: (json['height'] as num?)?.toDouble(),
);

Map<String, dynamic> _$WindowStateConfigToJson(WindowStateConfig instance) => <String, dynamic>{
  'isMaximized': instance.isMaximized,
  'width': ?instance.width,
  'height': ?instance.height,
};

DownloadCategory _$DownloadCategoryFromJson(Map<String, dynamic> json) => DownloadCategory(
  name: json['name'] as String,
  path: json['path'] as String,
  isBuiltIn: json['isBuiltIn'] as bool? ?? false,
  nameKey: json['nameKey'] as String?,
  isDeleted: json['isDeleted'] as bool? ?? false,
  extensions: (json['extensions'] as List<dynamic>?)?.map((e) => e as String).toList() ?? const [],
);

Map<String, dynamic> _$DownloadCategoryToJson(DownloadCategory instance) => <String, dynamic>{
  'name': instance.name,
  'path': instance.path,
  'isBuiltIn': instance.isBuiltIn,
  'nameKey': ?instance.nameKey,
  'isDeleted': instance.isDeleted,
  'extensions': instance.extensions,
};

WebhookConfig _$WebhookConfigFromJson(Map<String, dynamic> json) => WebhookConfig(
  enable: json['enable'] as bool? ?? false,
  urls: (json['urls'] as List<dynamic>?)?.map((e) => e as String).toList() ?? const [],
);

Map<String, dynamic> _$WebhookConfigToJson(WebhookConfig instance) => <String, dynamic>{
  'enable': instance.enable,
  'urls': instance.urls,
};

ScriptConfig _$ScriptConfigFromJson(Map<String, dynamic> json) => ScriptConfig(
  enable: json['enable'] as bool? ?? false,
  paths: (json['paths'] as List<dynamic>?)?.map((e) => e as String).toList() ?? const [],
);

Map<String, dynamic> _$ScriptConfigToJson(ScriptConfig instance) => <String, dynamic>{
  'enable': instance.enable,
  'paths': instance.paths,
};

ProxyConfig _$ProxyConfigFromJson(Map<String, dynamic> json) => ProxyConfig(
  enable: json['enable'] as bool? ?? false,
  system: json['system'] as bool? ?? false,
  scheme: json['scheme'] as String? ?? '',
  host: json['host'] as String? ?? '',
  usr: json['usr'] as String? ?? '',
  pwd: json['pwd'] as String? ?? '',
);

Map<String, dynamic> _$ProxyConfigToJson(ProxyConfig instance) => <String, dynamic>{
  'enable': instance.enable,
  'system': instance.system,
  'scheme': instance.scheme,
  'host': instance.host,
  'usr': instance.usr,
  'pwd': instance.pwd,
};

GithubMirror _$GithubMirrorFromJson(Map<String, dynamic> json) => GithubMirror(
  type: $enumDecode(_$GithubMirrorTypeEnumMap, json['type']),
  url: json['url'] as String,
  isBuiltIn: json['isBuiltIn'] as bool? ?? false,
  isDeleted: json['isDeleted'] as bool? ?? false,
);

Map<String, dynamic> _$GithubMirrorToJson(GithubMirror instance) => <String, dynamic>{
  'type': _$GithubMirrorTypeEnumMap[instance.type]!,
  'url': instance.url,
  'isBuiltIn': instance.isBuiltIn,
  'isDeleted': instance.isDeleted,
};

const _$GithubMirrorTypeEnumMap = {GithubMirrorType.jsdelivr: 'jsdelivr', GithubMirrorType.ghProxy: 'ghProxy'};

GithubMirrorConfig _$GithubMirrorConfigFromJson(Map<String, dynamic> json) => GithubMirrorConfig(
  enabled: json['enabled'] as bool? ?? true,
  mirrors:
      (json['mirrors'] as List<dynamic>?)?.map((e) => GithubMirror.fromJson(e as Map<String, dynamic>)).toList() ??
      const [],
);

Map<String, dynamic> _$GithubMirrorConfigToJson(GithubMirrorConfig instance) => <String, dynamic>{
  'enabled': instance.enabled,
  'mirrors': instance.mirrors.map((e) => e.toJson()).toList(),
};

AutoTorrentConfig _$AutoTorrentConfigFromJson(Map<String, dynamic> json) => AutoTorrentConfig(
  enable: json['enable'] as bool? ?? false,
  deleteAfterDownload: json['deleteAfterDownload'] as bool? ?? false,
);

Map<String, dynamic> _$AutoTorrentConfigToJson(AutoTorrentConfig instance) => <String, dynamic>{
  'enable': instance.enable,
  'deleteAfterDownload': instance.deleteAfterDownload,
};

ArchiveConfig _$ArchiveConfigFromJson(Map<String, dynamic> json) => ArchiveConfig(
  autoExtract: json['autoExtract'] as bool? ?? true,
  deleteAfterExtract: json['deleteAfterExtract'] as bool? ?? true,
);

Map<String, dynamic> _$ArchiveConfigToJson(ArchiveConfig instance) => <String, dynamic>{
  'autoExtract': instance.autoExtract,
  'deleteAfterExtract': instance.deleteAfterExtract,
};
