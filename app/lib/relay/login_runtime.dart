import 'dart:async';
import 'dart:io';

import '../core/core_api.dart';
import '../core/core_controller.dart';

/// Owns one isolated Core for one login attempt. No normal VPN startup,
/// settings, updater, service, autostart, or shared account store is used.
class LoginRuntime {
  LoginRuntime(
    this.executable,
    this.directory, {
    this.startProcess = Process.start,
  });

  final String executable;
  final Directory directory;
  final Future<Process> Function(String, List<String>) startProcess;
  Process? _process;
  CoreController? core;
  CoreApi? _api;
  Future<void>? _closing;
  Future<CoreController>? _starting;
  bool _stopping = false;

  Future<CoreController> start() {
    if (_stopping) {
      return Future.error(StateError('The login attempt has closed.'));
    }
    return _starting ??= _start();
  }

  Future<CoreController> _start() async {
    final process = await startProcess(executable, [
      '-relay-login',
      '-data-dir',
      directory.path,
    ]);
    _process = process;
    unawaited(process.stdout.drain<void>());
    // Never retain or display Core output: authentication diagnostics may
    // contain identifiers. A failed start is reported without secret data.
    unawaited(process.stderr.drain<void>());
    var exited = false;
    unawaited(
      process.exitCode.then((_) {
        exited = true;
      }),
    );
    final deadline = DateTime.now().add(const Duration(seconds: 30));
    final addressFile = File('${directory.path}/data/login-api.address');
    while (!_stopping && DateTime.now().isBefore(deadline) && !exited) {
      if (await addressFile.exists()) {
        final address = (await addressFile.readAsString()).trim();
        final uri = Uri.parse('http://$address');
        if (uri.host != '127.0.0.1' || !uri.hasPort) {
          throw const FormatException('Invalid local login endpoint.');
        }
        final token = await File('${directory.path}/data/local-api.token')
            .readAsString();
        final api = CoreApi(CoreEndpoint(uri, token.trim()));
        _api = api;
        final controller = CoreController(() async => api);
        core = controller;
        await controller.refresh(accountsToo: true);
        if (_stopping) throw StateError('Login cancelled.');
        if (!controller.connected) {
          throw StateError('The local login Core did not answer.');
        }
        return controller;
      }
      await Future<void>.delayed(const Duration(milliseconds: 100));
    }
    throw StateError(
      'The local login Core failed to start. Check the portable core folder.',
    );
  }

  Future<void> close() {
    _stopping = true;
    return _closing ??= _close();
  }

  Future<void> _close() async {
    try {
      await _starting;
    } catch (_) {
      // Still own and reap a process that failed during startup.
    }
    final process = _process;
    if (process != null) {
      try {
        await _api?.exitCore().timeout(const Duration(seconds: 3));
      } on Object {
        // EOF remains the independent process-lifetime signal.
      }
      try {
        await process.stdin.close();
      } on Object {
        // A Core that already exited can have closed its input pipe first.
      }
      try {
        await process.exitCode.timeout(const Duration(seconds: 20));
      } on TimeoutException {
        process.kill();
        try {
          await process.exitCode.timeout(const Duration(seconds: 5));
        } on Object {
          // Still close the API client and remove the isolated attempt data.
        }
      } on Object {
        // Continue cleanup even if the process reports an unusual exit error.
      }
      _process = null;
    }
    core?.dispose();
    core = null;
    _api?.close();
    _api = null;
    if (await directory.exists()) await directory.delete(recursive: true);
  }
}
