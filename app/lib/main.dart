import 'package:flutter/material.dart';

import 'data/api_client.dart';
import 'data/demo_api_client.dart';
import 'data/http_api_client.dart';
import 'screens/consumers_screen.dart';
import 'screens/read_screen.dart';
import 'screens/runs_screen.dart';
import 'theme.dart';

/// Whether this build is the browser demonstration.
///
/// The published page is compiled with `--dart-define=DEMO=true` and runs
/// against [DemoApiClient]; every other build talks to the Go service. The
/// screens above this line are identical either way.
const bool isDemoBuild = bool.fromEnvironment('DEMO');

/// The client this build uses.
ApiClient defaultApiClient() => isDemoBuild ? DemoApiClient() : HttpApiClient();

void main() => runApp(CrossreadApp(client: defaultApiClient()));

/// The app: a file to read, the corpus it is read through, and the runs that
/// were kept.
class CrossreadApp extends StatelessWidget {
  const CrossreadApp({required this.client, super.key});

  final ApiClient client;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'crossread',
      debugShowCheckedModeBanner: false,
      theme: buildTheme(lightPalette),
      darkTheme: buildTheme(darkPalette),
      builder: (context, child) {
        final palette = Theme.of(context).brightness == Brightness.dark
            ? darkPalette
            : lightPalette;
        return AppTheme(
          palette: palette,
          child: child ?? const SizedBox.shrink(),
        );
      },
      home: HomePage(client: client),
    );
  }
}

/// The three screens, kept alive side by side so switching away from a
/// half-pasted file does not throw it away.
class HomePage extends StatefulWidget {
  const HomePage({required this.client, super.key});

  final ApiClient client;

  @override
  State<HomePage> createState() => _HomePageState();
}

class _HomePageState extends State<HomePage> {
  int _tab = 0;

  /// Bumped whenever the corpus is written to. The reading screen watches it
  /// and clears any report on screen, so a report is never left standing under
  /// rules that have since changed.
  int _corpusRevision = 0;

  /// Bumped whenever a run is kept, so the list reloads.
  int _runsRevision = 0;

  @override
  Widget build(BuildContext context) {
    final screens = <Widget>[
      ReadScreen(
        client: widget.client,
        corpusRevision: _corpusRevision,
        onRunSaved: () => setState(() => _runsRevision++),
      ),
      ConsumersScreen(
        client: widget.client,
        onChanged: () => setState(() => _corpusRevision++),
      ),
      RunsScreen(
        client: widget.client,
        runsRevision: _runsRevision,
      ),
    ];

    return Scaffold(
      body: SafeArea(child: IndexedStack(index: _tab, children: screens)),
      bottomNavigationBar: NavigationBar(
        selectedIndex: _tab,
        onDestinationSelected: (i) => setState(() => _tab = i),
        destinations: const <NavigationDestination>[
          NavigationDestination(
            icon: Icon(Icons.difference_outlined),
            selectedIcon: Icon(Icons.difference),
            label: 'Read a file',
          ),
          NavigationDestination(
            icon: Icon(Icons.rule_outlined),
            selectedIcon: Icon(Icons.rule),
            label: 'The corpus',
          ),
          NavigationDestination(
            icon: Icon(Icons.inventory_2_outlined),
            selectedIcon: Icon(Icons.inventory_2),
            label: 'Kept runs',
          ),
        ],
      ),
    );
  }
}
