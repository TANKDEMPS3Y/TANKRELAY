import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';
import 'package:webview_flutter/webview_flutter.dart' as wf;
import 'package:webview_windows/webview_windows.dart' as ww;

import '../app_settings.dart';
import '../core/android_core.dart';
import '../core/core_api.dart';
import '../core/core_controller.dart';
import '../core/models.dart';
import '../desktop/desktop_bridge.dart';
import '../l10n/app_localizations.dart';
import 'signin_dialog.dart';
import 'widgets.dart';

/// Whether this platform has the in-app browser for the browser sign-in
/// (WebView2 on Windows, the system WebView on Android, WKWebView on
/// macOS).
bool get browserSignInSupported =>
    Platform.isWindows || Platform.isAndroid || Platform.isMacOS;

/// The Windows browser views share one WebView2 environment, made once per
/// run of the app with the sign-in proxy it is given then; the core is
/// asked for that proxy's port again each time ([CoreApi.openSignInProxy]).
bool _windowsEnvironmentReady = false;
int _windowsProxyPort = 0;

/// Mutable, short-lived holder, so a route's immutable widget does not retain
/// the Firefox password after it has been filled on Mozilla's page.
class BridgeBrowserSession {
  BridgeBrowserSession({
    required this.password,
    required this.profileDirectory,
  });
  String password;
  final String profileDirectory;
  Future<void>? closed;
  void Function()? cancelTransfer;
}

/// Adds an account the way the settings say: through the browser page
/// where that works, else with the email and password form.
Future<void> startAddAccount(
  BuildContext context,
  CoreController core,
  AppSettings settings, {
  String email = '',
}) async {
  if (settings.signInMethod == SignInMethod.browser && browserSignInSupported) {
    await _openBrowserSignIn(
      Navigator.of(context, rootNavigator: true),
      core,
      email,
    );
  } else {
    await showSignInDialog(context, core, email: email);
  }
}

/// Starts the same official Mozilla WebChannel sign-in, then calls
/// [onAccountAdded] with the locally stored account ID so a caller can
/// transfer that account after Mozilla confirms it.
Future<void> startBridgeSignIn(
  BuildContext context,
  CoreController core, {
  String email = '',
  BridgeBrowserSession? browserSession,
  required Future<void> Function(String accountId) onAccountAdded,
}) async {
  await _openBrowserSignIn(
    Navigator.of(context, rootNavigator: true),
    core,
    email,
    browserSession: browserSession,
    onAccountAdded: onAccountAdded,
  );
}

Future<void> _openBrowserSignIn(
  NavigatorState navigator,
  CoreController core,
  String email, {
  BridgeBrowserSession? browserSession,
  Future<void> Function(String accountId)? onAccountAdded,
}) async {
  final route = MaterialPageRoute<void>(
    builder: (_) {
      final page = BrowserSignInPage(
        core: core,
        email: email,
        browserSession: browserSession,
        onAccountAdded: onAccountAdded,
      );
      return onAccountAdded == null
          ? page
          : Directionality(textDirection: TextDirection.ltr, child: page);
    },
  );
  await navigator.push<void>(route);
  await route.completed;
  await browserSession?.closed;
}

/// The sign-in page Firefox desktop opens for sync: with these parameters
/// accounts.firefox.com reports the signed-in session over its WebChannel
/// (the fxaccounts:login message), which carries the session token the
/// core exchanges for the account's tokens.
String _loginUrl(String email) => Uri.https('accounts.firefox.com', '/', {
  'context': 'fx_desktop_v3',
  'service': 'sync',
  'action': 'email',
  if (email.isNotEmpty) 'email': email,
}).toString();

/// A Firefox user agent: accounts.firefox.com only speaks its WebChannel
/// to what looks like Firefox.
String get _userAgent => Platform.isAndroid
    ? 'Mozilla/5.0 (Android 14; Mobile; rv:145.0) Gecko/145.0 Firefox/145.0'
    : Platform.isMacOS
    ? 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:145.0) '
          'Gecko/20100101 Firefox/145.0'
    : 'Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:145.0) '
          'Gecko/20100101 Firefox/145.0';

