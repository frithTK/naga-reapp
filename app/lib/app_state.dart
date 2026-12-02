import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:path/path.dart' as p;

import 'core/error_texts.dart';
import 'core/email_list.dart';
import 'core/models.dart';
import 'core/rpc_client.dart';

class AppState extends ChangeNotifier {
  AppState(this.rpc, {this.installPollInterval = const Duration(seconds: 1)}) {
    _eventSub = rpc.events.listen(_onEvent);
    _errSub = rpc.stderr.listen((line) {
      log('debug', line);
    });
  }

  final RpcClient rpc;
  final Duration installPollInterval;
  bool _disposed = false;
  late final StreamSubscription<RpcEvent> _eventSub;
  late final StreamSubscription<String> _errSub;

  Section section = Section.overview;
  AppsTab appsTab = AppsTab.phone;
  bool coreUp = false;
  CoreInfo core = CoreInfo();
  RpcError? bannerError;
  RpcError? _deviceListError;

  bool devMode = false;
  bool confirmInstall = false;

  List<Phone> phones = [];
  Phone? active;
  List<InstalledApp> installed = [];
  String phoneAppsNote = '';
  String installedFilter = '';
  bool devicesBusy = false;
  bool appsListBusy = false;
  Timer? _poll;
  DateTime? _lastDevicePoll;
  DateTime? _lastInstalledPoll;
  bool _devicePollInFlight = false;
  bool _sectionTouched = false;

  List<Slot> slots = [];
  AccountInfo account = AccountInfo();
  bool loginBusy = false;
  bool needs2FA = false;
  String loginStage = '';
  String emailDraft = '';
  List<String> emails = [];
  String probeLine = '';
  String purchasesNote = '';
  bool _probeBusy = false;
  bool useSlotPassword = true;
  String selectedSlot = '';

  List<CatalogApp> gone = [];
  final Map<String, CatalogApp> catalog = {};
  List<CatalogApp> storeHits = [];
  bool searchBusy = false;
  String searchQuery = '';
  int _searchRequest = 0;
  bool versionsBusy = false;
  CatalogApp? selectedApp;
  List<AppVersion> versions = [];
  AppVersion? recommended;
  bool pickBusy = false;
  String pickStep = '';

  List<DownloadItem> library = [];
  InstallJob? job;
  Completer<String>? _downloadWait;
  final List<RpcEvent> _earlyDownloads = [];
  Timer? _installPoll;
  final jobTick = ValueNotifier<int>(0);

  final List<LogEntry> logEntries = [];
  String logFilter = 'all';
  bool logOpen = false;

  bool get hasPhone => active != null;
  bool get hasAccount => account.loggedIn;
  bool get ready => hasPhone && hasAccount;

  Future<void> boot() async {
    try {
      await rpc.start();
      if (_disposed) return;
      coreUp = true;
      log('info', 'ядро запущено');
      await ping();
      await recoverInstallJobs();
      await loadGoneCatalog();
      await refreshSlots();
      await refreshAccount();
      await refreshDevices();
      await refreshLibrary();
      if (gone.isNotEmpty) {
        unawaited(_hydrateCatalog(const [], appIds: gone.map((a) => a.appId).where((id) => id > 0).toList()));
      }
      await _loadUiPrefs();
    } catch (e) {
      coreUp = false;
      _capture(e, banner: true);
    }
    if (_disposed) return;
    _poll ??= Timer.periodic(const Duration(seconds: 5), (_) {
      pollDevicesIfNeeded();
    });
    notifyListeners();
  }

  Future<void> ping() async {
    final r = await rpc.call('core.ping') as Map<String, dynamic>;
    final ip = r['ipatool'] as Map<String, dynamic>?;
    final io = r['ios'] as Map<String, dynamic>?;
    core = CoreInfo(
      version: r['version'] as String? ?? '',
      ipatool: ip?['version'] as String? ?? '',
      ios: io?['version'] as String? ?? '',
      ipaDir: r['ipa_dir'] as String? ?? '',
      logFile: r['log_file'] as String? ?? '',
      stateDir: r['state_dir'] as String? ?? '',
    );
    notifyListeners();
  }

  Future<void> loadGoneCatalog() async {
    try {
      final raw = await rootBundle.loadString('assets/catalog/apps.json');
      final list = jsonDecode(raw) as List;
      gone = [
        for (final e in list)
          CatalogApp.fromJson(e as Map<String, dynamic>),
      ];
    } catch (e) {
      log('error', 'не удалось прочитать каталог удалённых: $e');
    }
  }

  void setSection(Section s) {
    _sectionTouched = true;
    section = s;
    _saveUiPrefs();
    notifyListeners();
    if (s == Section.apps && appsTab == AppsTab.phone) {
      refreshInstalled();
    }
    if (s == Section.downloads) {
      refreshLibrary();
    }
  }

  void setAppsTab(AppsTab t) {
    appsTab = t;
    notifyListeners();
    if (t == AppsTab.phone) refreshInstalled();
  }

  void openApps(AppsTab t) {
    appsTab = t;
    section = Section.apps;
    _sectionTouched = true;
    _saveUiPrefs();
    notifyListeners();
    if (t == AppsTab.phone) refreshInstalled();
  }

  void setDevMode(bool v) {
    devMode = v;
    _saveUiPrefs();
    notifyListeners();
  }

  void setConfirmInstall(bool v) {
    confirmInstall = v;
    _saveUiPrefs();
    notifyListeners();
  }

  void setInstalledFilter(String v) {
    installedFilter = v;
    notifyListeners();
  }

  void pickSlot(String name) {
    selectedSlot = name;
    final found = slots.where((e) => e.name == name);
    if (found.isNotEmpty) emailDraft = found.first.email;
    notifyListeners();
  }

  void setUseSlotPassword(bool v) {
    useSlotPassword = v;
    notifyListeners();
  }

  void setLogOpen(bool v) {
    logOpen = v;
    notifyListeners();
  }

  void setLogFilter(String v) {
    logFilter = v;
    notifyListeners();
  }

  void clearBanner() {
    bannerError = null;
    notifyListeners();
  }

