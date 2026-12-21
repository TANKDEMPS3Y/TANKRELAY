import 'dart:async';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:arman_vpn/relay/login_form.dart';
import 'package:arman_vpn/relay/login_runtime.dart';

class _Process extends Fake implements Process {
  final ended = Completer<int>();
  final input = StreamController<List<int>>();
  late final IOSink sink = IOSink(input.sink);
  bool killed = false;

  _Process() {
    input.stream.listen(
      (_) {},
      onDone: () {
        if (!ended.isCompleted) ended.complete(0);
      },
    );
  }

  @override
  IOSink get stdin => sink;
  @override
  Stream<List<int>> get stdout => const Stream.empty();
  @override
  Stream<List<int>> get stderr => const Stream.empty();
  @override
  Future<int> get exitCode => ended.future;
  @override
  bool kill([ProcessSignal signal = ProcessSignal.sigterm]) {
    killed = true;
    if (!ended.isCompleted) ended.complete(1);
    return true;
  }
}

void main() {
  test('upload address accepts only a full one-time portal URL', () {
    final path = '/upload/${'a' * 32}';
    for (final url in [
      'http://203.0.113.10:8080$path',
      'https://relay.example$path',
    ]) {
      expect(validateServer(url), isNull);
    }
    for (final url in [
      '203.0.113.10',
      'ftp://relay.example$path',
      'http://user:password@relay.example$path',
      'http://relay.example$path?extra=1',
      'http://relay.example$path#fragment',
      'http://relay.example/upload/short',
    ]) {
      expect(validateServer(url), isNotNull, reason: url);
    }
  });

  testWidgets('form is English LTR, validates, masks and clears passwords', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1200, 1800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    tester.view.physicalSize = const Size(1200, 1800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final completed = Completer<String>();
    LoginInput? captured;
    await tester.pumpWidget(
      MaterialApp(
        home: Directionality(
          textDirection: TextDirection.ltr,
          child: LoginForm(
            onLogin: (_, input) {
              captured = input;
              return completed.future;
            },
          ),
        ),
      ),
    );
    final action = find.text('LOGIN AND TRANSFER ACCOUNT');
    await tester.tap(action);
    await tester.pump();
    expect(captured, isNull);
    final fields = find.byType(TextFormField);
    expect(fields, findsNWidgets(4));
    await tester.enterText(
      fields.at(0),
      'http://203.0.113.10:8080/upload/${'a' * 32}',
    );
    await tester.enterText(fields.at(1), 'A' * 52);
    await tester.enterText(fields.at(2), 'fixture@example.com');
    await tester.enterText(
      fields.at(3),
      'fixture-password-not-a-real-credential',
    );
    final passwordFields = tester
        .widgetList<TextField>(find.byType(TextField))
        .toList();
    expect(passwordFields[1].obscureText, isTrue);
    expect(passwordFields[3].obscureText, isTrue);
    await tester.tap(action);
    await tester.pump();
    expect(captured!.email, 'fixture@example.com');
    expect(captured!.firefoxPassword, 'fixture-password-not-a-real-credential');
    expect(passwordFields[1].controller!.text, isEmpty);
    expect(passwordFields[3].controller!.text, isEmpty);
    expect(find.text('LOGIN IN PROGRESS…'), findsOneWidget);
    completed.complete('Fixture transfer finished.');
    await tester.pumpAndSettle();
    expect(captured!.sessionPassword, isEmpty);
    expect(captured!.firefoxPassword, isEmpty);
    expect(find.text('Fixture transfer finished.'), findsOneWidget);
  });

  test('close during process startup reaps only the owned Core', () async {
    final directory = await Directory.systemTemp.createTemp(
      'relay-runtime-test-',
    );
    addTearDown(() async {
      if (await directory.exists()) await directory.delete(recursive: true);
    });
    final launching = Completer<Process>();
    final process = _Process();
    final runtime = LoginRuntime(
      'fixture-core',
      directory,
      startProcess: (executable, args) {
        expect(executable, 'fixture-core');
        expect(args, ['-relay-login', '-data-dir', directory.path]);
        return launching.future;
      },
    );
    final starting = runtime.start();
    final failed = expectLater(starting, throwsStateError);
    final closing = runtime.close();
    expect(runtime.close(), same(closing));
    launching.complete(process);
    await failed;
    await closing;
    expect(await process.exitCode, 0);
    expect(process.killed, isFalse);
    expect(await directory.exists(), isFalse);
    await expectLater(runtime.start(), throwsStateError);
  });

  test(
    'a failed process start still removes the owned attempt directory',
    () async {
      final directory = await Directory.systemTemp.createTemp(
        'relay-runtime-test-',
      );
      final runtime = LoginRuntime(
        'missing-core',
        directory,
        startProcess: (_, _) async =>
            throw const ProcessException('missing-core', []),
      );
      await expectLater(runtime.start(), throwsA(isA<ProcessException>()));
      await runtime.close();
      expect(await directory.exists(), isFalse);
    },
  );
}