/// Sends this app's web views (Android's WebView, macOS's WKWebView)
/// through the proxy at [address], or straight out again when it is null.
/// False when the system's web view cannot take a proxy: the view then
/// connects by itself.
Future<bool> _setViewProxy(String? address) async {
  try {
    return Platform.isAndroid
        ? await AndroidCore.setWebViewProxy(address)
        : await DesktopBridge.setWebViewProxy(address);
  } on PlatformException {
    return false;
  } on MissingPluginException {
    return false;
  }
}

/// Follows the WebChannel of accounts.firefox.com, as Firefox desktop
/// would: answers the page's status questions, and reports the session the
/// page signs in with.
///
/// [reply] runs JavaScript in the page; [onSession] gets the account's
/// email and session token from the page's `fxaccounts:login` message. The
/// page sends it right after the password, before any code the sign-in
/// asks for (by email, or from an authenticator) is entered there: the
/// core waits until Mozilla reports the session confirmed, and the page
/// stays open for the code meanwhile.
class FxaWebChannel {
  FxaWebChannel({required this.reply, required this.onSession});

  final void Function(String js) reply;
  final void Function(String email, String sessionToken) onSession;

  String _token = '';

  static final _tokenPattern = RegExp(r'^[0-9a-f]{64}$');

  /// The JavaScript injected into every page of the sign-in. It forwards
  /// the page's WebChannel messages to [handle]; [post] is a statement
  /// sending its argument `o` (an object) to Dart. It defines
  /// `window.__armanReply` for [reply].
  static String hookJs(String post) =>
      '''
(function () {
  if (window.top !== window || !['https://accounts.firefox.com', 'https://accounts.mozilla.org'].includes(location.origin)) return;
  if (window.__armanHooked) return;
  window.__armanHooked = true;
  var send = function (o) { try { $post } catch (e) {} };
  var onChannel = function (e) {
    var d = e.detail;
    if (typeof d === 'string') { try { d = JSON.parse(d); } catch (e) { return; } }
    if (d && d.message) send({ kind: 'webchannel', detail: d });
  };
  window.addEventListener('WebChannelMessageToChrome', onChannel);
  document.addEventListener('WebChannelMessageToChrome', onChannel);
  window.__armanReply = function (id, messageId, command, data) {
    var detail = { id: id, message: { messageId: messageId, command: command, data: data } };
    window.dispatchEvent(new CustomEvent('WebChannelMessageToContent', { detail: detail }));
    document.dispatchEvent(new CustomEvent('WebChannelMessageToContent', { detail: detail }));
  };
})();
''';

  /// A message from the injected JavaScript: a JSON string (webview_flutter's
  /// channel) or an already decoded map (WebView2's web messages).
  void handle(Object? raw) {
    Object? m = raw;
    if (m is String) {
      try {
        m = jsonDecode(m);
      } on FormatException {
        return;
      }
    }
    if (m is! Map || m['kind'] != 'webchannel') return;
    _webchannel(m['detail']);
  }

  void _webchannel(Object? detail) {
    if (detail is! Map) return;
    final id = detail['id'];
    final message = detail['message'];
    if (id is! String || message is! Map) return;
    final command = message['command'];
    final messageId = message['messageId'];
    switch (command) {
      // What the page asks its browser before the sign-in: no user is
      // signed in, and linking this account is fine.
      case 'fxaccounts:fxa_status':
        _reply(id, messageId, command as String, {
          'capabilities': <String, Object?>{},
          'signedInUser': null,
        });
      case 'fxaccounts:can_link_account':
        _reply(id, messageId, command as String, {'ok': true});
      case 'fxaccounts:login' || 'fxaccounts:oauth_login':
        _login(message['data']);
    }
  }

  void _reply(String id, Object? messageId, String command, Object data) =>
      reply(
        'window.__armanReply(${jsonEncode(id)}, ${jsonEncode(messageId)}, '
        '${jsonEncode(command)}, ${jsonEncode(data)})',
      );