  Future<void> refreshDevices({bool quiet = false}) async {
    if (_devicePollInFlight) return;
    _devicePollInFlight = true;
    if (!quiet) {
      devicesBusy = true;
      notifyListeners();
    }
    var shouldNotify = !quiet;
    try {
      final r = await rpc.call('device.list') as Map<String, dynamic>;
      final list = (r['devices'] as List?) ?? [];
      final next = list.map((e) => Phone.fromJson(e as Map<String, dynamic>)).toList();
      final oldIds = (phones.map((p) => p.udid).toList()..sort()).join('|');
      final newIds = (next.map((p) => p.udid).toList()..sort()).join('|');
      final idsChanged = oldIds != newIds;
      final prevActiveUdid = active?.udid;
      final prevNetwork = active?.network ?? false;

      phones = next;
      if (_deviceListError != null && identical(bannerError, _deviceListError)) {
        bannerError = null;
        shouldNotify = true;
      }
      _deviceListError = null;
      if (active != null) {
        final still = phones.where((p) => p.udid == active!.udid).toList();
        active = still.isEmpty ? (phones.isEmpty ? null : phones.first) : still.first;
      } else if (phones.isNotEmpty) {
        active = phones.first;
      }
      final activeChanged = prevActiveUdid != active?.udid;
      if (activeChanged && active == null) {
        installed = [];
        phoneAppsNote = '';
        _lastInstalledPoll = null;
      }
      if ((active?.network ?? false) != prevNetwork) shouldNotify = true;
      _lastDevicePoll = DateTime.now();

      if (idsChanged || activeChanged || !quiet) {
        if (active != null && active!.udid.isNotEmpty) {
          await _loadPhoneExtras(active!);
          await refreshInstalled(quiet: quiet);
        }
        shouldNotify = true;
      } else if (active != null && active!.udid.isNotEmpty) {
        final before = active!;
        await _loadPhoneExtras(active!);
        if (_phoneChipChanged(before, active!)) shouldNotify = true;
        if (section == Section.apps && appsTab == AppsTab.phone) {
          final last = _lastInstalledPoll;
          if (last == null || DateTime.now().difference(last) >= const Duration(seconds: 30)) {
            await refreshInstalled(quiet: true);
          }
        }
      }
    } catch (e) {
      phones = [];
      active = null;
      installed = [];
      phoneAppsNote = '';
      _lastDevicePoll = DateTime.now();
      final error = e is RpcError
          ? (e.code == 'INSTALL_FAILED'
              ? RpcError(code: 'DEVICE_DISCOVERY_FAILED',
                  message: 'Не удалось проверить подключение iPhone.', raw: e.raw)
              : e)
          : RpcError(code: 'DEVICE_DISCOVERY_FAILED', message: 'Не удалось проверить подключение iPhone.');
      _deviceListError = error;
      _capture(error, banner: true);
      shouldNotify = true;
    } finally {
      if (!quiet) devicesBusy = false;
      _devicePollInFlight = false;
      if (shouldNotify) notifyListeners();
    }
  }

  bool _phoneChipChanged(Phone a, Phone b) =>
      a.batteryPercent != b.batteryPercent ||
      a.batteryCharging != b.batteryCharging ||
      a.diskFree != b.diskFree ||
      a.title != b.title;

  Future<void> pollDevicesIfNeeded() async {
    if (section != Section.overview && section != Section.apps) return;
    if (_devicePollInFlight) return;
    final last = _lastDevicePoll;
    if (last != null && DateTime.now().difference(last) < const Duration(seconds: 5)) {
      return;
    }
    await refreshDevices(quiet: true);
  }

  Future<void> selectPhone(Phone p) async {
    active = p;
    await _saveUiPrefs();
    await _loadPhoneExtras(p);
    await refreshInstalled();
    notifyListeners();
  }

  Future<void> _loadPhoneExtras(Phone p) async {
    try {
      final r = await rpc.call('device.info', {
        'udid': p.udid,
        'transport': p.network ? 'network' : 'usb',
      }) as Map<String, dynamic>;
      final extra = Phone.fromJson(r);
      if (active?.udid == p.udid && active?.network == p.network) {
        active = p.mergeExtras(extra);
        phones = [for (final x in phones) x.udid == p.udid ? active! : x];
      }
    } catch (_) {}
  }

  Future<void> refreshInstalled({bool quiet = false}) async {
    final p = active;
    if (p == null) return;
    if (!quiet) {
      appsListBusy = true;
      notifyListeners();
    }
    var changed = !quiet;
    try {
      final r = await rpc.call('device.apps', {
        'udid': p.udid,
        'transport': p.network ? 'network' : 'usb',
      }) as Map<String, dynamic>;
      final list = (r['apps'] as List?) ?? [];
      final next = list
          .map((e) => InstalledApp.fromJson(e as Map<String, dynamic>))
          .toList();
      if (_disposed || active?.udid != p.udid || active?.network != p.network) return;
      changed = !_installedSame(installed, next);
      installed = next;
      phoneAppsNote = '';
      _lastInstalledPoll = DateTime.now();
      final ids = installed
          .map((a) => a.bundleId)
          .where((b) => b.isNotEmpty)
          .toList();
      if (ids.isNotEmpty) {
        unawaited(_hydrateCatalog(ids));
      }
    } catch (e) {
      if (_disposed || active?.udid != p.udid || active?.network != p.network) return;
      if (p.network) {
        phoneAppsNote = 'Не удалось прочитать приложения по Wi-Fi. Проверьте соединение с iPhone или выберите USB для новой операции.';
        if (bannerError?.code == 'INSTALL_FAILED' ||
            bannerError?.code == 'INTERNAL') {
          bannerError = null;
        }
        installed = [];
      } else {
        phoneAppsNote = '';
        _capture(e, banner: true);
      }
      changed = true;
    } finally {
      if (!quiet) {
        appsListBusy = false;
        notifyListeners();
      } else if (changed) {
        notifyListeners();
      }
    }
  }

  Future<void> uninstallApp(CatalogApp app) async {
    final p = active;
    if (p == null || app.bundleId.isEmpty) return;
    try {
      await rpc.call('device.uninstall', {
        'udid': p.udid,
        'transport': p.network ? 'network' : 'usb',
        'bundle_id': app.bundleId,
      });
      await refreshInstalled();
    } catch (e) {
      _capture(e, banner: true);
    }
  }

  bool _installedSame(List<InstalledApp> a, List<InstalledApp> b) {
    if (a.length != b.length) return false;
    for (var i = 0; i < a.length; i++) {
      if (a[i].bundleId != b[i].bundleId || a[i].version != b[i].version) {
        return false;
      }
    }
    return true;
  }

  Future<void> _hydrateCatalog(List<String> bundleIds, {List<int> appIds = const []}) async {
    try {
      final r = await rpc.call('catalog.apps', {
        'bundle_ids': bundleIds,
        'app_ids': appIds,
        'country': account.country.isEmpty ? 'US' : account.country,
      }) as Map<String, dynamic>;
      final list = (r['apps'] as List?) ?? [];
      final byId = <int, CatalogApp>{};
      for (final e in list) {
        final a = CatalogApp.fromJson(e as Map<String, dynamic>);
        if (a.bundleId.isNotEmpty) catalog[a.bundleId] = a;
        if (a.appId > 0) byId[a.appId] = a;
      }
      gone = gone.map((app) {
        final meta = byId[app.appId];
        if (meta == null) return app;
        return app.copyWith(
          iconPath: meta.iconPath,
          artworkUrl: meta.artworkUrl,
          bundleId: app.bundleId.isEmpty ? meta.bundleId : app.bundleId,
        );
      }).toList();
      notifyListeners();
    } catch (_) {}
  }

