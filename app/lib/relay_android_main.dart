import 'dart:async';

import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';

import 'core/android_core.dart';
import 'core/core_api.dart';
import 'core/core_controller.dart';
import 'l10n/app_localizations.dart';
import 'relay/login_form.dart';
import 'ui/browser_signin.dart';

Future<void> main(List<String> args) async {
  WidgetsFlutterBinding.ensureInitialized();
  await SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge);
  SystemChrome.setSystemUIOverlayStyle(
    const SystemUiOverlayStyle(
      statusBarColor: Colors.transparent,
      systemNavigationBarColor: Colors.transparent,
    ),
  );
  AndroidCore.listenForHomeRequests();
  final dataDir = await AndroidCore.dataDir();
  final core = CoreController(AndroidCore(dataDir).connect)..start();
  AppLifecycleListener(
    onResume: core.retryNow,
    onShow: () => core.onScreen = true,
    onHide: () => core.onScreen = false,
  );
  runApp(RelayAndroidLoginApp(core: core, dataDir: dataDir));
}

class RelayAndroidLoginApp extends StatefulWidget {
  const RelayAndroidLoginApp({
    super.key,
    required this.core,
    required this.dataDir,
  });

  final CoreController core;
  final String dataDir;

  @override
  State<RelayAndroidLoginApp> createState() => _RelayAndroidLoginAppState();
}

class _RelayAndroidLoginAppState extends State<RelayAndroidLoginApp> {
  Future<void> _waitForCore() async {
    final deadline = DateTime.now().add(const Duration(seconds: 30));
    while (mounted && DateTime.now().isBefore(deadline)) {
      if (widget.core.connected) return;
      await widget.core.refresh(accountsToo: true);
      if (widget.core.connected) return;
      await Future<void>.delayed(const Duration(milliseconds: 250));
    }
    throw StateError('The local TANK Relay sign-in core did not start.');
  }

  Future<String> _login(BuildContext context, LoginInput input) async {
    await _waitForCore();
    if (!context.mounted) return 'Login cancelled.';
    final browser = BridgeBrowserSession(
      password: input.firefoxPassword,
      profileDirectory: widget.dataDir,
    );
    input.firefoxPassword = '';
    var accountId = '';
    var transferredEmail = '';
    try {
      await startBridgeSignIn(
        context,
        widget.core,
        email: input.email,
        browserSession: browser,
        onAccountAdded: (id) async {
          accountId = id;
          final endpoint = widget.core.api;
          if (endpoint == null) {
            throw StateError('The local sign-in core is not available.');
          }
          final api = CoreApi(endpoint.endpoint);
          browser.cancelTransfer = api.close;
          try {
            final result = await api.transferAccount(
              id,
              serverAddress: input.server,
              sessionPassword: input.sessionPassword,
            );
            transferredEmail = result.email;
          } finally {
            browser.cancelTransfer = null;
            api.close();
          }
        },
      );
      return transferredEmail.isNotEmpty
          ? 'Account transferred: $transferredEmail. The server confirmed import.'
          : 'Login cancelled or not completed. No successful transfer was confirmed.';
    } finally {
      browser.password = '';
      input.sessionPassword = '';
      input.firefoxPassword = '';
      await browser.closed;
      if (accountId.isNotEmpty) {
        try {
          await widget.core.api?.removeAccount(accountId);
          await widget.core.refresh(accountsToo: true);
        } on Exception {
          // The app's isolated cache directory is removed when it closes.
        }
      }
    }
  }

  @override
  Widget build(BuildContext context) => MaterialApp(
    title: 'TANK Relay',
    debugShowCheckedModeBanner: false,
    locale: const Locale('en'),
    supportedLocales: const [Locale('en')],
    localizationsDelegates: [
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
