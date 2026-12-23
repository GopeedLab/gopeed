// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'request.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Request _$RequestFromJson(Map<String, dynamic> json) => Request(
  rawUrl: json['rawUrl'] as String?,
  url: json['url'] as String,
  extra: json['extra'],
  labels: (json['labels'] as Map<String, dynamic>?)?.map(
    (k, e) => MapEntry(k, e as String),
  ),
  browser: json['browser'] == null
      ? null
      : RequestBrowser.fromJson(json['browser'] as Map<String, dynamic>),
  extension: json['extension'] == null
      ? null
      : RequestExtension.fromJson(json['extension'] as Map<String, dynamic>),
  proxy: json['proxy'] == null
      ? null
      : RequestProxy.fromJson(json['proxy'] as Map<String, dynamic>),
  skipVerifyCert: json['skipVerifyCert'] as bool? ?? false,
);

Map<String, dynamic> _$RequestToJson(Request instance) => <String, dynamic>{
  'rawUrl': ?instance.rawUrl,
  'url': instance.url,
  'extra': ?instance.extra,
  'labels': ?instance.labels,
  'browser': ?instance.browser?.toJson(),
  'extension': ?instance.extension?.toJson(),
  'proxy': ?instance.proxy?.toJson(),
  'skipVerifyCert': instance.skipVerifyCert,
};

RequestBrowser _$RequestBrowserFromJson(Map<String, dynamic> json) =>
    RequestBrowser(
      anchor: json['anchor'] == null
          ? null
          : AnchorRef.fromJson(json['anchor'] as Map<String, dynamic>),
    );

Map<String, dynamic> _$RequestBrowserToJson(RequestBrowser instance) =>
    <String, dynamic>{'anchor': ?instance.anchor?.toJson()};

RequestExtension _$RequestExtensionFromJson(Map<String, dynamic> json) =>
    RequestExtension(
      identity: json['identity'] as String?,
      fallback: json['fallback'] as bool?,
      options: json['options'] as Map<String, dynamic>?,
    );

Map<String, dynamic> _$RequestExtensionToJson(RequestExtension instance) =>
    <String, dynamic>{
      'identity': ?instance.identity,
      'fallback': ?instance.fallback,
      'options': ?instance.options,
    };

AnchorRef _$AnchorRefFromJson(Map<String, dynamic> json) =>
    AnchorRef(id: json['id'] as String);

Map<String, dynamic> _$AnchorRefToJson(AnchorRef instance) => <String, dynamic>{
  'id': instance.id,
};

ReqExtraHttp _$ReqExtraHttpFromJson(Map<String, dynamic> json) => ReqExtraHttp(
  method: json['method'] as String? ?? 'GET',
  header:
      (json['header'] as Map<String, dynamic>?)?.map(
        (k, e) => MapEntry(k, e as String),
      ) ??
      const {},
  body: json['body'] as String? ?? '',
);

Map<String, dynamic> _$ReqExtraHttpToJson(ReqExtraHttp instance) =>
    <String, dynamic>{
      'method': instance.method,
      'header': instance.header,
      'body': instance.body,
    };

ReqExtraBt _$ReqExtraBtFromJson(Map<String, dynamic> json) => ReqExtraBt(
  trackers:
      (json['trackers'] as List<dynamic>?)?.map((e) => e as String).toList() ??
      const [],
);

Map<String, dynamic> _$ReqExtraBtToJson(ReqExtraBt instance) =>
    <String, dynamic>{'trackers': instance.trackers};

ReqExtraFtp _$ReqExtraFtpFromJson(Map<String, dynamic> json) =>
    ReqExtraFtp(tls: json['tls'] as String? ?? 'none');

Map<String, dynamic> _$ReqExtraFtpToJson(ReqExtraFtp instance) =>
    <String, dynamic>{'tls': instance.tls};

RequestProxy _$RequestProxyFromJson(Map<String, dynamic> json) => RequestProxy(
  mode:
      $enumDecodeNullable(_$RequestProxyModeEnumMap, json['mode']) ??
      RequestProxyMode.follow,
  scheme: json['scheme'] as String? ?? 'http',
  host: json['host'] as String? ?? '',
  usr: json['usr'] as String? ?? '',
  pwd: json['pwd'] as String? ?? '',
);

Map<String, dynamic> _$RequestProxyToJson(RequestProxy instance) =>
    <String, dynamic>{
      'mode': _$RequestProxyModeEnumMap[instance.mode]!,
      'scheme': instance.scheme,
      'host': instance.host,
      'usr': instance.usr,
      'pwd': instance.pwd,
    };

const _$RequestProxyModeEnumMap = {
  RequestProxyMode.follow: 'follow',
  RequestProxyMode.none: 'none',
  RequestProxyMode.custom: 'custom',
};