  Future<void> refreshSlots() async {
    try {
      final r = await rpc.call('auth.slots') as Map<String, dynamic>;
      final list = (r['slots'] as List?) ?? [];
      slots = [
        for (final e in list)
          Slot(
            name: (e as Map)['name'] as String? ?? '',
            email: e['email'] as String? ?? '',
          ),
      ];
      if (slots.isNotEmpty && selectedSlot.isEmpty) {
        selectedSlot = slots.first.name;
        emailDraft = slots.first.email;
      }
    } catch (e) {
      _capture(e);
    }
  }

  Future<void> refreshAccount() async {
    try {
      final r = await rpc.call('auth.status');
      account = AccountInfo.fromJson(r as Map<String, dynamic>?);
    } catch (e) {
      _capture(e);
    }
    notifyListeners();
  }

  Future<void> loadPurchases() async {
    try {
      final r = await rpc.call('account.purchases');
      final map = r as Map<String, dynamic>?;
      purchasesNote = map?['message'] as String? ?? '';
    } catch (e) {
      purchasesNote = 'список не отдан';
    }
    notifyListeners();
  }

  Future<void> probeAccount() async {
    if (_probeBusy) return;
    _probeBusy = true;
    probeLine = 'проверяем';
    notifyListeners();
    try {
      final r = await rpc.call('auth.probe');
      account = AccountInfo.fromJson(r as Map<String, dynamic>?);
      final country = account.country.trim();
      probeLine = country.isEmpty ? 'связь есть' : 'связь есть, витрина $country';
      log('info', 'связь с Apple подтверждена');
    } catch (e) {
      probeLine = e is RpcError ? e.message : '$e';
      _capture(e, banner: true);
    } finally {
      _probeBusy = false;
      notifyListeners();
    }
  }

  bool get _downloadBlocksLogin {
    final j = job;
    if (j == null) return false;
    return !j.canLeave;
  }

  Future<bool> login(String password) async {
    if (loginBusy) return false;
    if (_downloadBlocksLogin) {
      bannerError = RpcError(code: 'INTERNAL', message: 'дождитесь загрузки');
      notifyListeners();
      return false;
    }
    if (account.loggedIn) {
      await logout();
    }
    loginBusy = true;
    needs2FA = false;
    bannerError = null;
    loginStage = 'тянем библиотеки подписи Apple, это нормально';
    notifyListeners();
    try {
      final params = <String, dynamic>{
        'email': emailDraft,
        'use_slot_password': devMode && useSlotPassword,
      };
      if (devMode && selectedSlot.isNotEmpty) params['slot'] = selectedSlot;
      if (!devMode || !useSlotPassword) params['password'] = password;
      final r = await rpc.call('auth.login', params) as Map<String, dynamic>;
      if (r['state'] == 'needs_2fa') {
        needs2FA = true;
        bannerError = null;
        loginStage = 'Apple отклонила вход. Если пришёл код — введите его; если кода нет — проверьте пароль.';
        return false;
      }
      needs2FA = false;
      bannerError = null;
      await refreshAccount();
      emails = rememberEmail(emails, emailDraft);
      await _saveUiPrefs();
      loginStage = '';
      return true;
    } on RpcError catch (e) {
      if (e.code == 'NEEDS_2FA') {
        needs2FA = true;
        bannerError = null;
        loginStage = e.message;
        return false;
      }
      loginStage = '';
      _capture(e, banner: true);
      return false;
    } catch (e) {
      loginStage = '';
      _capture(e, banner: true);
      return false;
    } finally {
      loginBusy = false;
      notifyListeners();
    }
  }

  Future<bool> submitCode(String code) async {
    if (loginBusy) return false;
    loginBusy = true;
    bannerError = null;
    notifyListeners();
    try {
      final r = await rpc.call('auth.submitCode', {'code': code});
      account = AccountInfo.fromJson(r as Map<String, dynamic>?);
      needs2FA = false;
      bannerError = null;
      emails = rememberEmail(
        emails,
        account.email.isNotEmpty ? account.email : emailDraft,
      );
      await _saveUiPrefs();
      loginStage = '';
      return true;
    } on RpcError catch (e) {
      if (e.code == 'NEEDS_2FA') {
        needs2FA = true;
        loginStage = e.message;
      } else {
        loginStage = '';
        _capture(e, banner: true);
      }
      return false;
    } catch (e) {
      loginStage = '';
      _capture(e, banner: true);
      return false;
    } finally {
      loginBusy = false;
      notifyListeners();
    }
  }

  Future<void> cancelLogin() async {
    try {
      await rpc.call('auth.cancelLogin');
    } catch (e) {
      _capture(e);
    }
    needs2FA = false;
    loginBusy = false;
    loginStage = '';
    notifyListeners();
  }

  Future<void> logout() async {
    try {
      await rpc.call('auth.logout');
      account = AccountInfo();
    } catch (e) {
      _capture(e);
    }
    notifyListeners();
  }

  String? parseQueryId(String query) {
    final q = query.trim();
    final link = RegExp(r'id(\d{5,})').firstMatch(q);
    if (link != null) return link.group(1);
    if (RegExp(r'^\d{5,}$').hasMatch(q)) return q;
    return null;
  }

  Future<void> lookup(String query) async {
    final id = parseQueryId(query);
    final q = id ?? query.trim();
    if (q.isEmpty) return;
    final request = ++_searchRequest;
    final name = q.toLowerCase();
    final local = gone.where((a) {
      if (a.appId <= 0) return false;
      if (id != null) return '${a.appId}' == id;
      return a.name.toLowerCase().contains(name) ||
          a.original.toLowerCase().contains(name) ||
          a.bundleId.toLowerCase().contains(name);
    }).toList();
    searchQuery = q;
    storeHits = local;
    bannerError = null;
    searchBusy = true;
    appsTab = AppsTab.store;
    notifyListeners();
    try {
      final r = await rpc.call('app.lookup', {'query': q}) as Map<String, dynamic>;
      if (_disposed || request != _searchRequest) return;
      final list = (r['results'] as List?) ?? [];
      final hits = {for (final a in local) a.appId: a};
      for (final e in list) {
        final app = AppHit.fromJson(e as Map<String, dynamic>).toCatalog();
        if (app.appId > 0) hits[app.appId] = app;
      }
      storeHits = hits.values.toList();
    } catch (e) {
      if (_disposed || request != _searchRequest) return;
      _capture(e, banner: true);
    } finally {
      if (!_disposed && request == _searchRequest) {
        searchBusy = false;
        notifyListeners();
      }
    }
  }

