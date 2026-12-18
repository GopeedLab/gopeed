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
  List<Setting>? options;

  Resource({this.name = "", this.size = 0, this.range = false, required this.files, this.hash = "", this.options});

  factory Resource.fromJson(Map<String, dynamic> json) => _$ResourceFromJson(json);

  Map<String, dynamic> toJson() => _$ResourceToJson(this);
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
