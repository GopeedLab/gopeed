// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'resource.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

Resource _$ResourceFromJson(Map<String, dynamic> json) => Resource(
  name: json['name'] as String? ?? "",
  size: (json['size'] as num?)?.toInt() ?? 0,
  range: json['range'] as bool? ?? false,
  files: (json['files'] as List<dynamic>).map((e) => FileInfo.fromJson(e as Map<String, dynamic>)).toList(),
  hash: json['hash'] as String? ?? "",
  options: (json['options'] as List<dynamic>?)?.map((e) => Setting.fromJson(e as Map<String, dynamic>)).toList(),
  initialLevel: (json['initialLevel'] as num?)?.toInt(),
  lazyFiles: json['lazyFiles'] as Map<String, dynamic>?,
);

Map<String, dynamic> _$ResourceToJson(Resource instance) => <String, dynamic>{
  'name': instance.name,
  'size': instance.size,
  'range': instance.range,
  'files': instance.files.map((e) => e.toJson()).toList(),
  'hash': instance.hash,
  'initialLevel': ?instance.initialLevel,
  'lazyFiles': ?instance.lazyFiles,
  'options': ?instance.options?.map((e) => e.toJson()).toList(),
};

FileInfo _$FileInfoFromJson(Map<String, dynamic> json) => FileInfo(
  sizeEstimated: json['sizeEstimated'] as bool? ?? false,
  path: json['path'] as String? ?? "",
  name: json['name'] as String,
  size: (json['size'] as num?)?.toInt() ?? 0,
  req: json['req'] == null ? null : Request.fromJson(json['req'] as Map<String, dynamic>),
  options: (json['options'] as List<dynamic>?)?.map((e) => Setting.fromJson(e as Map<String, dynamic>)).toList(),
  thumbnail: json['thumbnail'] as String?,
);

Map<String, dynamic> _$FileInfoToJson(FileInfo instance) => <String, dynamic>{
  'sizeEstimated': instance.sizeEstimated,
  'path': instance.path,
  'name': instance.name,
  'size': instance.size,
  'req': ?instance.req?.toJson(),
  'options': ?instance.options?.map((e) => e.toJson()).toList(),
  'thumbnail': ?instance.thumbnail,
};