  Future<List<AppVersion>> loadVersions(CatalogApp app) async {
    selectedApp = app;
    versionsBusy = true;
    versions = [];
    recommended = null;
    pickStep = '';
    notifyListeners();
    try {
      bannerError = null;
      final r = await rpc.call('app.versions', {
        'app_id': app.appId,
      }) as Map<String, dynamic>;
      final list = (r['versions'] as List?) ?? [];
      versions = list
          .map((e) => AppVersion.fromJson(e as Map<String, dynamic>))
          .toList();
      return versions;
    } catch (e) {
      _capture(e);
      rethrow;
    } finally {
      versionsBusy = false;
      notifyListeners();
    }
  }

  Future<void> pickCompat(
    CatalogApp app, {
    String? beforeVersionId,
    Phone? target,
  }) async {
    pickBusy = true;
    pickStep = '';
    notifyListeners();
    try {
      final r = await rpc.call('app.pickCompat', {
        'app_id': app.appId,
        'device_os': (target ?? active)?.productVersion ?? '',
        'before_version_id': ?beforeVersionId,
      }) as Map<String, dynamic>;
      final id = '${r['version_id'] ?? ''}';
      AppVersion? found;
      for (final v in versions) {
        if (v.externalVersionId == id) {
          found = v;
          break;
        }
      }
      found ??= AppVersion(
        index: 0,
        externalVersionId: id,
        versionString: r['bundle_short_version'] as String? ?? '',
      );
      found.metaLabel = r['bundle_short_version'] as String? ?? found.metaLabel;
      found.minimumOs = r['minimum_os'] as String? ?? found.minimumOs;
      found.metaLoaded =
          found.minimumOs.isNotEmpty || found.metaLabel.isNotEmpty;
      recommended = found;
      if (!found.metaLoaded) {
        await loadMeta(found);
      }
    } catch (e) {
      recommended = null;
    } finally {
      pickBusy = false;
      notifyListeners();
    }
  }

  Future<void> loadMeta(AppVersion v) async {
    final app = selectedApp;
    if (app == null || v.metaLoaded) return;
    try {
      final r = await rpc.call('app.versionMeta', {
        'app_id': app.appId,
        'version_id': v.externalVersionId,
      }) as Map<String, dynamic>;
      v.metaLabel = r['bundle_short_version'] as String? ?? v.metaLabel;
      v.releaseDate = r['release_date'] as String? ?? '';
      v.minimumOs = r['minimum_os_version'] as String? ?? '';
      v.metaLoaded = true;
      await refreshFits();
    } catch (e) {
      v.metaLoaded = true;
      notifyListeners();
    }
  }

  Future<void> refreshFits() async {
    final phone = active;
    final app = selectedApp;
    if (phone == null || phone.udid.isEmpty || app == null) return;
    final ids = versions.where((v) => v.metaLoaded && v.externalVersionId.isNotEmpty).map((v) => v.externalVersionId).toList();
    if (ids.isEmpty) return;
    try {
      final r = await rpc.call('app.fit', {
        'udid': phone.udid,
        'transport': phone.network ? 'network' : 'usb',
        'app_id': app.appId,
        'version_ids': ids,
      }) as Map<String, dynamic>;
      final rows = (r['results'] as List?) ?? [];
      for (final row in rows) {
        if (row is! Map) continue;
        final id = '${row['version_id'] ?? ''}';
        final reason = row['reason'] as String? ?? '';
        for (final v in versions) {
          if (v.externalVersionId == id) v.fitReason = reason;
        }
      }
    } catch (_) {}
    notifyListeners();
  }

  Future<void> refreshLibrary() async {
    try {
      final r = await rpc.call('downloads.list') as Map<String, dynamic>;
      final list = (r['items'] as List?) ?? [];
      library = list.map((e) => DownloadItem.fromJson(e as Map<String, dynamic>)).toList();
      for (final item in library) {
        if (item.bundleId.isNotEmpty) {
          final meta = catalog[item.bundleId];
          catalog[item.bundleId] = CatalogApp(
            name: item.title, appId: item.appId, bundleId: item.bundleId,
            version: item.version, iconPath: item.iconPath ?? meta?.iconPath,
            artworkUrl: meta?.artworkUrl,
          );
        }
      }
      gone = gone.map((app) {
        for (final item in library) {
          if (app.appId > 0 && app.appId == item.appId) {
            return app.copyWith(iconPath: item.iconPath);
          }
        }
        return app;
      }).toList();
      if (core.ipaDir.isEmpty) {
        core = CoreInfo(
          version: core.version,
          ipatool: core.ipatool,
          ios: core.ios,
          ipaDir: r['dir'] as String? ?? core.ipaDir,
          logFile: core.logFile,
          stateDir: core.stateDir,
        );
      }
    } catch (e) {
      _capture(e);
    }
    notifyListeners();
  }

  Future<void> removeDownload(DownloadItem item) async {
    try {
      await rpc.call('downloads.remove', {'path': item.path});
      await refreshLibrary();
    } catch (e) {
      _capture(e, banner: true);
    }
  }

  DownloadItem? findInLibrary({int appId = 0, String versionId = ''}) {
    for (final i in library) {
      if (appId != 0 && i.appId == appId && (versionId.isEmpty || i.versionId == versionId)) {
        return i;
      }
    }
    return null;
  }

  bool _owns(InstallJob j) => !_disposed && identical(job, j);

  InstallJob? _createJob(
    CatalogApp app,
    AppVersion version,
    Phone? phone, {
    DownloadItem? source,
  }) {
    if (job != null && !job!.canLeave) return null;
    _installPoll?.cancel();
    final j = InstallJob(
      app: app,
      version: version,
      phone: phone,
      source: source,
    );
    j.path = source?.path;
    j.updating = phone?.udid == active?.udid && _isUpdating(app);
    selectedApp = app;
    job = j;
    notifyListeners();
    return j;
  }

  Future<void> restore(
    CatalogApp app,
    AppVersion version, {
    Phone? target,
  }) async {
    final existing = findInLibrary(
      appId: app.appId,
      versionId: version.externalVersionId,
    );
    final j = _createJob(app, version, target ?? active, source: existing);
    if (j == null) return;
    try {
      if (j.phone == null) {
        throw RpcError(code: 'DEVICE_NOT_FOUND', message: 'выберите телефон');
      }
      final path = existing?.path ?? await _downloadFor(j);
      if (!_owns(j)) return;
      j.path = path;
      if (j.cancelling) {
        throw RpcError(code: 'CANCELLED', message: 'операция отменена');
      }
      await _installFile(j);
    } catch (e) {
      _failJob(j, e);
    }
  }

