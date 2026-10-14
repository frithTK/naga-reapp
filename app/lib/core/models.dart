class Phone {
  Phone({
    required this.udid,
    this.name = '',
    this.productType = '',
    this.model = '',
    this.productVersion = '',
    this.passwordProtected = false,
    this.batteryPercent,
    this.batteryCharging,
    this.diskTotal,
    this.diskFree,
    this.network = false,
  });

  final String udid;
  final String name;
  final String productType;
  final String model;
  final String productVersion;
  final bool passwordProtected;
  final int? batteryPercent;
  final bool? batteryCharging;
  final int? diskTotal;
  final int? diskFree;
  final bool network;

  String get title {
    if (model.isNotEmpty) return model;
    if (name.isNotEmpty) return name;
    if (productType.isNotEmpty) return productType;
    return udid;
  }

  factory Phone.fromJson(Map<String, dynamic> j) => Phone(
        udid: j['udid'] as String? ?? '',
        name: j['name'] as String? ?? '',
        productType: j['product_type'] as String? ?? '',
        model: j['model'] as String? ?? '',
        productVersion: j['product_version'] as String? ?? '',
        passwordProtected: j['password_protected'] as bool? ?? false,
        batteryPercent: (j['battery_percent'] as num?)?.toInt(),
        batteryCharging: j['battery_charging'] as bool?,
        diskTotal: (j['disk_total'] as num?)?.toInt(),
        diskFree: (j['disk_free'] as num?)?.toInt(),
        network: j['network'] as bool? ?? false,
      );

  Phone mergeExtras(Phone other) => Phone(
        udid: udid,
        name: name,
        productType: productType,
        model: model,
        productVersion: productVersion,
        passwordProtected: passwordProtected,
        batteryPercent: other.batteryPercent ?? batteryPercent,
        batteryCharging: other.batteryCharging ?? batteryCharging,
        diskTotal: other.diskTotal ?? diskTotal,
        diskFree: other.diskFree ?? diskFree,
        network: network,
      );
}

class InstalledApp {
  InstalledApp({
    required this.name,
    required this.bundleId,
    required this.version,
    this.build = '',
  });

  final String name;
  final String bundleId;
  final String version;
  final String build;

  factory InstalledApp.fromJson(Map<String, dynamic> j) => InstalledApp(
        name: j['name'] as String? ?? '',
        bundleId: j['bundle_id'] as String? ?? '',
        version: j['version'] as String? ?? '',
        build: j['build'] as String? ?? '',
      );
}

class AccountInfo {
  AccountInfo({
    this.email = '',
    this.name = '',
    this.dsid = '',
    this.storeFront = '',
    this.country = '',
    this.pod = '',
    this.loggedIn = false,
    this.sessionCheckedAt,
  });

  final String email;
  final String name;
  final String dsid;
  final String storeFront;
  final String country;
  final String pod;
  final bool loggedIn;
  final String? sessionCheckedAt;

  factory AccountInfo.fromJson(Map<String, dynamic>? j) {
    if (j == null) return AccountInfo();
    return AccountInfo(
      email: j['email'] as String? ?? '',
      name: j['name'] as String? ?? '',
      dsid: j['directory_services_id'] as String? ?? '',
      storeFront: j['store_front'] as String? ?? '',
      country: j['country'] as String? ?? '',
      pod: j['pod'] as String? ?? '',
      loggedIn: j['logged_in'] as bool? ?? false,
      sessionCheckedAt: j['session_checked_at'] as String?,
    );
  }
}

class Slot {
  Slot({required this.name, required this.email});
  final String name;
  final String email;
}

class CatalogApp {
  CatalogApp({
    required this.name,
    required this.bundleId,
    required this.appId,
    this.version = '',
    this.iconPath,
    this.artworkUrl,
    this.note = '',
    this.sizeBytes = 0,
    this.seller = '',
    this.original = '',
    this.installed = false,
    this.price = 0,
    this.priceKnown = false,
  });

  final String name;
  final String bundleId;
  final int appId;
  final String version;
  final String? iconPath;
  final String? artworkUrl;
  final String note;
  final int sizeBytes;
  final String seller;
  final String original;
  final bool installed;
  final double price;
  final bool priceKnown;

