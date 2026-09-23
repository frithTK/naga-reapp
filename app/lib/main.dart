import 'package:flutter/material.dart';
import 'package:window_manager/window_manager.dart';

import 'app_state.dart';
import 'core/rpc_client.dart';
import 'screens/apps_screen.dart';
import 'screens/downloads_screen.dart';
import 'screens/overview_screen.dart';
import 'screens/settings_screen.dart';
import 'theme.dart';
import 'core/models.dart';
import 'widgets/chrome.dart';
import 'widgets/restore_progress.dart';
import 'widgets/sidebar.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  await windowManager.ensureInitialized();
  const opts = WindowOptions(
    size: Size(1280, 800),
    minimumSize: Size(1040, 640),
    title: 'Naga Reapp',
    center: true,
  );
  await windowManager.waitUntilReadyToShow(opts, () async {
    await windowManager.show();
    await windowManager.focus();
  });
  final rpc = RpcClient();
  final state = AppState(rpc);
  runApp(NagaRestoreApp(state: state));
  await state.boot();
}

class NagaRestoreApp extends StatelessWidget {
  const NagaRestoreApp({super.key, required this.state});
  final AppState state;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Naga Reapp',
      debugShowCheckedModeBanner: false,
      theme: nagaTheme(),
      home: Shell(state: state),
    );
  }
}

class Shell extends StatefulWidget {
  const Shell({super.key, required this.state});
  final AppState state;

  @override
  State<Shell> createState() => _ShellState();
}

class _ShellState extends State<Shell> {
  final _opened = <Section>{};

  Widget _page(Section sec, AppState state) {
    switch (sec) {
      case Section.apps:
        return AppsScreen(state: state);
      case Section.downloads:
        return DownloadsScreen(state: state);
      case Section.settings:
        return SettingsScreen(state: state);
      case Section.overview:
        return OverviewScreen(state: state);
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: NagaColors.canvas,
      body: ListenableBuilder(
        listenable: widget.state,
        builder: (context, _) {
          final state = widget.state;
          _opened.add(state.section);
          return Stack(
            children: [
              Column(
                children: [
                  Expanded(
                    child: Row(
                      children: [
                        Sidebar(state: state),
                        Expanded(
                          child: Stack(
                            children: [
                              for (final sec in Section.values)
                                if (_opened.contains(sec))
                                  Offstage(
                                    key: ValueKey(sec),
                                    offstage: sec != state.section,
                                    child: TickerMode(
                                      enabled: sec == state.section,
                                      child: _page(sec, state),
                                    ),
                                  ),
                            ],
                          ),
                        ),
                      ],
                    ),
                  ),
                  if (state.devMode) LogPanel(state: state),
                  if (state.devMode) StatusBar(state: state),
                ],
              ),
              if (state.job != null) RestoreProgress(state: state),
            ],
          );
        },
      ),
    );
  }
}
