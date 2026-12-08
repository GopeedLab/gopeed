import 'dart:io';

import 'package:flutter/widgets.dart';
import 'package:flutter_svg/flutter_svg.dart';

Widget buildExtensionFileIcon(String location, {required bool isSvg, required double size, required Widget fallback}) {
  final file = File(location);
  if (isSvg) {
    return SvgPicture.file(file, width: size, height: size, fit: BoxFit.cover, errorBuilder: (_, _, _) => fallback);
  }
  return Image.file(file, width: size, height: size, fit: BoxFit.cover, errorBuilder: (_, _, _) => fallback);
}
