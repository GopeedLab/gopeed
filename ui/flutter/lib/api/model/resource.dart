import 'package:gopeed/api/model/extension.dart';
import 'package:gopeed/api/model/request.dart';
import 'package:json_annotation/json_annotation.dart';

part 'resource.g.dart';

@JsonSerializable(explicitToJson: true)
class Resource {
  String name;
  int size;
  bool range;
  List<FileInfo> files;
  String hash;
  int? initialLevel;
  Map<String, dynamic>? lazyFiles;
  List<Setting>? options;

  Resource({
    this.name = "",
    this.size = 0,
    this.range = false,
    required this.files,
    this.hash = "",
    this.options,
    this.initialLevel,
    this.lazyFiles,
  });

  factory Resource.fromJson(Map<String, dynamic> json) {
    final page = json['lazyFiles'] as Map<String, dynamic>?;
    if (page == null) return _$ResourceFromJson(json);
    if (json['files'] != null) throw const FormatException('Conflicting file lists');
    return _$ResourceFromJson({...json, 'files': <dynamic>[]});
  }

  Map<String, dynamic> toJson() {
    final data = _$ResourceToJson(this);
    if (lazyFiles != null) data.remove('files');
    return data;
  }
}

@JsonSerializable(explicitToJson: true)
class FileInfo {
  bool sizeEstimated;
  String path;
  String name;
  int size;
  Request? req;
  List<Setting>? options;
  String? thumbnail;

  FileInfo({
    this.sizeEstimated = false,
    this.path = "",
    required this.name,
    this.size = 0,
    this.req,
    this.options,
    this.thumbnail,
  });

  factory FileInfo.fromJson(Map<String, dynamic> json) => _$FileInfoFromJson(json);

  Map<String, dynamic> toJson() => _$FileInfoToJson(this);
}