  Future<String> _downloadFor(InstallJob j) async {
    final wait = Completer<String>();
    _downloadWait = wait;
    _earlyDownloads.clear();
    j.message = 'Скачиваем пакет…';
    final v = j.version;
    final expect = v.metaLabel.isNotEmpty ? v.metaLabel : v.versionString;
    final params = <String, dynamic>{
      'app_id': j.app.appId,
      'version_id': v.externalVersionId,
      if (expect.isNotEmpty) 'expect_version': expect,
    };
    final started = rpc.call('download.start', params).then((r) async {
      if (!_owns(j)) return;
      j.downloadJobId = (r as Map<String, dynamic>)['job_id'] as String? ?? '';
      if (j.downloadJobId.isEmpty) {
        throw RpcError(code: 'INTERNAL', message: 'нет ID загрузки');
      }
      final events = List<RpcEvent>.of(_earlyDownloads);
      _earlyDownloads.clear();
      for (final e in events) {
        _onEvent(e);
      }
      if (j.cancelling) {
        await rpc.call('download.cancel', {'job_id': j.downloadJobId});
      }
    });
    try {
      final results = await Future.wait<dynamic>([
        started,
        wait.future.timeout(const Duration(minutes: 30)),
      ], eagerError: true);
      return results[1] as String;
    } finally {
      if (!wait.isCompleted) {
        wait.completeError(
          RpcError(code: 'CANCELLED', message: 'загрузка прервана'),
        );
      }
      if (identical(_downloadWait, wait)) {
        _downloadWait = null;
        _earlyDownloads.clear();
      }
    }
  }

  void _failJob(InstallJob j, Object e) {
    if (!_owns(j)) return;
    j.stage = e is RpcError && e.code == 'CANCELLED'
        ? JobStage.cancelled
        : JobStage.failed;
    j.interrupted =
        j.downloadJobId.isNotEmpty &&
        j.installJobId.isEmpty &&
        !(e is RpcError &&
            const {
              'APP_NOT_OWNED',
              'OWNED_BUT_NOT_SERVED',
              'CANCELLED',
            }.contains(e.code));
    j.error = e is RpcError
        ? RpcErrorRef(
            code: e.code,
            message: e.message,
            raw: e.raw,
            hint: e.hint,
          )
        : RpcErrorRef(code: 'INTERNAL', message: '$e');
    _capture(e);
    notifyListeners();
  }

  Map<String, dynamic> _installParams(InstallJob j) => {
    'job_id': j.installJobId,
    'udid': j.phone!.udid,
    'transport': j.transport,
    'ipa_path': j.path!,
    'bundle_id': j.app.bundleId,
  };

  Future<void> _installFile(InstallJob j) async {
    if (j.phone == null) {
      throw RpcError(code: 'DEVICE_NOT_FOUND', message: 'выберите телефон');
    }
    if (j.path == null || j.path!.isEmpty) {
      throw RpcError(code: 'INVALID_PATH', message: 'пакет не выбран');
    }
    j.installJobId = List.generate(
      16,
      (_) => Random.secure().nextInt(256),
    ).map((b) => b.toRadixString(16).padLeft(2, '0')).join();
    await _beginInstall(j);
  }

  Future<void> _beginInstall(InstallJob j) async {
    j.beginPending = true;
    j.stage = JobStage.installing;
    j.message = 'Готовим установку на выбранный iPhone';
    notifyListeners();
    try {
      final r = await rpc.call('install.begin', _installParams(j));
      if (_owns(j)) {
        _applyInstallStatus(j, r as Map<String, dynamic>, authoritative: true);
      }
    } catch (e) {
      if (!_owns(j)) return;
      // A missing acknowledgement does not establish whether Begin was accepted.
      if (e is RpcError &&
          !const {'RPC_TIMEOUT', 'CORE_EXITED', 'INTERNAL'}.contains(e.code)) {
        _failJob(j, e);
      } else {
        _unknownInstall(j);
        await _checkInstall(j);
      }
    } finally {
      j.beginPending = false;
      if (_owns(j)) {
        if (!j.terminal) _watchInstall(j);
        if (j.cancelling && !j.terminal) unawaited(cancelInstall());
        notifyListeners();
      }
    }
  }

  void _unknownInstall(InstallJob j) {
    if (j.installStatus?.terminal == true) return;
    j.stage = JobStage.interrupted;
    j.message = 'Результат установки пока неизвестен';
    j.reconciled = false;
    _installPoll?.cancel();
    notifyListeners();
  }

  void _watchInstall(InstallJob j) {
    _installPoll?.cancel();
    _installPoll = Timer.periodic(installPollInterval, (_) {
      if (_owns(j) && !j.terminal && !j.checkingStatus) {
        unawaited(_checkInstall(j));
      }
    });
  }

  Future<void> _checkInstall(InstallJob j) async {
    if (!_owns(j) || j.checkingStatus || j.installJobId.isEmpty) return;
    j.checkingStatus = true;
    try {
      final r = await rpc.call('install.status', {'job_id': j.installJobId});
      if (!_owns(j)) return;
      _applyInstallStatus(j, r as Map<String, dynamic>, authoritative: true);
      if (!j.terminal) {
        _watchInstall(j);
        if (j.cancelling &&
            j.installStatus?.cancelRequested != true &&
            !j.beginPending) {
          unawaited(cancelInstall());
        }
      }
    } catch (e) {
      if (!_owns(j)) return;
      _unknownInstall(j);
      j.requestMissing = e is RpcError && e.code == 'INSTALL_JOB_NOT_FOUND';
      _capture(e);
    } finally {
      j.checkingStatus = false;
      if (_owns(j)) notifyListeners();
    }
  }

  void _applyInstallStatus(
    InstallJob j,
    Map<String, dynamic> data, {
    bool authoritative = false,
  }) {
    final s = InstallStatus.fromJson(data);
    if (s.jobId != j.installJobId || s.generation.isEmpty || s.revision < 1) {
      return;
    }
    final old = j.installStatus;
    if (old != null) {
      if (s.generation != old.generation && !authoritative) return;
      if (s.generation == old.generation && s.revision <= old.revision) {
        // The same status can restore the display after a transport timeout.
        if (!(authoritative &&
            s.revision == old.revision &&
            j.stage == JobStage.interrupted &&
            !s.terminal)) {
          return;
        }
      }
      if (s.generation == old.generation && old.terminal && !s.terminal) return;
    }
    final wasDone = j.stage == JobStage.done;
    j.installStatus = s;
    j.requestMissing = false;
    j.cancelling = j.cancelling || s.cancelRequested;
    j.error = s.error;
    j.reconciled = s.durable && (s.observation != null || s.effect == 'none');
    j.stage = switch (s.stage) {
      'done' => s.confirmed ? JobStage.done : JobStage.interrupted,
      'failed' => JobStage.failed,
      'cancelled' => JobStage.cancelled,
      'interrupted' => JobStage.interrupted,
      _ => JobStage.installing,
    };
    j.message = switch (s.stage) {
      'created' || 'preparing' => 'Готовим пакет к установке',
      'checking' => 'Проверяем пакет',
      'connecting' => 'Подключаемся к выбранному iPhone',
      'installing' => 'Передаём и устанавливаем пакет на iPhone',
      'verifying' => 'Проверяем результат установки',
      'done' =>
        s.confirmed
            ? 'Установка завершена'
            : 'Результат установки не подтверждён',
      'cancelled' => 'Установка отменена до отправки команды',
      'interrupted' => 'Результат установки не подтверждён',
      _ => s.error?.message ?? 'Установка не выполнена',
    };
    if (j.cancelling && !j.terminal) {
      j.message = 'Запрашиваем остановку установки…';
    }
    if (j.terminal) _installPoll?.cancel();
    if (!wasDone && j.stage == JobStage.done) {
      log('info', 'установка завершена');
      unawaited(refreshLibrary());
      if (active?.udid == j.phone?.udid) unawaited(refreshInstalled());
    }
    jobTick.value++;
    notifyListeners();
  }

