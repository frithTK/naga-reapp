import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:path/path.dart' as p;

import 'core/error_texts.dart';
import 'core/email_list.dart';
import 'core/models.dart';
import 'core/rpc_client.dart';

class AppState extends ChangeNotifier {
  AppState(this.rpc) {
    _eventSub = rpc.events.listen(_onEvent);
    _errSub = rpc.stderr.listen((line) {
      log('debug', line);
    });
  }

  final RpcClient rpc;
  late final StreamSubscription<RpcEvent> _eventSub;
  late final StreamSubscription<String> _errSub;

  Section section = Section.overview;
  AppsTab appsTab = AppsTab.phone;
  bool coreUp = false;
  CoreInfo core = CoreInfo();
  RpcError? bannerError;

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
  bool versionsBusy = false;
  CatalogApp? selectedApp;
  List<AppVersion> versions = [];
  AppVersion? recommended;
  bool pickBusy = false;
  String pickStep = '';

  List<DownloadItem> library = [];
  InstallJob? job;
  Completer<String>? _downloadWait;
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
      coreUp = true;
      log('info', 'ядро запущено');
      await ping();
      await loadGoneCatalog();
      await refreshSlots();
      await refreshAccount();
      await refreshDevices();
      await refreshLibrary();
      await _loadUiPrefs();
    } catch (e) {
      coreUp = false;
      _capture(e, banner: true);
    }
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
      if (!quiet) bannerError = null;
      final r = await rpc.call('device.list') as Map<String, dynamic>;
      final list = (r['devices'] as List?) ?? [];
      final next = list.map((e) => Phone.fromJson(e as Map<String, dynamic>)).toList();
      final oldIds = (phones.map((p) => p.udid).toList()..sort()).join('|');
      final newIds = (next.map((p) => p.udid).toList()..sort()).join('|');
      final idsChanged = oldIds != newIds;
      final prevActiveUdid = active?.udid;
      final prevNetwork = active?.network ?? false;

      phones = next;
      if (bannerError?.code == 'ENV_MISSING_DEVICE_STACK') {
        bannerError = null;
        shouldNotify = true;
      }
      if (active != null) {
        final still = phones.where((p) => p.udid == active!.udid).toList();
        active = still.isEmpty ? (phones.isEmpty ? null : phones.first) : still.first;
      } else if (phones.isNotEmpty) {
        active = phones.first;
      }
      final activeChanged = prevActiveUdid != active?.udid;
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
      _capture(e, banner: true);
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
      final r = await rpc.call('device.info', {'udid': p.udid}) as Map<String, dynamic>;
      final extra = Phone.fromJson(r);
      if (active?.udid == p.udid) {
        active = p.mergeExtras(extra);
        phones = [
          for (final x in phones) x.udid == p.udid ? active! : x,
        ];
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
      final r = await rpc.call('device.apps', {'udid': p.udid}) as Map<String, dynamic>;
      final list = (r['apps'] as List?) ?? [];
      final next = list.map((e) => InstalledApp.fromJson(e as Map<String, dynamic>)).toList();
      changed = !_installedSame(installed, next);
      installed = next;
      phoneAppsNote = '';
      _lastInstalledPoll = DateTime.now();
      final ids = installed.map((a) => a.bundleId).where((b) => b.isNotEmpty).toList();
      if (ids.isNotEmpty) {
        unawaited(_hydrateCatalog(ids));
      }
    } catch (e) {
      if (p.network) {
        phoneAppsNote = 'По сети список приложений не приходит. Для списка и установки подключите кабель.';
        if (bannerError?.code == 'INSTALL_FAILED' || bannerError?.code == 'INTERNAL') {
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
      await rpc.call('device.uninstall', {'udid': p.udid, 'bundle_id': app.bundleId});
      await refreshInstalled();
    } catch (e) {
      _capture(e, banner: true);
    }
  }

  bool _installedSame(List<InstalledApp> a, List<InstalledApp> b) {
    if (a.length != b.length) return false;
    for (var i = 0; i < a.length; i++) {
      if (a[i].bundleId != b[i].bundleId || a[i].version != b[i].version) return false;
    }
    return true;
  }

  Future<void> _hydrateCatalog(List<String> bundleIds) async {
    try {
      final r = await rpc.call('catalog.apps', {
        'bundle_ids': bundleIds,
        'country': account.country.isEmpty ? 'US' : account.country,
      }) as Map<String, dynamic>;
      final list = (r['apps'] as List?) ?? [];
      for (final e in list) {
        final a = CatalogApp.fromJson(e as Map<String, dynamic>);
        if (a.bundleId.isNotEmpty) catalog[a.bundleId] = a;
      }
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
          )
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
    return j.stage != JobStage.done && j.stage != JobStage.failed;
  }

  Future<bool> login(String password) async {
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
      _capture(e, banner: true);
      return false;
    } catch (e) {
      _capture(e, banner: true);
      return false;
    } finally {
      loginBusy = false;
      notifyListeners();
    }
  }

  Future<bool> submitCode(String code) async {
    loginBusy = true;
    notifyListeners();
    try {
      final r = await rpc.call('auth.submitCode', {'code': code});
      account = AccountInfo.fromJson(r as Map<String, dynamic>?);
      needs2FA = false;
      bannerError = null;
      emails = rememberEmail(emails, account.email.isNotEmpty ? account.email : emailDraft);
      await _saveUiPrefs();
      loginStage = '';
      return true;
    } on RpcError catch (e) {
      if (e.code == 'NEEDS_2FA') {
        needs2FA = true;
        loginStage = e.message;
      } else {
        _capture(e, banner: true);
      }
      return false;
    } catch (e) {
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
    searchBusy = true;
    appsTab = AppsTab.store;
    notifyListeners();
    try {
      bannerError = null;
      final r = await rpc.call('app.lookup', {'query': q}) as Map<String, dynamic>;
      final list = (r['results'] as List?) ?? [];
      storeHits = list.map((e) => AppHit.fromJson(e as Map<String, dynamic>).toCatalog()).toList();
    } catch (e) {
      storeHits = [];
      _capture(e, banner: true);
    } finally {
      searchBusy = false;
      notifyListeners();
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
      final r = await rpc.call('app.versions', {'app_id': app.appId}) as Map<String, dynamic>;
      final list = (r['versions'] as List?) ?? [];
      versions = list.map((e) => AppVersion.fromJson(e as Map<String, dynamic>)).toList();
      return versions;
    } catch (e) {
      _capture(e);
      rethrow;
    } finally {
      versionsBusy = false;
      notifyListeners();
    }
  }

  Future<void> pickCompat(CatalogApp app, {String? beforeVersionId}) async {
    pickBusy = true;
    pickStep = '';
    notifyListeners();
    try {
      final r = await rpc.call('app.pickCompat', {
        'app_id': app.appId,
        'device_os': active?.productVersion ?? '',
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
      found.metaLoaded = found.minimumOs.isNotEmpty || found.metaLabel.isNotEmpty;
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

  Future<void> restore(CatalogApp app, AppVersion version) async {
    if (job != null && job!.stage != JobStage.done && job!.stage != JobStage.failed) return;
    selectedApp = app;
    job = InstallJob(app: app, version: version);
    job!.updating = _isUpdating(app);
    notifyListeners();
    try {
      final existing = findInLibrary(appId: app.appId, versionId: version.externalVersionId);
      String path;
      if (existing != null) {
        path = existing.path;
        job!.path = path;
        job!.stage = JobStage.installing;
        job!.message = job!.updating ? 'Пакет уже скачан, обновляем на iPhone' : 'Пакет уже скачан, ставим на iPhone';
        notifyListeners();
      } else {
        job!.stage = JobStage.downloading;
        job!.message = 'Скачиваем пакет…';
        notifyListeners();
        final wait = Completer<String>();
        _downloadWait = wait;
        final params = <String, dynamic>{
          'app_id': app.appId,
          'version_id': version.externalVersionId,
        };
        final expect = version.metaLabel.isNotEmpty ? version.metaLabel : version.versionString;
        if (expect.isNotEmpty) params['expect_version'] = expect;
        final started = await rpc.call('download.start', params) as Map<String, dynamic>;
        job!.jobId = started['job_id'] as String? ?? '';
        path = await wait.future.timeout(const Duration(minutes: 30));
        job!.path = path;
      }
      if (active == null) {
        throw RpcError(code: 'DEVICE_NOT_FOUND', message: 'телефон не подключён');
      }
      job!.stage = JobStage.installing;
      job!.message = job!.updating ? 'Обновляем на iPhone' : 'Передаём пакет на iPhone';
      notifyListeners();
      await rpc.call('install.start', {
        'udid': active!.udid,
        'ipa_path': path,
        'bundle_id': app.bundleId,
      });
      job!.stage = JobStage.done;
      job!.message = 'Готово. Иконка появится на экране телефона';
      log('info', 'установка завершена');
      await refreshLibrary();
      await refreshInstalled();
    } catch (e) {
      job ??= InstallJob(app: app, version: version);
      final wasDownload = job!.stage == JobStage.downloading || job!.stage == JobStage.verifying;
      job!.stage = JobStage.failed;
      if (e is RpcError) {
        job!.interrupted = wasDownload &&
            e.code != 'APP_NOT_OWNED' &&
            e.code != 'OWNED_BUT_NOT_SERVED' &&
            e.code != 'CANCELLED';
        job!.error = RpcErrorRef(
          code: e.code,
          message: job!.interrupted ? 'оборвалось' : e.message,
          raw: e.raw,
          hint: e.hint,
        );
        _capture(e);
      } else {
        job!.error = RpcErrorRef(code: 'INTERNAL', message: '$e');
        _capture(e);
      }
    } finally {
      _downloadWait = null;
      notifyListeners();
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

  Future<CatalogApp?> restoreFromLibrary(DownloadItem item, {Future<bool> Function(String message)? confirm}) async {
    final saved = item.email.trim();
    final current = account.email.trim();
    if (saved.isNotEmpty && (current.isEmpty || saved.toLowerCase() != current.toLowerCase())) {
      bannerError = RpcError(code: 'APP_NOT_OWNED', message: 'скачано другим Apple ID, скачать заново');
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
    if (confirm != null && item.path.isNotEmpty) {
      try {
        final info = await rpc.call('downloads.inspect', {'path': item.path}) as Map<String, dynamic>;
        if (info['has_sinf'] != true) {
          final ok = await confirm('поставится и не запустится');
          if (!ok) return null;
        }
        final bundle = info['bundle_id'] as String? ?? item.bundleId;
        if (active != null && bundle.isNotEmpty) {
          var listFailed = false;
          var same = false;
          try {
            final r = await rpc.call('device.apps', {'udid': active!.udid}) as Map<String, dynamic>;
            final list = (r['apps'] as List?) ?? [];
            final next = list.map((e) => InstalledApp.fromJson(e as Map<String, dynamic>)).toList();
            installed = next;
            same = next.any((a) => a.bundleId.isNotEmpty && a.bundleId == bundle);
          } catch (e) {
            listFailed = true;
            _capture(e, banner: true);
          }
          if (same || listFailed) {
            final ok = await confirm('поставится заново, данные могут пропасть');
            if (!ok) return null;
          }
        }
      } catch (e) {
        _capture(e, banner: true);
        return null;
      }
    }
    final phone = active;
    if (phone != null && phone.udid.isNotEmpty && item.path.isNotEmpty) {
      try {
        final r = await rpc.call('app.fit', {
          'udid': phone.udid,
          'ipa_path': item.path,
        }) as Map<String, dynamic>;
        final reason = r['reason'] as String? ?? '';
        if (reason.isNotEmpty) {
          job = InstallJob(
            app: CatalogApp(name: item.title, bundleId: item.bundleId, appId: item.appId, version: item.version, iconPath: item.iconPath),
            version: AppVersion(index: 0, externalVersionId: item.versionId, versionString: item.version),
          );
          job!.stage = JobStage.failed;
          job!.error = RpcErrorRef(code: 'INSTALL_FAILED', message: reason);
          notifyListeners();
          return null;
        }
      } catch (e) {
        _capture(e, banner: true);
        return null;
      }
    }
    final app = CatalogApp(
      name: item.title,
      bundleId: item.bundleId,
      appId: item.appId,
      version: item.version,
      iconPath: item.iconPath,
    );
    final v = AppVersion(index: 0, externalVersionId: item.versionId, versionString: item.version);
    await restore(app, v);
    return null;
  }

  Future<void> tryOlderVersion() async {
    final j = job;
    if (j == null) return;
    final app = j.app;
    final before = j.version.externalVersionId;
    job = null;
    notifyListeners();
    try {
      if (versions.isEmpty) {
        await loadVersions(app);
      }
      await pickCompat(app, beforeVersionId: before);
      final next = recommended;
      if (next == null || next.externalVersionId.isEmpty || next.externalVersionId == before) {
        job = InstallJob(app: app, version: j.version);
        job!.stage = JobStage.failed;
        job!.error = RpcErrorRef(code: 'INCOMPATIBLE_OS', message: 'Более старой версии в списке нет');
        notifyListeners();
        return;
      }
      await restore(app, next);
    } catch (e) {
      _capture(e);
      job = InstallJob(app: app, version: j.version);
      job!.stage = JobStage.failed;
      if (e is RpcError) {
        job!.error = RpcErrorRef(code: e.code, message: e.message, raw: e.raw, hint: e.hint);
      } else {
        job!.error = RpcErrorRef(code: 'INTERNAL', message: '$e');
      }
      notifyListeners();
    }
  }

  Future<void> cancelDownload() async {
    final j = job;
    if (j == null) return;
    j.cancelling = true;
    notifyListeners();
    try {
      final id = j.jobId;
      if (id.isNotEmpty) {
        await rpc.call('download.cancel', {'job_id': id});
      }
      if (j.interrupted) {
        job = null;
      }
    } catch (e) {
      _capture(e);
    } finally {
      notifyListeners();
    }
  }

  Future<void> pauseDownload() async {
    final j = job;
    if (j == null || j.jobId.isEmpty) return;
    try {
      await rpc.call('download.pause', {'job_id': j.jobId});
    } catch (e) {
      _capture(e);
    }
  }

  Future<void> resumeDownload() async {
    final j = job;
    if (j == null || j.jobId.isEmpty) return;
    try {
      await rpc.call('download.resume', {'job_id': j.jobId});
    } catch (e) {
      _capture(e);
    }
  }

  void dismissJob() {
    job = null;
    notifyListeners();
  }

  Future<void> retryJob() async {
    final j = job;
    if (j == null) return;
    job = null;
    notifyListeners();
    await restore(j.app, j.version);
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
          if (e.params['path'] is String) job!.path = e.params['path'] as String;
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
          job!.downloaded = (e.params['downloaded'] as num?)?.toInt() ?? job!.downloaded;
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
          message = m['message'] as String? ?? m['Message'] as String? ?? message;
          raw = m['raw'] as String? ?? m['Raw'] as String?;
          hint = m['hint'] as String? ?? m['Hint'] as String?;
        }
        log('error', message, code: code, raw: raw);
        if (_downloadWait != null && !_downloadWait!.isCompleted) {
          _downloadWait!.completeError(RpcError(
            code: code,
            message: message,
            raw: raw,
            hint: hint,
          ));
        }
        break;
      case 'download.cancelled':
        log('info', 'загрузка отменена');
        if (_downloadWait != null && !_downloadWait!.isCompleted) {
          _downloadWait!.completeError(RpcError(code: 'CANCELLED', message: 'загрузка отменена'));
        }
        break;
      case 'install.progress':
        if (job != null) {
          job!.message = _humanInstall(e.params['message'] as String? ?? '');
          jobTick.value++;
        }
        return;
      case 'core.died':
        coreUp = false;
        if (job != null && job!.stage != JobStage.done) {
          job!.stage = JobStage.failed;
          job!.error = RpcErrorRef(code: 'INTERNAL', message: 'ядро упало, операция прервана');
        }
        break;
    }
    notifyListeners();
  }

  String _humanDownloadStage(String stage) {
    switch (stage) {
      case 'info':
        return 'Запрашиваем ссылку у Apple';
      case 'version':
        return 'Выбираем версию';
      case 'file':
      case 'size':
        return 'Скачиваем пакет';
      case 'patch':
        return 'Подписываем пакет';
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

  String _humanInstall(String raw) {
    final s = raw.toLowerCase();
    final updating = job?.updating == true;
    if (s.contains('copy') || s.contains('afc') || s.contains('push') || s.contains('transfer')) {
      return updating ? 'Обновляем на iPhone' : 'Передаём пакет на iPhone';
    }
    if (s.contains('install') || s.contains('unzip') || s.contains('extract')) {
      return 'iPhone распаковывает';
    }
    if (s.contains('complete') || s.contains('success') || s.contains('done')) {
      return 'Почти готово';
    }
    return updating ? 'Обновляем на iPhone' : 'Ставим на iPhone';
  }

  void log(String level, String message, {String? code, String? raw}) {
    logEntries.insert(
      0,
      LogEntry(at: DateTime.now(), level: level, message: message, code: code, raw: raw),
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
        emails = saved.map((e) => '$e'.trim()).where((e) => e.isNotEmpty).toList();
      }
      final sec = j['section'] as String?;
      if (sec != null && !_sectionTouched) {
        section = Section.values.firstWhere((e) => e.name == sec, orElse: () => Section.overview);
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
      await f.writeAsString(jsonEncode({
        'udid': active?.udid ?? '',
        'dev_mode': devMode,
        'section': section.name,
        'confirm_install': confirmInstall,
        'emails': emails,
      }));
    } catch (_) {}
  }

  List<LogEntry> get visibleLog {
    if (logFilter == 'all') return logEntries;
    return logEntries.where((e) => e.level == logFilter).toList();
  }

  @override
  void dispose() {
    _poll?.cancel();
    jobTick.dispose();
    _eventSub.cancel();
    _errSub.cancel();
    rpc.stop();
    super.dispose();
  }
}