  /// A session, once: the page may repeat its message (once confirmed, for
  /// one). A different session means the person signed in again in the
  /// page, and replaces the first.
  void _login(Object? data) {
    if (data is! Map) return;
    final token = data['sessionToken'] ?? data['token'];
    if (token is! String || !_tokenPattern.hasMatch(token)) return;
    if (token == _token) return;
    _token = token;
    final email = data['email'];
    onSession(email is String ? email : '', token);
  }
}

/// Signs an account in inside the app's browser view: the person uses
/// Mozilla's own page, and the captured session goes to the core.
class BrowserSignInPage extends StatefulWidget {
  const BrowserSignInPage({
    super.key,
    required this.core,
    this.email = '',
    this.onAccountAdded,
    this.browserSession,
  });

  final CoreController core;
  final String email;
  final Future<void> Function(String accountId)? onAccountAdded;
  final BridgeBrowserSession? browserSession;

  @override
  State<BrowserSignInPage> createState() => _BrowserSignInPageState();
}

class _BrowserSignInPageState extends State<BrowserSignInPage> {
  late final FxaWebChannel _channel = FxaWebChannel(
    reply: _runJs,
    onSession: _gotSession,
  );

  ww.WebviewController? _windows;
  StreamSubscription<Object?>? _messages;
  StreamSubscription<ww.LoadingState>? _loadingSubscription;
  Timer? _passwordFill;
  bool _fillingPassword = false;
  // Android and macOS: webview_flutter's view.
  wf.WebViewController? _view;
  String? _error;
  bool _loading = true;
  // The core's sign-in that follows the page's session, and the timer
  // asking for its state.
  String? _signIn;
  Timer? _follow;
  bool _reading = false;
  // Whether this page opened the core's sign-in proxy, and set it as the
  // web view's proxy (Android, macOS): both are undone when it closes.
  bool _proxyOpen = false;
  bool _viewProxySet = false;
  bool _bridgeTransferring = false;
  String? _bridgeError;
  Future<void>? _initialization;
  final Set<Future<void>> _pending = {};
  bool _closingBrowser = false;
  int _sessionGeneration = 0;

  // Route disposal must drain asynchronous callbacks before its owner deletes
  // the temporary account store or starts a different login attempt.
  void _track(Future<void> Function() operation) {
    if (_closingBrowser) return;
    final future = operation();
    _pending.add(future);
    unawaited(
      future.then<void>(
        (_) {
          _pending.remove(future);
        },
        onError: (_, _) {
          _pending.remove(future);
        },
      ),
    );
  }

  @override
  void initState() {
    super.initState();
    _initialization = _init();
  }

  @override
  void dispose() {
    _closingBrowser = true;
    _sessionGeneration++;
    widget.browserSession?.cancelTransfer?.call();
    // Closed before the core finished: that sign-in ends too.
    _stopFollowing(cancel: true);
    _messages?.cancel();
    _loadingSubscription?.cancel();
    _passwordFill?.cancel();
    widget.browserSession?.password = '';
    final closing = _closeWindows();
    if (widget.browserSession != null) widget.browserSession!.closed = closing;
    super.dispose();
  }

  Future<void> _closeWindows() async {
    await _initialization;
    await _messages?.cancel();
    await _loadingSubscription?.cancel();
    _passwordFill?.cancel();
    while (_pending.isNotEmpty) {
      await Future.wait(
        _pending.toList().map((future) async {
          try {
            await future;
          } catch (_) {
            /* Already reported by the page. */
          }
        }),
      );
    }
    if (_viewProxySet) await _setViewProxy(null);
    if (_proxyOpen) {
      try {
        await widget.core.api?.closeSignInProxy();
      } on Exception {
        // The owner still closes the isolated Core if its API has gone away.
      }
    }
    final c = _windows;
    final view = _view;
    if (Platform.isAndroid && widget.browserSession != null) {
      try {
        if (view != null) await view.loadRequest(Uri.parse('about:blank'));
        await wf.WebViewCookieManager().clearCookies();
        await view?.clearCache();
        await view?.clearLocalStorage();
      } on Exception {
        // Closing the isolated app also clears this app's private WebView data.
      }
    }
    if (c == null) return;
    try {
      if (widget.browserSession != null) {
        await c.loadUrl('about:blank');
        await c.clearCookies();
        await c.clearCache();
      }
    } finally {
      await c.dispose();
    }
  }

