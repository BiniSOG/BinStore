/// Build-time configuration. Override with:
///   flutter run --dart-define=API_URL=https://api.binstore.et
class AppConfig {
  /// Gateway base URL. 10.0.2.2 is the host machine from the Android emulator.
  static const apiUrl = String.fromEnvironment('API_URL', defaultValue: 'http://10.0.2.2:8080');

  static String get apiBase => '$apiUrl/api/v1';

  static String get wsUrl => '${apiUrl.replaceFirst(RegExp(r'^http'), 'ws')}/api/v1/ws';
}
