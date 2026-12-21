import 'dart:async';
import 'dart:io';

import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';

import 'core/core_process.dart';
import 'core/core_api.dart';
import 'desktop/desktop_bridge.dart';
import 'l10n/app_localizations.dart';
import 'relay/login_form.dart';
import 'relay/login_runtime.dart';
import 'ui/browser_signin.dart';

Future<void> main(List<String> args) async {
  WidgetsFlutterBinding.ensureInitialized();
  final directory = await Directory.systemTemp.createTemp('tank-relay-login-');
  try {
    await File('${directory.path}/.tank-relay-login')
        .writeAsString('TANK Relay Login temporary data');
    await const MethodChannel('app/desktop')
        .invokeMethod('setLoginTempDirectory', directory.path);
  } catch (_) {
    if (await directory.exists()) await directory.delete(recursive: true);
    rethrow;
  }
  final app = RelayLoginApp(
    directory: directory,
    coreExecutable: CoreProcess.executableFrom(args),
  );
  runApp(app);
}

class RelayLoginApp extends StatefulWidget {
  const RelayLoginApp({
    super.key,
    required this.directory,
    required this.coreExecutable,
  });
  final Directory directory;
  final String coreExecutable;

  @override
  State<RelayLoginApp> createState() => _RelayLoginAppState();
}

class _RelayLoginAppState extends State<RelayLoginApp> {
  LoginRuntime? _runtime;
  Future<String>? _attempt;
  late final DesktopBridge _desktop;
  bool _closing = false;
  final _navigator = GlobalKey<NavigatorState>();

  @override
  void initState() {
    super.initState();
    _desktop = DesktopBridge(
      onCloseRequested: () => unawaited(_close()),
      onTrayClicked: () {},
      onTrayMenu: (_) {},
      onShown: () {},
    );
  }

  Future<void> _close() async {
    if (_closing) return;
    _closing = true;
    _navigator.currentState?.popUntil((route) => route.isFirst);
    try {
      try {
        await _attempt;
      } finally {
        await _runtime?.close();
        _runtime = null;
        if (await widget.directory.exists()) {
          await widget.directory.delete(recursive: true);
        }
      }
    } catch (_) {
      // WebView2's shared environment can still hold profile files until the
      // engine exits. Report this accurately; do not claim secure erasure.
      stderr.writeln(
        'TANK Relay: temporary profile cleanup could not complete.',
      );
    } finally {
      await _desktop.quit();
    }
  }

  Future<String> _login(BuildContext context, LoginInput input) =>
      _attempt = _runLogin(context, input);

  Future<String> _runLogin(BuildContext context, LoginInput input) async {
    final directory = await widget.directory.createTemp('attempt-');
    final runtime = LoginRuntime(widget.coreExecutable, directory);
    _runtime = runtime;
    final browser = BridgeBrowserSession(
      password: input.firefoxPassword,
      profileDirectory: '${widget.directory.path}/browser',
    );
    input.firefoxPassword = '';
    var transferred = false;
    var resultEmail = '';
    try {
      final core = await runtime.start();
      if (!context.mounted || _closing) return 'Login cancelled.';
      await startBridgeSignIn(
        context,
        core,
        email: input.email,
        browserSession: browser,
        onAccountAdded: (id) async {
          // This request owns its client: closing the browser cancels only
          // this transfer, without preventing Core shutdown or sign-in cleanup.
          final api = CoreApi(core.api!.endpoint);
          browser.cancelTransfer = api.close;
          try {
            final result = await api.transferAccount(
              id,
              serverAddress: input.server,
              sessionPassword: input.sessionPassword,
            );
            transferred = true;
            resultEmail = result.email;
          } finally {
            browser.cancelTransfer = null;
            api.close();
          }
        },
      );
      return transferred
          ? 'Account transferred: $resultEmail. The server confirmed import.'
          : 'Login cancelled or not completed. No successful transfer was confirmed.';
    } finally {
      browser.password = '';
      input.sessionPassword = '';
      try {
        await browser.closed;
      } finally {
        await runtime.close();
        if (_runtime == runtime) _runtime = null;
      }
    }
  }

  @override
  Widget build(BuildContext context) => MaterialApp(
    navigatorKey: _navigator,
    title: 'TANK Relay Login',
    debugShowCheckedModeBanner: false,
    locale: const Locale('en'),
    supportedLocales: const [Locale('en')],
    localizationsDelegates: const [
      AppLocalizations.delegate,
      ...GlobalMaterialLocalizations.delegates,
    ],
    theme: ThemeData(
      brightness: Brightness.dark,
      colorScheme:
          ColorScheme.fromSeed(
            seedColor: const Color(0xFF2585F5),
            brightness: Brightness.dark,
          ).copyWith(
            surface: const Color(0xFF0C192A),
            onSurface: const Color(0xFFF3F7FD),
          ),
      scaffoldBackgroundColor: const Color(0xFF07111F),
      fontFamily: 'Inter',
    ),
    builder: (context, child) =>
        Directionality(textDirection: TextDirection.ltr, child: child!),
    home: LoginForm(onLogin: _login),
  );
}
