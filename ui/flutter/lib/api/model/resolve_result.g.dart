// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'resolve_result.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

ResolveResult _$ResolveResultFromJson(Map<String, dynamic> json) =>
    ResolveResult(
      id: json['id'] as String? ?? "",
      res: Resource.fromJson(json['res'] as Map<String, dynamic>),
      previewId: json['previewId'] as String?,
      extensionIdentity: json['extensionIdentity'] as String?,
      extensionTitle: json['extensionTitle'] as String?,
      suggestedDownloadDir: json['suggestedDownloadDir'] as String? ?? "",
    );

Map<String, dynamic> _$ResolveResultToJson(ResolveResult instance) =>
    <String, dynamic>{
      'id': instance.id,
      'res': instance.res.toJson(),
      'previewId': ?instance.previewId,
      'extensionIdentity': ?instance.extensionIdentity,
      'extensionTitle': ?instance.extensionTitle,
      'suggestedDownloadDir': instance.suggestedDownloadDir,
    };