  Future<void> _init() async {
    final proxy = await _openProxy();
    if (!mounted) return;
    try {
      if (Platform.isWindows) {
        await _initWindows(proxy);
      } else {
        await _initView(proxy);
      }
    } on Exception catch (e) {
      // No WebView2 runtime, or the webview failed to start.
      if (mounted) setState(() => _error = '$e');
    }
  }

  /// The core's sign-in proxy: the view reaches Mozilla's pages through
  /// it, which connects the way the core's own account requests do (every
  /// address of a name, its DNS servers), with no account and the VPN off.
  /// Alone, the view takes the one address the system's DNS gives, which
  /// some networks do not let through. Null when the core cannot open it:
  /// the view then connects by itself.
  Future<String?> _openProxy() async {
    final api = widget.core.api;
    if (api == null) return null;
    try {
      final address = await api.openSignInProxy(port: _windowsProxyPort);
      if (!mounted) {
        // Closed meanwhile: dispose did not know to close it.
        await api.closeSignInProxy();
        return null;
      }
      _proxyOpen = true;
      return address;
    } on Exception {
      return null;
    }
  }

  Future<void> _initWindows(String? proxy) async {
    if (!_windowsEnvironmentReady) {
      _windowsEnvironmentReady = true;
      try {
        await ww.WebviewController.initializeEnvironment(
          userDataPath: widget.browserSession?.profileDirectory,
          additionalArguments: proxy == null ? null : '--proxy-server=$proxy',
        );
        if (proxy != null) {
          _windowsProxyPort =
              int.tryParse(proxy.substring(proxy.lastIndexOf(':') + 1)) ?? 0;
        }
      } on PlatformException {
        // Made already (a hot restart): it keeps what it was made with.
      }
    }
    final c = ww.WebviewController();
    await c.initialize();
    if (!mounted) {
      await c.dispose();
      return;
    }
    _windows = c;
    if (widget.browserSession != null) {
      await c.clearCookies();
      await c.clearCache();
      await c.setCacheDisabled(true);
      _passwordFill = Timer.periodic(
        const Duration(milliseconds: 500),
        (_) => _track(() => _fillPassword(c)),
      );
    }
    await c.setBackgroundColor(Colors.white);
    await c.setPopupWindowPolicy(ww.WebviewPopupWindowPolicy.sameWindow);
    await c.setUserAgent(_userAgent);
    final nonce = base64UrlEncode(
      List<int>.generate(32, (_) => Random.secure().nextInt(256)),
    );
    await c.addScriptToExecuteOnDocumentCreated(
      // A cross-origin iframe can call chrome.webview directly, but cannot
      // read the nonce injected only into the trusted top-level document.
      FxaWebChannel.hookJs(
        'o.bridgeNonce = ${jsonEncode(nonce)}; window.chrome.webview.postMessage(o);',
      ),
    );
    _messages = c.webMessage.listen((message) {
      if (!_closingBrowser &&
          message is Map &&
          message['bridgeNonce'] == nonce) {
        _channel.handle(message);
      }
    });
    _loadingSubscription = c.loadingState.listen((s) {
      if (mounted && s == ww.LoadingState.navigationCompleted) {
        setState(() => _loading = false);
      }
    });
    await c.loadUrl(_loginUrl(widget.email));
    if (!mounted) {
      return; // _closeWindows waits for initialization, then disposes.
    }
    setState(() => _windows = c);
  }