  Future<void> cancelInstall() async {
    final j = job;
    if (j == null || j.installJobId.isEmpty || j.terminal || j.cancelInFlight) {
      return;
    }
    j.cancelling = true;
    j.message = 'Запрашиваем остановку установки…';
    notifyListeners();
    if (j.beginPending) return;
    j.cancelInFlight = true;
    try {
      final r = await rpc.call('install.cancel', {'job_id': j.installJobId});
      if (_owns(j)) {
        _applyInstallStatus(j, r as Map<String, dynamic>, authoritative: true);
      }
    } catch (e) {
      if (_owns(j)) {
        _capture(e);
        await _checkInstall(j);
      }
    } finally {
      j.cancelInFlight = false;
    }
  }

  Future<void> checkInstallResult() async {
    final j = job;
    if (j == null || j.installJobId.isEmpty || j.checkingStatus || j.recovering) {
      return;
    }
    j.recovering = true;
    notifyListeners();
    try {
      if (!rpc.isConnected) {
        await rpc.start();
        if (!_owns(j)) return;
        coreUp = true;
        account = AccountInfo();
        unawaited(refreshAccount());
      }
      await _checkInstall(j);
      if (!_owns(j) ||
          j.stage != JobStage.interrupted ||
          j.installStatus?.stage != 'interrupted') {
        return;
      }
      j.checkingStatus = true;
      notifyListeners();
      final r = await rpc.call('install.reconcile', {'job_id': j.installJobId});
      if (_owns(j)) {
        _applyInstallStatus(j, r as Map<String, dynamic>, authoritative: true);
      }
    } catch (e) {
      if (_owns(j)) _capture(e, banner: true);
    } finally {
      j.checkingStatus = false;
      j.recovering = false;
      if (_owns(j)) notifyListeners();
    }
  }

  Future<void> repeatInstallRequest() async {
    final j = job;
    if (j == null ||
        j.recovered ||
        !j.requestMissing ||
        j.beginPending ||
        j.checkingStatus ||
        j.recovering) {
      return;
    }
    // Explicit retry of a lost acknowledgement uses exactly the original ID and params.
    await _beginInstall(j);
  }

  Future<void> recoverInstallJobs() async {
    if (_disposed || job != null) return;
    try {
      final r = await rpc.call('install.list') as Map<String, dynamic>;
      if (_disposed || job != null) return;
      final rows = ((r['jobs'] as List?) ?? []).whereType<Map>();
      for (final row in rows) {
        final data = Map<String, dynamic>.from(row);
        final s = InstallStatus.fromJson(data);
        if (s.jobId.isEmpty || s.generation.isEmpty || s.revision < 1) continue;
        final needsCheck =
            s.stage == 'interrupted' &&
            s.effect != 'none' &&
            s.observation == null;
        if (s.terminal && !needsCheck) continue;
        final j = InstallJob(
          app: CatalogApp(
            name: 'Незавершённая установка',
            bundleId: '',
            appId: 0,
          ),
          version: AppVersion(index: 0, externalVersionId: ''),
          recovered: true,
        );
        j.installJobId = s.jobId;
        job = j;
        _applyInstallStatus(j, data, authoritative: true);
        if (!j.terminal) _watchInstall(j);
        break;
      }
    } catch (e) {
      if (!_disposed) _capture(e);
    }
  }

  Future<bool> claimLicense(CatalogApp app) async {
    if (!app.priceKnown || app.price != 0 || app.bundleId.isEmpty) return false;
    try {
      bannerError = null;
      await rpc.call('app.claimLicense', {
        'app_id': app.appId,
        'bundle_id': app.bundleId,
        'price': app.price,
        'price_known': app.priceKnown,
      });
      return true;
    } catch (e) {
      _capture(e, banner: true);
      return false;
    }
  }

  Future<void> importIpa(String path) async {
    try {
      bannerError = null;
      await rpc.call('downloads.import', {'path': path});
      await refreshLibrary();
    } catch (e) {
      _capture(e, banner: true);
    }
    notifyListeners();
  }

  Future<CatalogApp?> restoreFromLibrary(
    DownloadItem item, {
    Future<bool> Function(String message)? confirm,
  }) async {
    final phone = active;
    if (job != null && !job!.canLeave) return null;
    final saved = item.email.trim();
    final current = account.email.trim();
    if (saved.isNotEmpty &&
        (current.isEmpty || saved.toLowerCase() != current.toLowerCase())) {
      bannerError = RpcError(
        code: 'ACCOUNT_MISMATCH_LIBRARY',
        message: 'скачано другим Apple ID, скачать заново',
      );
      notifyListeners();
      if (item.appId > 0) {
        return CatalogApp(
          name: item.title,
          bundleId: item.bundleId,
          appId: item.appId,
          version: item.version,
          iconPath: item.iconPath,
        );
      }
      return null;
    }
    await _restoreLibraryFile(item, phone, confirm: confirm);
    return null;
  }

