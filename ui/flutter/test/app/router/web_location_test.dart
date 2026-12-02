import 'package:flutter_test/flutter_test.dart';
import 'package:gopeed/app/router/app_router.dart';

void main() {
  // Locations produced by the GetX based 1.x web UI must land on the current
  // routes, so bookmarks and browser history created before the upgrade keep
  // working instead of showing the "Page Not Found" screen.
  const legacy = {
    '/home/task?id=9c1e': '/tasks/9c1e',
    '/home/task/9c1e': '/tasks/9c1e',
    '/home/task/9c1e/files': '/tasks/9c1e/files',
    '/home/task': '/',
    '/home': '/',
    '/home/': '/',
    '/home/setting': '/settings',
    '/home/setting?section=general': '/settings/general',
    '/home/extension': '/extensions',
    '/home/extension/example': '/extensions',
    '/redirect': '/',
  };

  const current = {
    '/': '/',
    '/login': '/login',
    '/create': '/create',
    '/settings': '/settings',
    '/settings/general': '/settings/general',
    '/extensions': '/extensions',
    '/extensions/example': '/extensions/example',
    '/tasks/9c1e': '/tasks/9c1e',
    '/tasks/9c1e/files': '/tasks/9c1e/files',
    '/tasks/9c1e/': '/tasks/9c1e',
  };

  const unknown = {
    '/home/nope': '/',
    '/nope': '/',
    '/nope/deeper/path': '/',
  };

  test('legacy 1.x locations are mapped onto the current routes', () {
    legacy.forEach((from, to) {
      expect(AppRouter.resolveWebLocation(Uri.parse(from)).toString(), to, reason: from);
    });
  });

  test('current locations are left untouched', () {
    current.forEach((from, to) {
      expect(AppRouter.resolveWebLocation(Uri.parse(from)).toString(), to, reason: from);
      expect(AppRouter.isWebLocation(Uri.parse(to)), isTrue, reason: to);
    });
  });

  test('unknown locations fall back to the home page', () {
    unknown.forEach((from, to) {
      expect(AppRouter.resolveWebLocation(Uri.parse(from)).toString(), to, reason: from);
      expect(AppRouter.isWebLocation(Uri.parse(from)), isFalse, reason: from);
    });
  });
}