  factory CatalogApp.fromJson(Map<String, dynamic> j) => CatalogApp(
        name: j['name'] as String? ?? '',
        bundleId: j['bundle_id'] as String? ?? '',
        appId: (j['app_id'] as num?)?.toInt() ?? 0,
        version: j['version'] as String? ?? '',
        iconPath: j['icon_path'] as String?,
        artworkUrl: j['artwork_url'] as String?,
        note: j['note'] as String? ?? '',
        sizeBytes: (j['size_bytes'] as num?)?.toInt() ?? 0,
        seller: j['seller'] as String? ?? '',
        original: j['original'] as String? ?? '',
        price: (j['price'] as num?)?.toDouble() ?? 0,
        priceKnown: j['price_known'] as bool? ?? false,
      );

  CatalogApp copyWith({String? iconPath, String? artworkUrl, String? bundleId, String? version, bool? installed, int? appId, String? name}) => CatalogApp(
        name: name ?? this.name,
        bundleId: bundleId ?? this.bundleId,
        appId: appId ?? this.appId,
        version: version ?? this.version,
        iconPath: iconPath ?? this.iconPath,
        artworkUrl: artworkUrl ?? this.artworkUrl,
        note: note,
        sizeBytes: sizeBytes,
        seller: seller,
        original: original,
        installed: installed ?? this.installed,
        price: price,
        priceKnown: priceKnown,
      );
}

class AppHit {
  AppHit({
    required this.name,
    required this.bundleId,
    required this.appId,
    this.version = '',
    this.artworkUrl,
    this.sizeBytes = 0,
    this.seller = '',
    this.price = 0,
    this.priceKnown = false,
  });

  final String name;
  final String bundleId;
  final int appId;
  final String version;
  final String? artworkUrl;
  final int sizeBytes;
  final String seller;
  final double price;
  final bool priceKnown;

  CatalogApp toCatalog() => CatalogApp(
        name: name,
        bundleId: bundleId,
        appId: appId,
        version: version,
        artworkUrl: artworkUrl,
        sizeBytes: sizeBytes,
        seller: seller,
        price: price,
        priceKnown: priceKnown,
      );

  factory AppHit.fromJson(Map<String, dynamic> j) => AppHit(
        name: j['name'] as String? ?? '',
        bundleId: j['bundle_id'] as String? ?? '',
        appId: (j['app_id'] as num?)?.toInt() ?? 0,
        version: j['version'] as String? ?? '',
        artworkUrl: j['artwork_url'] as String?,
        sizeBytes: (j['size_bytes'] as num?)?.toInt() ?? 0,
        seller: j['seller'] as String? ?? '',
        price: (j['price'] as num?)?.toDouble() ?? 0,
        priceKnown: j['price_known'] as bool? ?? false,
      );
}

class AppVersion {
  AppVersion({
    required this.index,
    required this.externalVersionId,
    this.versionString = '',
    this.isLatest = false,
    this.metaLabel = '',
    this.releaseDate = '',
    this.minimumOs = '',
    this.metaLoaded = false,
    this.fitReason = '',
  });

  final int index;
  final String externalVersionId;
  final String versionString;
  final bool isLatest;
  String metaLabel;
  String releaseDate;
  String minimumOs;
  bool metaLoaded;
  String fitReason;

  factory AppVersion.fromJson(Map<String, dynamic> j) => AppVersion(
        index: (j['index'] as num?)?.toInt() ?? 0,
        externalVersionId: '${j['external_version_id'] ?? ''}',
        versionString: j['version_string'] as String? ?? '',
        isLatest: j['is_latest'] as bool? ?? false,
      );
}

class DownloadItem {
  DownloadItem({
    required this.path,
    required this.fileName,
    this.size = 0,
    this.modified = '',
    this.appId = 0,
    this.bundleId = '',
    this.version = '',
    this.versionId = '',
    this.name = '',
    this.iconPath,
    this.email = '',
  });

  final String path;
  final String fileName;
  final int size;
  final String modified;
  final int appId;
  final String bundleId;
  final String version;
  final String versionId;
  final String name;
  final String? iconPath;
  final String email;

  String get title => name.isNotEmpty ? name : (bundleId.isNotEmpty ? bundleId : fileName);