  Future<void> _restoreLibraryFile(
    DownloadItem item,
    Phone? phone, {
    Future<bool> Function(String message)? confirm,
  }) async {
    final app = CatalogApp(
      name: item.title,
      bundleId: item.bundleId,
      appId: item.appId,
      version: item.version,
      iconPath: item.iconPath,
    );
    final v = AppVersion(
      index: 0,
      externalVersionId: item.versionId,
      versionString: item.version,
    );
    final j = _createJob(app, v, phone, source: item);
    if (j == null) return;
    j.stage = JobStage.verifying;
    j.message = 'Проверяем выбранный пакет';
    notifyListeners();
    try {
      if (phone == null) {
        throw RpcError(code: 'DEVICE_NOT_FOUND', message: 'выберите телефон');
      }
      if (item.path.isEmpty) {
        throw RpcError(code: 'INVALID_PATH', message: 'пакет не выбран');
      }
      if (confirm != null) {
        final info = await rpc.call('downloads.inspect', {
          'path': item.path,
        }) as Map<String, dynamic>;
        if (!_owns(j)) return;
        if (info['has_sinf'] != true) {
          final ok = await confirm(
            'В пакете нет лицензии App Store. Он может не установиться или не запуститься. Продолжить?',
          );
          if (!_owns(j)) return;
          if (!ok) {
            dismissPreflight(j);
            return;
          }
        }
        final bundle = info['bundle_id'] as String? ?? item.bundleId;
        if (bundle.isNotEmpty) {
          var listFailed = false;
          var same = false;
          try {
            final r = await rpc.call('device.apps', {
              'udid': phone.udid,
              'transport': j.transport,
            }) as Map<String, dynamic>;
            final list = (r['apps'] as List?) ?? [];
            final next = list
                .map((e) => InstalledApp.fromJson(e as Map<String, dynamic>))
                .toList();
            if (active?.udid == phone.udid) installed = next;
            same = next.any(
              (a) => a.bundleId.isNotEmpty && a.bundleId == bundle,
            );
          } catch (e) {
            listFailed = true;
            _capture(e, banner: true);
          }
          if (same || listFailed) {
            final ok = await confirm(
              'поставится заново, данные могут пропасть',
            );
            if (!_owns(j)) return;
            if (!ok) {
              dismissPreflight(j);
              return;
            }
          }
        }
      }
      if (!_owns(j)) return;
      final r = await rpc.call('app.fit', {
        'udid': phone.udid,
        'transport': j.transport,
        'ipa_path': item.path,
      }) as Map<String, dynamic>;
      if (!_owns(j)) return;
      final reason = r['reason'] as String? ?? '';
      if (reason.isNotEmpty) {
        throw RpcError(code: 'INCOMPATIBLE_OS', message: reason);
      }
      await _installFile(j);
    } catch (e) {
      _failJob(j, e);
    }
  }

  void dismissPreflight(InstallJob j) {
    if (!_owns(j) || j.installJobId.isNotEmpty) return;
    job = null;
    notifyListeners();
  }

  Future<void> tryOlderVersion() async {
    final j = job;
    if (j == null || !j.canLeave || j.app.appId == 0) return;
    final app = j.app;
    final before = j.version.externalVersionId;
    job = null;
    notifyListeners();
    try {
      if (versions.isEmpty) {
        await loadVersions(app);
      }
      await pickCompat(app, beforeVersionId: before, target: j.phone);
      final next = recommended;
      if (next == null ||
          next.externalVersionId.isEmpty ||
          next.externalVersionId == before) {
        job = InstallJob(app: app, version: j.version, phone: j.phone);
        job!.stage = JobStage.failed;
        job!.error = RpcErrorRef(
          code: 'INCOMPATIBLE_OS',
          message: 'Более старой версии в списке нет',
        );
        notifyListeners();
        return;
      }
      await restore(app, next, target: j.phone);
    } catch (e) {
      _capture(e);
      job = InstallJob(app: app, version: j.version, phone: j.phone);
      job!.stage = JobStage.failed;
      if (e is RpcError) {
        job!.error = RpcErrorRef(
          code: e.code,
          message: e.message,
          raw: e.raw,
          hint: e.hint,
        );
      } else {
        job!.error = RpcErrorRef(code: 'INTERNAL', message: '$e');
      }
      notifyListeners();
    }
  }

  Future<void> cancelDownload() async {
    final j = job;
    if (j == null || j.installJobId.isNotEmpty) return;
    j.cancelling = true;
    notifyListeners();
    try {
      final id = j.downloadJobId;
      if (id.isNotEmpty) {
        await rpc.call('download.cancel', {'job_id': id});
      }
      if (j.interrupted) {
        if (_owns(j)) job = null;
      }
    } catch (e) {
      _capture(e);
    } finally {
      notifyListeners();
    }
  }

  Future<void> pauseDownload() async {
    final j = job;
    if (j == null || j.downloadJobId.isEmpty || j.installJobId.isNotEmpty) {
      return;
    }
    try {
      await rpc.call('download.pause', {'job_id': j.downloadJobId});
    } catch (e) {
      _capture(e);
    }
  }

  Future<void> resumeDownload() async {
    final j = job;
    if (j == null || j.downloadJobId.isEmpty || j.installJobId.isNotEmpty) {
      return;
    }
    try {
      await rpc.call('download.resume', {'job_id': j.downloadJobId});
    } catch (e) {
      _capture(e);
    }
  }

  void dismissJob() {
    if (job != null && !job!.canLeave) return;
    final recovered = job?.recovered == true;
    _installPoll?.cancel();
    job = null;
    notifyListeners();
    if (recovered) unawaited(recoverInstallJobs());
  }

  Future<void> retryJob() async {
    final j = job;
    if (j == null ||
        j.recovered ||
        !j.canLeave ||
        j.beginPending ||
        j.checkingStatus ||
        j.recovering) {
      return;
    }
    job = null;
    notifyListeners();
    if (j.source != null) {
      await _restoreLibraryFile(j.source!, j.phone);
    } else {
      await restore(j.app, j.version, target: j.phone);
    }
  }

  Future<void> fixDeviceStack() async {
    try {
      await Process.run('systemctl', ['start', 'usbmuxd']);
    } catch (_) {}
    await refreshDevices();
  }

  Future<void> openFolder(String path) async {
    if (path.isEmpty) return;
    try {
      await Process.run('xdg-open', [path]);
    } catch (e) {
      _capture(e);
    }
  }