  Future<void> _fillPassword(ww.WebviewController c) async {
    final session = widget.browserSession;
    if (_fillingPassword ||
        session == null ||
        session.password.isEmpty ||
        !mounted) {
      return;
    }
    _fillingPassword = true;
    try {
      // No password in a URL, document-created script, WebChannel message,
      // Core request, or persistent JS listener. Do not submit the form.
      final filled = await c.executeScript('''
(() => {
  if (window.top !== window || !['https://accounts.firefox.com', 'https://accounts.mozilla.org'].includes(location.origin)) return false;
  const field = document.querySelector('input[type="password"]');
  if (!field || field.disabled || field.offsetParent === null) return false;
  if (!field.value) {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(field, ${jsonEncode(session.password)});
    field.dispatchEvent(new Event('input', {bubbles: true}));
    field.dispatchEvent(new Event('change', {bubbles: true}));
  }
  return true;
})();
''');
      if (filled == true) {
        session.password = '';
        _passwordFill?.cancel();
      }
    } on Exception {
      // Navigation may replace the document. Try only while the page lives.
    } finally {
      _fillingPassword = false;
    }
  }

  Future<void> _fillViewPassword(wf.WebViewController c) async {
    final session = widget.browserSession;
    if (_fillingPassword ||
        session == null ||
        session.password.isEmpty ||
        !mounted) {
      return;
    }
    _fillingPassword = true;
    try {
      final filled = await c.runJavaScriptReturningResult('''
(() => {
  if (window.top !== window || !['https://accounts.firefox.com', 'https://accounts.mozilla.org'].includes(location.origin)) return false;
  const field = document.querySelector('input[type="password"]');
  if (!field || field.disabled || field.offsetParent === null) return false;
  if (!field.value) {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(field, ${jsonEncode(session.password)});
    field.dispatchEvent(new Event('input', {bubbles: true}));
    field.dispatchEvent(new Event('change', {bubbles: true}));
  }
  return true;
})();
''');
      if (filled == true || filled == 'true') {
        session.password = '';
        _passwordFill?.cancel();
      }
    } on Exception {
      // Navigation may replace the document. Try only while the page lives.
    } finally {
      _fillingPassword = false;
    }
  }

  Future<void> _initView(String? proxy) async {
    // Set before the first page loads: the override applies to the
    // requests that start after it.
    if (proxy != null) {
      final set = await _setViewProxy(proxy);
      if (!mounted) {
        if (set) _setViewProxy(null).ignore();
        return;
      }
      _viewProxySet = set;
    }
    final hook = FxaWebChannel.hookJs(
      'ArmanFxa.postMessage(JSON.stringify(o));',
    );
    late final wf.WebViewController c;
    c = wf.WebViewController()
      ..setJavaScriptMode(wf.JavaScriptMode.unrestricted)
      ..setUserAgent(_userAgent)
      ..addJavaScriptChannel(
        'ArmanFxa',
        onMessageReceived: (m) => _channel.handle(m.message),
      )
      ..setNavigationDelegate(
        wf.NavigationDelegate(
          // Injected twice: early, and again for pages whose start was
          // missed; the hook installs itself only once.
          onPageStarted: (_) => c.runJavaScript(hook),
          onPageFinished: (_) {
            c.runJavaScript(hook);
            if (mounted) setState(() => _loading = false);
          },
        ),
      );
    if (widget.browserSession != null) {
      await wf.WebViewCookieManager().clearCookies();
      await c.clearCache();
      await c.clearLocalStorage();
      _passwordFill = Timer.periodic(
        const Duration(milliseconds: 500),
        (_) => _track(() => _fillViewPassword(c)),
      );
    }
    await c.loadRequest(Uri.parse(_loginUrl(widget.email)));
    setState(() => _view = c);
  }

  void _runJs(String js) {
    _windows?.executeScript(js);
    _view?.runJavaScript(js);
  }