  factory DownloadItem.fromJson(Map<String, dynamic> j) => DownloadItem(
        path: j['path'] as String? ?? '',
        fileName: j['file_name'] as String? ?? '',
        size: (j['size'] as num?)?.toInt() ?? 0,
        modified: j['modified'] as String? ?? '',
        appId: (j['app_id'] as num?)?.toInt() ?? 0,
        bundleId: j['bundle_id'] as String? ?? '',
        version: j['version'] as String? ?? '',
        versionId: j['version_id'] as String? ?? '',
        name: j['name'] as String? ?? '',
        iconPath: j['icon_path'] as String?,
        email: j['email'] as String? ?? '',
      );
}

class LogEntry {
  LogEntry({
    required this.at,
    required this.level,
    required this.message,
    this.code,
    this.raw,
  });

  final DateTime at;
  final String level;
  final String message;
  final String? code;
  final String? raw;
}

enum JobStage {
  downloading,
  verifying,
  installing,
  done,
  failed,
  cancelled,
  interrupted,
}

class InstallJob {
  InstallJob({
    required this.app,
    required AppVersion version,
    this.phone,
    this.source,
    this.recovered = false,
  }) : version = AppVersion(
         index: version.index,
         externalVersionId: version.externalVersionId,
         versionString: version.versionString,
         isLatest: version.isLatest,
         metaLabel: version.metaLabel,
         releaseDate: version.releaseDate,
         minimumOs: version.minimumOs,
         metaLoaded: version.metaLoaded,
         fitReason: version.fitReason,
       );

  final CatalogApp app;
  final AppVersion version;
  final Phone? phone;
  final DownloadItem? source;
  final bool recovered;
  String downloadJobId = '';
  String installJobId = '';
  InstallStatus? installStatus;
  bool checkingStatus = false;
  bool beginPending = false;
  bool cancelInFlight = false;
  bool recovering = false;
  bool reconciled = false;
  bool requestMissing = false;
  String get transport => phone?.network == true ? 'network' : 'usb';
  bool get terminal =>
      stage == JobStage.done ||
      stage == JobStage.failed ||
      stage == JobStage.cancelled ||
      stage == JobStage.interrupted;
  bool get canLeave =>
      terminal && (stage != JobStage.interrupted || reconciled);
  JobStage stage = JobStage.downloading;
  int downloaded = 0;
  int total = 0;
  int speed = 0;
  String message = 'Готовим загрузку…';
  String? path;
  RpcErrorRef? error;
  bool cancelling = false;
  bool paused = false;
  bool updating = false;
  bool interrupted = false;
}

class InstallStatus {
  InstallStatus.fromJson(Map<String, dynamic> j)
    : jobId = j['job_id'] as String? ?? '',
      generation = j['generation'] as String? ?? '',
      revision = (j['revision'] as num?)?.toInt() ?? 0,
      stage = j['stage'] as String? ?? '',
      transport = j['transport'] as String? ?? '',
      effect = j['effect'] as String? ?? '',
      durable = j['durable'] == true,
      cancelRequested = j['cancel_requested'] == true,
      resultOK = (j['result'] as Map?)?['ok'] == true,
      observation = j['observation'] is Map
          ? Map<String, dynamic>.from(j['observation'] as Map)
          : null,
      error = j['error'] is Map
          ? RpcErrorRef(
              code: (j['error'] as Map)['code'] as String? ?? 'INSTALL_FAILED',
              message:
                  (j['error'] as Map)['message'] as String? ??
                  'Установка не выполнена',
            )
          : null;

  final String jobId, generation, stage, effect, transport;
  final int revision;
  final bool durable, cancelRequested, resultOK;
  final Map<String, dynamic>? observation;
  final RpcErrorRef? error;
  bool get terminal =>
      const {'done', 'failed', 'cancelled', 'interrupted'}.contains(stage);
  bool get confirmed =>
      stage == 'done' && durable && effect == 'confirmed' && resultOK;
}

class RpcErrorRef {
  RpcErrorRef({required this.code, required this.message, this.raw, this.hint});
  final String code;
  final String message;
  final String? raw;
  final String? hint;
}

class CoreInfo {
  CoreInfo({
    this.version = '',
    this.ipatool = '',
    this.ios = '',
    this.ipaDir = '',
    this.logFile = '',
    this.stateDir = '',
  });
  final String version;
  final String ipatool;
  final String ios;
  final String ipaDir;
  final String logFile;
  final String stateDir;
}

enum Section { overview, apps, downloads, settings }

enum AppsTab { phone, gone, store }