  void _onEvent(RpcEvent e) {
    if (_disposed) return;
    if (e.name.startsWith('download.')) {
      final j = job;
      if (j == null || _downloadWait == null || j.installJobId.isNotEmpty) {
        return;
      }
      if (j.downloadJobId.isEmpty) {
        if (_earlyDownloads.length == 64) {
          final progress = _earlyDownloads.indexWhere(
            (e) => e.name == 'download.progress',
          );
          _earlyDownloads.removeAt(progress < 0 ? 0 : progress);
        }
        _earlyDownloads.add(e);
        return;
      }
      if ((e.params['job'] ?? e.params['job_id']) != j.downloadJobId) return;
    }
    switch (e.name) {
      case 'auth.needs_2fa':
        needs2FA = true;
        loginStage = e.params['message'] as String? ?? loginStage;
        loginBusy = false;
        break;
      case 'auth.stage':
        loginStage = e.params['message'] as String? ?? '';
        break;
      case 'download.stage':
        if (job != null) {
          final stage = e.params['stage'] as String? ?? '';
          if (stage == 'size') {
            job!.total = (e.params['total'] as num?)?.toInt() ?? job!.total;
          }
          if (e.params['path'] is String) {
            job!.path = e.params['path'] as String;
          }
          job!.message = _humanDownloadStage(stage);
        }
        break;
      case 'download.paused':
        if (job != null) {
          job!.paused = true;
          job!.message = 'Пауза';
          jobTick.value++;
        }
        break;
      case 'download.resumed':
        if (job != null) {
          job!.paused = false;
          job!.message = 'Скачиваем пакет';
          jobTick.value++;
        }
        break;
      case 'pick.progress':
        final step = e.params['step'];
        pickStep = step == null ? '' : 'Шаг $step';
        notifyListeners();
        break;
      case 'download.progress':
        if (job != null) {
          job!.downloaded =
              (e.params['downloaded'] as num?)?.toInt() ?? job!.downloaded;
          job!.speed = (e.params['speed'] as num?)?.toInt() ?? 0;
          jobTick.value++;
        }
        return;
      case 'download.done':
        final path = e.params['path'] as String? ?? '';
        if (job != null) {
          job!.path = path;
          job!.stage = JobStage.verifying;
          job!.message = 'Проверяем пакет';
        }
        log('info', 'пакет сохранён: $path');
        unawaited(refreshLibrary());
        if (_downloadWait != null && !_downloadWait!.isCompleted) {
          _downloadWait!.complete(path);
        }
        break;
      case 'download.failed':
        final err = e.params['error'];
        var code = 'INTERNAL';
        var message = 'загрузка не удалась';
        String? raw;
        String? hint;
        if (err is Map) {
          final m = Map<String, dynamic>.from(err);
          code = m['code'] as String? ?? m['Code'] as String? ?? code;
          message =
              m['message'] as String? ?? m['Message'] as String? ?? message;
          raw = m['raw'] as String? ?? m['Raw'] as String?;
          hint = m['hint'] as String? ?? m['Hint'] as String?;
        }
        log('error', message, code: code, raw: raw);
        if (_downloadWait != null && !_downloadWait!.isCompleted) {
          _downloadWait!.completeError(
            RpcError(code: code, message: message, raw: raw, hint: hint),
          );
        }
        break;
      case 'download.cancelled':
        log('info', 'загрузка отменена');
        if (_downloadWait != null && !_downloadWait!.isCompleted) {
          _downloadWait!.completeError(
            RpcError(code: 'CANCELLED', message: 'загрузка отменена'),
          );
        }
        break;
      case 'install.state':
        final j = job;
        if (j != null && j.installJobId.isNotEmpty) {
          _applyInstallStatus(j, e.params);
        }
        return;
      case 'install.progress':
        // The complete, versioned install.state event owns the new UI.
        return;
      case 'core.died':
        coreUp = false;
        final j = job;
        if (j != null && !j.terminal) {
          if (j.installJobId.isNotEmpty) {
            _unknownInstall(j);
          } else if (_downloadWait != null && !_downloadWait!.isCompleted) {
            _downloadWait!.completeError(
              RpcError(code: 'CORE_EXITED', message: 'связь с ядром прервана'),
            );
          } else {
            _failJob(
              j,
              RpcError(code: 'CORE_EXITED', message: 'связь с ядром прервана'),
            );
          }
        }
        break;
    }
    notifyListeners();
  }

  String _humanDownloadStage(String stage) {
    switch (stage) {
      case 'license':
        return 'Получаем бесплатную лицензию';
      case 'info':
        return 'Запрашиваем ссылку у Apple';
      case 'recovery':
        return 'Проверяем повторную загрузку у Apple';
      case 'authorization':
        return 'Подготавливаем загрузку';
      case 'version':
        return 'Выбираем версию';
      case 'file':
      case 'size':
        return 'Скачиваем пакет';
      case 'patch':
        return 'Собираем пакет с лицензией Apple';
      case 'saved':
        return 'Пакет сохранён';
      case 'retry':
        return 'Повтор загрузки';
      default:
        return 'Скачиваем пакет';
    }
  }

  bool _isUpdating(CatalogApp app) {
    for (final a in installed) {
      if (a.bundleId.contains('.') && a.bundleId == app.bundleId) return true;
      final cat = catalog[a.bundleId];
      if (cat != null && app.appId != 0 && cat.appId == app.appId) return true;
    }
    return false;
  }

  void log(String level, String message, {String? code, String? raw}) {
    logEntries.insert(
      0,
      LogEntry(
        at: DateTime.now(),
        level: level,
        message: message,
        code: code,
        raw: raw,
      ),
    );
    if (logEntries.length > 500) logEntries.removeLast();
  }

  void _capture(Object e, {bool banner = false}) {
    if (e is RpcError) {
      if (banner) bannerError = e;
      final copy = copyFor(e.code);
      log('error', '${copy.title}: ${e.message}', code: e.code, raw: e.raw);
    } else {
      final err = RpcError(code: 'INTERNAL', message: '$e');
      if (banner) bannerError = err;
      log('error', '$e', code: 'INTERNAL');
    }
  }

  String get uiPath {
    final home = Platform.environment['HOME'] ?? '.';
    return p.join(home, '.config', 'naga-restore', 'ui.json');
  }

  Future<void> _loadUiPrefs() async {
    try {
      final f = File(uiPath);
      if (!await f.exists()) return;
      final j = jsonDecode(await f.readAsString()) as Map<String, dynamic>;
      devMode = j['dev_mode'] as bool? ?? false;
      confirmInstall = j['confirm_install'] as bool? ?? false;
      final saved = j['emails'];
      if (saved is List) {
        emails = saved
            .map((e) => '$e'.trim())
            .where((e) => e.isNotEmpty)
            .toList();
      }
      final sec = j['section'] as String?;
      if (sec != null && !_sectionTouched) {
        section = Section.values.firstWhere(
          (e) => e.name == sec,
          orElse: () => Section.overview,
        );
      }
      final udid = j['udid'] as String?;
      if (udid != null) {
        final match = phones.where((p) => p.udid == udid);
        if (match.isNotEmpty) active = match.first;
      }
    } catch (_) {}
  }

  Future<void> _saveUiPrefs() async {
    try {
      final f = File(uiPath);
      await f.parent.create(recursive: true);
      await f.writeAsString(
        jsonEncode({
          'udid': active?.udid ?? '',
          'dev_mode': devMode,
          'section': section.name,
          'confirm_install': confirmInstall,
          'emails': emails,
        }),
      );
    } catch (_) {}
  }

  List<LogEntry> get visibleLog {
    if (logFilter == 'all') return logEntries;
    return logEntries.where((e) => e.level == logFilter).toList();
  }

  @override
  void dispose() {
    _disposed = true;
    _poll?.cancel();
    _installPoll?.cancel();
    if (_downloadWait != null && !_downloadWait!.isCompleted) {
      _downloadWait!.completeError(
        RpcError(code: 'CORE_EXITED', message: 'окно закрыто'),
      );
    }
    jobTick.dispose();
    _eventSub.cancel();
    _errSub.cancel();
    unawaited(rpc.stop().catchError((Object _) {}));
    super.dispose();
  }

  @override
  void notifyListeners() {
    if (!_disposed) super.notifyListeners();
  }
}