  /// The page signed in with a session: the core follows it from here. It
  /// waits until Mozilla reports the session confirmed, while the page
  /// stays open for any code the sign-in asks for, then adds the account.
  /// The page closes once the core is done, into the dialog the form uses
  /// for its result.
  void _gotSession(String email, String sessionToken) {
    _track(() => _startSession(email, sessionToken));
  }

  Future<void> _startSession(String email, String sessionToken) async {
    if (_closingBrowser || !mounted || _bridgeTransferring) return;
    final api = widget.core.api;
    final address = email.isNotEmpty ? email : widget.email;
    if (widget.onAccountAdded != null &&
        (email.isEmpty ||
            email.trim().toLowerCase() != widget.email.trim().toLowerCase())) {
      setState(
        () => _error = 'The browser account does not match the Firefox Account Email. Cancel and sign in with the requested account.',
      );
      return;
    }
    if (api == null || address.isEmpty) {
      setState(
        () => _error = widget.onAccountAdded == null
            ? AppLocalizations.of(context).signInFailed
            : 'The local Core or Firefox account email is unavailable.',
      );
      return;
    }
    // Signed in again in the page: the earlier session is not followed.
    _stopFollowing(cancel: true);
    final generation = ++_sessionGeneration;
    try {
      final started = await api.startBrowserSignIn(address, sessionToken);
      if (_closingBrowser || !mounted || generation != _sessionGeneration) {
        await api.cancelSignIn(started.id);
        return;
      }
      _signIn = started.id;
      _follow = Timer.periodic(
        const Duration(seconds: 1),
        (_) => _track(() => _read(api, started.id)),
      );
    } on CoreApiException catch (e) {
      if (mounted) setState(() => _error = e.message);
    } on CoreUnavailable catch (e) {
      if (mounted) {
        setState(
          () => _error = widget.onAccountAdded == null
              ? describeProblem(AppLocalizations.of(context), e)
              : 'The local Core is unavailable: $e',
        );
      }
    }
  }

  Future<void> _read(CoreApi api, String id) async {
    if (_closingBrowser || _reading) return;
    _reading = true;
    try {
      final state = await api.signInState(id);
      if (!mounted || id != _signIn || !state.finished) return;
      _stopFollowing(cancel: false);
      if (state.step == SignInStep.done && widget.onAccountAdded != null) {
        if (state.accountId.isEmpty) {
          setState(
            () => _bridgeError = 'Mozilla sign-in returned no account ID.',
          );
          return;
        }
        setState(() {
          _bridgeTransferring = true;
          _bridgeError = null;
        });
        try {
          await widget.onAccountAdded!(state.accountId);
          if (mounted) Navigator.of(context).pop();
        } on Exception catch (e) {
          if (mounted) {
            setState(() {
              _bridgeTransferring = false;
              _bridgeError = e.toString();
            });
          }
        }
        return;
      }
      if (widget.onAccountAdded != null) {
        setState(() {
          _bridgeTransferring = false;
          _bridgeError = state.error.isNotEmpty
              ? state.error
              : 'Mozilla sign-in did not complete.';
        });
        return;
      }
      final navigator = Navigator.of(context);
      final page = ModalRoute.of(context);
      final core = widget.core;
      // The dialog opens over the page below this one.
      navigator.pop();
      await showSignInDialog(
        navigator.context,
        core,
        started: state,
        onBrowserRetry: () async {
          // Let the previous page release its WebView and proxy first.
          await page?.completed;
          if (navigator.mounted) {
            await _openBrowserSignIn(navigator, core, state.email);
          }
        },
      );
    } on Exception {
      // Asked again on the next tick.
    } finally {
      _reading = false;
    }
  }

  void _stopFollowing({required bool cancel}) {
    _follow?.cancel();
    _follow = null;
    final id = _signIn;
    _signIn = null;
    if (cancel && id != null) {
      final api = widget.core.api;
      if (api != null) {
        final cancelled = api.cancelSignIn(id);
        _pending.add(cancelled);
        unawaited(
          cancelled.then<void>(
            (_) {
              _pending.remove(cancelled);
            },
            onError: (_, _) {
              _pending.remove(cancelled);
            },
          ),
        );
      }
    }
  }

