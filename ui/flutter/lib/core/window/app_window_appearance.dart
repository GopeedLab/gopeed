class AppWindowAppearance {
  const AppWindowAppearance({
    required this.themeMode,
    required this.themeColor,
    required this.locale,
    this.uiScalePercent = 100,
  });

  const AppWindowAppearance.defaults()
    : themeMode = 'system',
      themeColor = 'green',
      locale = '',
      uiScalePercent = 100;

  factory AppWindowAppearance.fromJson(Map<String, dynamic> json) {
    return AppWindowAppearance(
      themeMode: (json['themeMode'] ?? 'system').toString(),
      themeColor: (json['themeColor'] ?? 'green').toString(),
      locale: (json['locale'] ?? '').toString(),
      uiScalePercent: (json['uiScalePercent'] as num?)?.round() ?? 100,
    );
  }

  final String themeMode;
  final String themeColor;
  final String locale;

  /// Interface scale in percent, shared with the main window.
  final int uiScalePercent;

  Map<String, dynamic> toJson() => {
    'themeMode': themeMode,
    'themeColor': themeColor,
    'locale': locale,
    'uiScalePercent': uiScalePercent,
  };

  @override
  bool operator ==(Object other) {
    return other is AppWindowAppearance &&
        other.themeMode == themeMode &&
        other.themeColor == themeColor &&
        other.locale == locale &&
        other.uiScalePercent == uiScalePercent;
  }

  @override
  int get hashCode => Object.hash(themeMode, themeColor, locale, uiScalePercent);
}
