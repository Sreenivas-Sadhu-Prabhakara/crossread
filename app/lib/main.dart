import 'package:flutter/material.dart';

import 'data/api_client.dart';
import 'data/demo_api_client.dart';
import 'data/http_api_client.dart';
import 'screens/jobs_screen.dart';
import 'screens/quote_screen.dart';
import 'screens/rate_card_screen.dart';
import 'theme.dart';

/// Whether this build is the browser demo.
///
/// The Pages build is compiled with `--dart-define=DEMO=true` and runs against
/// [DemoApiClient]; every other build talks to the Go service. The screens
/// above this line are identical either way.
const bool isDemoBuild = bool.fromEnvironment('DEMO');

/// The client this build uses.
ApiClient defaultApiClient() =>
    isDemoBuild ? DemoApiClient() : HttpApiClient();

void main() => runApp(JobPricingApp(client: defaultApiClient()));

/// The app: a rate card, a job to price against it, and the jobs already
/// priced.
class JobPricingApp extends StatelessWidget {
  const JobPricingApp({required this.client, super.key});

  final ApiClient client;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Job pricing',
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
/// half-filled form does not throw the form away.
class HomePage extends StatefulWidget {
  const HomePage({required this.client, super.key});

  final ApiClient client;

  @override
  State<HomePage> createState() => _HomePageState();
}

class _HomePageState extends State<HomePage> {
  int _tab = 0;

  /// Bumped whenever the rate card or a setting is written. The quote screen
  /// watches it and reloads, so a price is never quoted from a rate the
  /// shopkeeper has just changed.
  int _ratesRevision = 0;

  /// Bumped whenever a job is saved, so the job list reloads.
  int _jobsRevision = 0;

  @override
  Widget build(BuildContext context) {
    final screens = <Widget>[
      QuoteScreen(
        client: widget.client,
        ratesRevision: _ratesRevision,
        onJobSaved: () => setState(() => _jobsRevision++),
      ),
      RateCardScreen(
        client: widget.client,
        onChanged: () => setState(() => _ratesRevision++),
      ),
      JobsScreen(
        client: widget.client,
        jobsRevision: _jobsRevision,
      ),
    ];

    return Scaffold(
      body: SafeArea(
        child: IndexedStack(index: _tab, children: screens),
      ),
      bottomNavigationBar: NavigationBar(
        selectedIndex: _tab,
        onDestinationSelected: (i) => setState(() => _tab = i),
        destinations: const <NavigationDestination>[
          NavigationDestination(
            icon: Icon(Icons.calculate_outlined),
            selectedIcon: Icon(Icons.calculate),
            label: 'Price a job',
          ),
          NavigationDestination(
            icon: Icon(Icons.list_alt_outlined),
            selectedIcon: Icon(Icons.list_alt),
            label: 'Rate card',
          ),
          NavigationDestination(
            icon: Icon(Icons.receipt_long_outlined),
            selectedIcon: Icon(Icons.receipt_long),
            label: 'Saved jobs',
          ),
        ],
      ),
    );
  }
}