  /// Falls back to the email and password form.
  void _useForm() {
    if (widget.onAccountAdded != null) {
      Navigator.of(context).pop();
      return;
    }
    final core = widget.core;
    final email = widget.email;
    final navigator = Navigator.of(context);
    navigator.pop();
    showSignInDialog(navigator.context, core, email: email);
  }

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final theme = Theme.of(context);
    final view = _windows != null
        ? ww.Webview(_windows!)
        : _view != null
        ? wf.WebViewWidget(controller: _view!)
        : null;
    return Scaffold(
      // No way to the form up here: two sign-in offers at once mislead.
      // The form stays only on the error screen, for when the browser
      // view itself cannot run.
      appBar: AppBar(
        title: Text(
          widget.onAccountAdded == null
              ? l.signInMethodBrowser
              : 'Sign in to Firefox',
        ),
      ),
      body: _error != null
          ? _Problem(
              message: _error!,
              onUseForm: _useForm,
              title: widget.onAccountAdded == null
                  ? null
                  : 'Mozilla sign-in is unavailable',
              actionLabel: widget.onAccountAdded == null
                  ? null
                  : 'Back to TANK Relay',
            )
          : Stack(
              children: [
                if (view != null) Positioned.fill(child: view),
                if (_loading || view == null)
                  const Positioned(
                    top: 0,
                    left: 0,
                    right: 0,
                    child: LinearProgressIndicator(),
                  ),
                if (_bridgeTransferring)
                  Positioned.fill(
                    child: ColoredBox(
                      color: theme.colorScheme.surface.withValues(alpha: 0.92),
                      child: Center(
                        child: Column(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            const CircularProgressIndicator(),
                            const SizedBox(height: 16),
                            const Text(
                              'Encrypting and transferring the account…',
                            ),
                          ],
                        ),
                      ),
                    ),
                  ),
                if (_bridgeError != null)
                  Positioned.fill(
                    child: ColoredBox(
                      color: theme.colorScheme.surface.withValues(alpha: 0.96),
                      child: Center(
                        child: ConstrainedBox(
                          constraints: const BoxConstraints(maxWidth: 440),
                          child: Padding(
                            padding: const EdgeInsets.all(24),
                            child: Column(
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                Icon(
                                  Icons.error_outline_rounded,
                                  color: theme.colorScheme.error,
                                  size: 40,
                                ),
                                const SizedBox(height: 12),
                                const Text('Account transfer failed'),
                                const SizedBox(height: 8),
                                Text(
                                  _bridgeError!,
                                  textAlign: TextAlign.center,
                                ),
                                const SizedBox(height: 16),
                                FilledButton(
                                  onPressed: () => Navigator.of(context).pop(),
                                  child: const Text('Back to TANK Relay'),
                                ),
                              ],
                            ),
                          ),
                        ),
                      ),
                    ),
                  ),
              ],
            ),
    );
  }
}

/// The browser view failed: what went wrong, and the way out.
class _Problem extends StatelessWidget {
  const _Problem({
    required this.message,
    required this.onUseForm,
    this.title,
    this.actionLabel,
  });

  final String message;
  final VoidCallback onUseForm;
  final String? title;
  final String? actionLabel;

  @override
  Widget build(BuildContext context) {
    final l = AppLocalizations.of(context);
    final theme = Theme.of(context);
    return Center(
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 420),
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Icon(
                Icons.public_off_rounded,
                size: 40,
                color: theme.colorScheme.error,
              ),
              const SizedBox(height: 12),
              Text(
                title ?? l.browserSignInBroken,
                style: theme.textTheme.titleMedium,
              ),
              const SizedBox(height: 8),
              Text(
                message,
                textAlign: TextAlign.center,
                style: theme.textTheme.bodySmall?.copyWith(
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
              const SizedBox(height: 16),
              FilledButton(
                onPressed: onUseForm,
                child: Text(actionLabel ?? l.browserSignInFallback),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
