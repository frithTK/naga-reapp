//! Consumer download recovery. Credentials stay in the current Apple session;
//! public catalog requests and package transfers use a cookie-free client.
use std::collections::HashMap;
use std::path::PathBuf;
use std::process::Stdio;
use std::time::Duration;

use base64::Engine as _;
use base64::engine::general_purpose::STANDARD;
use plist::Value;
use reqwest::StatusCode;
use serde::Deserialize;
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use url::Url;

use crate::api::download::DownloadItem;
use crate::client::AppleClient;
use crate::error::{ClientError, StoreError};
use crate::model::Account;

const DISPATCH_HOST: &str = "downloaddispatch.itunes.apple.com";
const ENT_UA: &str = "Configurator/2.18 (Macintosh; OS X 15.3.2; 24D81) AppleWebKit/0620.2.4.11.6";
const MAX_REPLY: usize = 16 << 20;
const AUTH_TIMEOUT: Duration = Duration::from_secs(390);

type Dict = HashMap<String, Value>;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
enum Route {
    Redownload,
    Update,
    Ent,
}
impl Route {
    fn key(self) -> &'static str {
        match self {
            Self::Redownload => "redownloadProduct",
            Self::Update => "updateProduct",
            Self::Ent => "volumeStoreDownloadProduct",
        }
    }
    fn path(self) -> &'static str {
        match self {
            Self::Redownload => "/r/redownload",
            Self::Update => "/up/updateProduct",
            Self::Ent => "/WebObjects/DownloadDispatch.woa/wa/ent/download",
        }
    }
}

pub(crate) struct CatalogTarget {
    pub version: String,
    pub bundle: String,
    pub name: Option<String>,
    pub short_version: Option<String>,
    pub minimum_os: Option<String>,
}

fn problem(message: &'static str) -> ClientError {
    ClientError::UnexpectedResponse(message.into())
}
fn value_string(value: &Value) -> Option<String> {
    match value {
        Value::String(s) => Some(s.clone()),
        Value::Integer(i) => i.as_unsigned().map(|n| n.to_string()),
        _ => None,
    }
}
fn positive_id(value: &str) -> bool {
    !value.is_empty()
        && value.bytes().all(|b| b.is_ascii_digit())
        && value.parse::<i64>().is_ok_and(|n| n > 0)
}
fn availability(message: &str) -> bool {
    let message = message.to_ascii_lowercase();
    message.contains("no longer available") || message.contains("developer has removed")
}

/// Only an explicit no-package response may start recovery. Auth, terms,
/// license errors, non-200 responses and unknown shapes always stop here.
pub(crate) fn allows_recovery(status: StatusCode, dict: &Dict) -> bool {
    if status != StatusCode::OK {
        return false;
    }
    if let Some(failure) = dict.get("failureType") {
        if failure.as_string() != Some("") {
            return false;
        }
    }
    if dict
        .get("customerMessage")
        .is_some_and(|value| value.as_string().is_none())
    {
        return false;
    }
    let message = dict
        .get("customerMessage")
        .and_then(Value::as_string)
        .unwrap_or("");
    if !message.is_empty() {
        return availability(message);
    }
    dict.get("songList")
        .and_then(Value::as_array)
        .is_some_and(Vec::is_empty)
}

fn dispatch_endpoint(value: &Value, route: Route) -> Result<Url, ClientError> {
    let raw = value
        .as_string()
        .ok_or_else(|| problem("recovery endpoint missing"))?;
    let url = Url::parse(raw).map_err(|_| problem("recovery endpoint rejected"))?;
    if !raw.starts_with(&format!("https://{DISPATCH_HOST}/"))
        || url.scheme() != "https"
        || url.host_str() != Some(DISPATCH_HOST)
        || url.path() != route.path()
        || !url.username().is_empty()
        || url.password().is_some()
        || url.port().is_some()
        || url.query().is_some()
        || url.fragment().is_some()
        || raw.contains("?")
    {
        return Err(problem("recovery endpoint rejected"));
    }
    Ok(url)
}

pub(crate) fn validate_package_url(raw: &str) -> Result<Url, ClientError> {
    let url = Url::parse(raw).map_err(|_| problem("package URL rejected"))?;
    let host = url.host_str().unwrap_or("");
    let trusted = ["apple.com", "itunes.apple.com", "mzstatic.com"]
        .iter()
        .any(|suffix| host == *suffix || host.ends_with(&format!(".{suffix}")));
    if url.scheme() != "https"
        || !trusted
        || !url.username().is_empty()
        || url.password().is_some()
        || url.port().is_some()
        || url.fragment().is_some()
    {
        return Err(problem("package URL rejected"));
    }
    Ok(url)
}

async fn limited_body(response: reqwest::Response) -> Result<(StatusCode, Vec<u8>), ClientError> {
    let status = response.status();
    let mut response = response;
    let mut bytes = Vec::new();
    while let Some(chunk) = response.chunk().await? {
        if bytes.len() + chunk.len() > MAX_REPLY {
            return Err(problem("recovery response too large"));
        }
        bytes.extend_from_slice(&chunk);
    }
    Ok((status, bytes))
}

async fn routes(client: &AppleClient) -> Result<Vec<(Route, Url)>, ClientError> {
    let response = client
        .public_http()
        .get("https://init.itunes.apple.com/bag.xml")
        .query(&[("guid", client.guid())])
        .timeout(Duration::from_secs(30))
        .send()
        .await?;
    let (status, bytes) = limited_body(response).await?;
    if status != StatusCode::OK {
        return Err(problem("recovery bag HTTP error"));
    }
    let outer: Dict = crate::client::plist_xml::parse_plist_response(&bytes)?;
    let bag: Dict = if let Some(data) = outer.get("bag").and_then(Value::as_data) {
        plist::from_bytes(data)?
    } else if let Some(inner) = outer.get("urlBag").and_then(Value::as_dictionary) {
        inner.iter().map(|(k, v)| (k.clone(), v.clone())).collect()
    } else {
        outer
    };
    let mut result = Vec::new();
    for route in [Route::Redownload, Route::Update, Route::Ent] {
        if let Some(value) = bag.get(route.key()) {
            result.push((route, dispatch_endpoint(value, route)?));
        }
    }
    if result.is_empty() {
        return Err(problem("recovery routes unavailable"));
    }
    Ok(result)
}

fn catalog_item(
    payload: &serde_json::Value,
    app_id: i64,
) -> Result<Option<CatalogTarget>, ClientError> {
    let Some(item) = payload
        .get("results")
        .and_then(|r| r.get(app_id.to_string()))
    else {
        return Ok(None);
    };
    let Some(offer) = item
        .get("offers")
        .and_then(|v| v.as_array())
        .and_then(|v| v.first())
    else {
        return Ok(None);
    };
    if let Some(id) = item.get("id").or_else(|| item.get("adamId")) {
        let id = id
            .as_i64()
            .or_else(|| id.as_str().and_then(|s| s.parse().ok()));
        if id != Some(app_id) {
            return Err(problem("catalog identity mismatch"));
        }
    }
    let bundle = item
        .get("bundleId")
        .and_then(|v| v.as_str())
        .ok_or_else(|| problem("catalog bundle missing"))?;
    if bundle.len() > 255
        || !bundle.contains('.')
        || !bundle
            .bytes()
            .all(|b| b.is_ascii_alphanumeric() || b"._-".contains(&b))
    {
        return Err(problem("catalog bundle rejected"));
    }
    let mut version = offer
        .get("version")
        .and_then(|v| v.get("externalId"))
        .and_then(|v| {
            v.as_str()
                .map(str::to_owned)
                .or_else(|| v.as_u64().map(|n| n.to_string()))
        });
    if version.is_none() {
        version = offer
            .get("buyParams")
            .and_then(|v| v.as_str())
            .and_then(|s| {
                url::form_urlencoded::parse(s.as_bytes())
                    .find(|(k, _)| k == "appExtVrsId")
                    .map(|(_, v)| v.into_owned())
            });
    }
    let version = version
        .filter(|v| positive_id(v))
        .ok_or_else(|| problem("catalog version missing"))?;
    Ok(Some(CatalogTarget {
        version,
        bundle: bundle.into(),
        name: item.get("name").and_then(|v| v.as_str()).map(str::to_owned),
        short_version: offer
            .get("version")
            .and_then(|v| v.get("display"))
            .and_then(|v| v.as_str())
            .map(str::to_owned),
        minimum_os: item
            .get("minimumOSVersion")
            .and_then(|v| v.as_str())
            .map(str::to_owned),
    }))
}

/// The alternative country is used for public metadata only. Session headers,
/// cookies and the account storefront are never changed.
pub(crate) async fn catalog_target(
    client: &AppleClient,
    app_id: i64,
    account: &Account,
) -> Result<CatalogTarget, ClientError> {
    if app_id <= 0 {
        return Err(problem("invalid app ID"));
    }
    let country = crate::model::storefront::country_code_from_store_front(&account.store_front)
        .unwrap_or("US");
    let mut countries = vec![country];
    if country != "US" {
        countries.push("US");
    }
    for country in countries {
        for platform in ["enterprisestore", "iphone", "ipad"] {
            let response = client
                .public_http()
                .get(
                    "https://uclient-api.itunes.apple.com/WebObjects/MZStorePlatform.woa/wa/lookup",
                )
                .query(&[
                    ("version", "2"),
                    ("id", app_id.to_string().as_str()),
                    ("p", "mdm-lockup"),
                    ("caller", "MDM"),
                    ("platform", platform),
                    ("cc", country),
                    ("l", "en"),
                ])
                .timeout(Duration::from_secs(10))
                .send()
                .await?;
            let (status, bytes) = limited_body(response).await?;
            if status != StatusCode::OK {
                return Err(problem("recovery catalog HTTP error"));
            }
            let value = serde_json::from_slice(&bytes)
                .map_err(|_| problem("recovery catalog response invalid"))?;
            if let Some(target) = catalog_item(&value, app_id)? {
                return Ok(target);
            }
        }
    }
    Err(problem("recovery catalog app not found"))
}

#[derive(Deserialize)]
struct AuthReply {
    ok: bool,
    #[serde(default)]
    blob: String,
}

fn helper_path() -> Result<PathBuf, ClientError> {
    let executable =
        std::env::current_exe().map_err(|_| problem("download recovery helper unavailable"))?;
    let name = if cfg!(windows) {
        "naga-store-auth.exe"
    } else {
        "naga-store-auth"
    };
    let path = executable
        .parent()
        .ok_or_else(|| problem("download recovery helper unavailable"))?
        .join(name);
    if !path.is_file() {
        return Err(problem("download recovery helper unavailable"));
    }
    Ok(path)
}

async fn auth_blob(client: &AppleClient, account: &Account) -> Result<String, ClientError> {
    if client.hardware_id().len() != 6 || !positive_id(&account.directory_services_id) {
        return Err(problem("download recovery identity invalid"));
    }
    eprintln!("Preparing download authorization...");
    let folder = client.cache_dir().join("store-recovery");
    tokio::fs::create_dir_all(&folder)
        .await
        .map_err(|_| problem("download recovery cache unavailable"))?;
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        tokio::fs::set_permissions(&folder, std::fs::Permissions::from_mode(0o700))
            .await
            .map_err(|_| problem("download recovery cache unavailable"))?;
    }
    let mut command = tokio::process::Command::new(helper_path()?);
    command
        .stdin(Stdio::piped())
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .kill_on_drop(true)
        .env("XDG_CACHE_HOME", &folder)
        .env("TMPDIR", &folder)
        .env_remove("NAGA_STORE_AUTH_PROGRESS");
    if cfg!(windows) {
        command.env("LOCALAPPDATA", &folder).env("TEMP", &folder);
    }
    let mut child = command
        .spawn()
        .map_err(|_| problem("download recovery helper unavailable"))?;
    let input = serde_json::to_vec(
        &serde_json::json!({"guid":client.guid(), "dsid":account.directory_services_id}),
    )
    .map_err(|_| problem("download recovery input invalid"))?;
    let operation = async {
        let mut stdin = child
            .stdin
            .take()
            .ok_or_else(|| problem("download recovery helper failed"))?;
        stdin
            .write_all(&input)
            .await
            .map_err(|_| problem("download recovery helper failed"))?;
        drop(stdin);
        let mut bytes = Vec::new();
        let stdout = child
            .stdout
            .take()
            .ok_or_else(|| problem("download recovery helper failed"))?;
        stdout
            .take(96 * 1024 + 1)
            .read_to_end(&mut bytes)
            .await
            .map_err(|_| problem("download recovery helper failed"))?;
        if bytes.len() > 96 * 1024 {
            return Err(problem("download recovery helper response rejected"));
        }
        let status = child
            .wait()
            .await
            .map_err(|_| problem("download recovery helper failed"))?;
        let reply: AuthReply = serde_json::from_slice(&bytes)
            .map_err(|_| problem("download recovery helper failed"))?;
        let data = STANDARD
            .decode(&reply.blob)
            .map_err(|_| problem("download recovery helper response rejected"))?;
        if !status.success() || !reply.ok || data.is_empty() || data.len() > 64 * 1024 {
            return Err(problem("download recovery authorization failed"));
        }
        Ok(reply.blob)
    };
    tokio::time::timeout(AUTH_TIMEOUT, operation)
        .await
        .map_err(|_| problem("download recovery authorization timeout"))?
}

fn request_body(
    route: Route,
    app_id: i64,
    guid: &str,
    hardware: &[u8],
    version: &str,
    blob: Option<&str>,
) -> Result<Vec<u8>, ClientError> {
    if !positive_id(version) || app_id <= 0 {
        return Err(problem("invalid recovery version"));
    }
    let mut body = plist::Dictionary::new();
    body.insert("creditDisplay".into(), Value::String(String::new()));
    body.insert("guid".into(), Value::String(guid.into()));
    if route == Route::Ent {
        if hardware.len() != 6 {
            return Err(problem("download recovery identity invalid"));
        }
        let mut serial = vec![0x54, 0xc8, 0xb0, 0xa9, 0x88];
        serial.extend_from_slice(&hardware[2..]);
        body.insert("salableAdamId".into(), Value::String(app_id.to_string()));
        body.insert(
            "serialNumber".into(),
            Value::String(STANDARD.encode(serial)),
        );
        body.insert(
            "kbsync".into(),
            Value::String(
                blob.ok_or_else(|| problem("download authorization missing"))?
                    .into(),
            ),
        );
        body.insert("externalVersionId".into(), Value::String(version.into()));
    } else {
        body.insert("salableAdamId".into(), Value::Integer(app_id.into()));
        body.insert("serialNumber".into(), Value::String("0".into()));
        body.insert("appExtVrsId".into(), Value::String(version.into()));
    }
    let mut bytes = Vec::new();
    plist::to_writer_xml(&mut bytes, &body)?;
    Ok(bytes)
}

fn delivered(
    dict: &Dict,
    app_id: i64,
    version: &str,
    bundle: Option<&str>,
) -> Result<DownloadItem, ClientError> {
    let songs = dict
        .get("songList")
        .and_then(Value::as_array)
        .filter(|v| v.len() == 1)
        .ok_or_else(|| problem("recovery delivery incomplete"))?;
    let item: DownloadItem = plist::from_value(&songs[0])?;
    let id = item.metadata.get("itemId").and_then(value_string);
    let external = item.latest_external_version_id();
    let delivered_bundle = item
        .metadata
        .get("softwareVersionBundleId")
        .and_then(Value::as_string);
    if id.as_deref() != Some(app_id.to_string().as_str())
        || external.as_deref() != Some(version)
        || delivered_bundle.is_none_or(str::is_empty)
        || bundle.is_some_and(|b| delivered_bundle != Some(b))
    {
        return Err(problem("recovery delivery identity mismatch"));
    }
    if item.sinfs.is_empty() || item.sinfs.iter().any(|s| s.sinf.is_empty()) {
        return Err(problem("recovery license data missing"));
    }
    validate_package_url(&item.url)?;
    Ok(item)
}

fn store_error(dict: &Dict) -> ClientError {
    let code = dict
        .get("failureType")
        .and_then(value_string)
        .unwrap_or_default();
    match code.as_str() {
        "2034" | "2042" => problem("download recovery session expired"),
        "9610" => ClientError::Store(StoreError::LicenseNotFound),
        // Recovery never starts an interactive re-login or calls verification a token expiry.
        "1008" => problem("download recovery device verification required (1008)"),
        "3038" => problem("download recovery terms acceptance required (3038)"),
        "5002" => problem("download recovery Apple store error (5002)"),
        _ => problem("download recovery rejected by Apple"),
    }
}

pub(crate) async fn recover(
    client: &AppleClient,
    app_id: i64,
    account: &Account,
    version: Option<&str>,
) -> Result<DownloadItem, ClientError> {
    eprintln!("Requesting recovery info...");
    let target = match version {
        Some(v) if positive_id(v) => None,
        Some(_) => return Err(problem("invalid recovery version")),
        None => Some(catalog_target(client, app_id, account).await?),
    };
    let version = version
        .or_else(|| target.as_ref().map(|t| t.version.as_str()))
        .ok_or_else(|| problem("recovery version missing"))?;
    let bundle = target.as_ref().map(|t| t.bundle.as_str());
    for (route, mut url) in routes(client).await? {
        let blob = if route == Route::Ent {
            Some(auth_blob(client, account).await?)
        } else {
            None
        };
        let body = request_body(
            route,
            app_id,
            client.guid(),
            client.hardware_id(),
            version,
            blob.as_deref(),
        )?;
        url.query_pairs_mut().append_pair("guid", client.guid());
        let mut request = client
            .dispatch_http()
            .post(url)
            .header(
                "Content-Type",
                if route == Route::Ent {
                    "application/x-www-form-urlencoded; charset=utf-8"
                } else {
                    "application/x-apple-plist"
                },
            )
            .header("iCloud-DSID", &account.directory_services_id)
            .header("X-Dsid", &account.directory_services_id)
            .timeout(Duration::from_secs(45))
            .body(body);
        if route == Route::Ent {
            request = request
                .header("User-Agent", ENT_UA)
                .header("X-Apple-Store-Front", &account.store_front)
                .header("X-Token", &account.password_token);
        }
        let (status, bytes) = limited_body(request.send().await?).await?;
        if route == Route::Redownload
            && status == StatusCode::INTERNAL_SERVER_ERROR
            && bytes.is_empty()
        {
            continue;
        }
        let dict: Dict = crate::client::plist_xml::parse_plist_response(&bytes)
            .map_err(|_| problem("recovery response invalid"))?;
        if allows_recovery(status, &dict) {
            if route != Route::Ent {
                continue;
            }
            return Err(problem("empty songList after download recovery"));
        }
        let failure = dict
            .get("failureType")
            .and_then(value_string)
            .unwrap_or_default();
        let message = dict
            .get("customerMessage")
            .and_then(Value::as_string)
            .unwrap_or("");
        if !failure.is_empty() || !message.is_empty() {
            return Err(store_error(&dict));
        }
        if status != StatusCode::OK {
            return Err(problem("recovery HTTP error"));
        }
        let item = delivered(&dict, app_id, version, bundle)?;
        eprintln!("Recovery download info available");
        return Ok(item);
    }
    Err(problem("empty songList after download recovery"))
}

#[cfg(test)]
mod tests {
    use super::*;
    fn no_package() -> Dict {
        HashMap::from([
            ("songList".into(), Value::Array(vec![])),
            ("failureType".into(), Value::String("".into())),
        ])
    }
    #[test]
    fn recovery_never_bypasses_auth_terms_license_or_unknown_reply() {
        assert!(allows_recovery(StatusCode::OK, &no_package()));
        for code in ["2034", "2042", "1008", "3038", "9610", "5002"] {
            for value in [
                Value::String(code.into()),
                Value::Integer(code.parse::<i64>().unwrap().into()),
            ] {
                let mut dict = no_package();
                dict.insert("failureType".into(), value);
                assert!(!allows_recovery(StatusCode::OK, &dict));
            }
        }
        assert!(!allows_recovery(StatusCode::FORBIDDEN, &no_package()));
        assert!(!allows_recovery(StatusCode::OK, &HashMap::new()));
        let mut dict = no_package();
        dict.insert(
            "customerMessage".into(),
            Value::String("Please sign in or accept the terms".into()),
        );
        assert!(!allows_recovery(StatusCode::OK, &dict));
        dict.insert(
            "customerMessage".into(),
            Value::String("This app is no longer available".into()),
        );
        assert!(allows_recovery(StatusCode::OK, &dict));
    }
    #[test]
    fn strict_dispatch_hosts_and_paths() {
        for route in [Route::Redownload, Route::Update, Route::Ent] {
            let good = format!("https://{DISPATCH_HOST}{}", route.path());
            assert!(dispatch_endpoint(&Value::String(good.clone()), route).is_ok());
            for bad in [
                good.replace("https://", "http://"),
                format!("{good}?x=1"),
                format!("{good}#x"),
                good.replace(DISPATCH_HOST, "downloaddispatch.itunes.apple.com.evil.test"),
                good.replace(DISPATCH_HOST, "user@downloaddispatch.itunes.apple.com"),
                good.replace(DISPATCH_HOST, "downloaddispatch.itunes.apple.com:8443"),
            ] {
                assert!(dispatch_endpoint(&Value::String(bad), route).is_err());
            }
        }
    }
    #[test]
    fn requests_pin_the_requested_version_and_preserve_serial_format() {
        let hardware = [0xAA, 0xBB, 0xCC, 0xDD, 0xEE, 0xFF];
        for route in [Route::Redownload, Route::Update, Route::Ent] {
            let body: plist::Dictionary = plist::from_bytes(
                &request_body(
                    route,
                    985746746,
                    "AABBCCDDEEFF",
                    &hardware,
                    "892864935",
                    Some("private-test-blob"),
                )
                .unwrap(),
            )
            .unwrap();
            if route == Route::Ent {
                assert_eq!(body["externalVersionId"].as_string(), Some("892864935"));
                assert_eq!(body["salableAdamId"].as_string(), Some("985746746"));
                assert_eq!(
                    STANDARD
                        .decode(body["serialNumber"].as_string().unwrap())
                        .unwrap(),
                    vec![0x54, 0xc8, 0xb0, 0xa9, 0x88, 0xCC, 0xDD, 0xEE, 0xFF]
                );
                assert_eq!(body["kbsync"].as_string(), Some("private-test-blob"));
            } else {
                assert_eq!(body["appExtVrsId"].as_string(), Some("892864935"));
                assert_eq!(body["salableAdamId"].as_unsigned_integer(), Some(985746746));
                assert!(!body.contains_key("kbsync"));
            }
        }
        assert!(request_body(Route::Ent, 1, "x", &hardware, "0", Some("x")).is_err());
    }
    fn delivery() -> Dict {
        let item = serde_json::json!({"URL":"https://iosapps.itunes.apple.com/test.ipa?token=synthetic", "sinfs":[{"id":0}],
            "metadata":{"itemId":985746746,"softwareVersionExternalIdentifier":892864935,"softwareVersionBundleId":"com.hammerandchisel.discord"}});
        let mut value = plist::to_value(&item).unwrap();
        value
            .as_dictionary_mut()
            .unwrap()
            .get_mut("sinfs")
            .unwrap()
            .as_array_mut()
            .unwrap()[0]
            .as_dictionary_mut()
            .unwrap()
            .insert("sinf".into(), Value::Data(vec![1, 2, 3]));
        HashMap::from([("songList".into(), Value::Array(vec![value]))])
    }
    #[test]
    fn delivery_requires_exact_app_version_bundle_license_and_apple_cdn() {
        let data = delivery();
        assert!(
            delivered(
                &data,
                985746746,
                "892864935",
                Some("com.hammerandchisel.discord")
            )
            .is_ok()
        );
        assert!(delivered(&data, 1, "892864935", None).is_err());
        assert!(delivered(&data, 985746746, "892864934", None).is_err());
        assert!(delivered(&data, 985746746, "892864935", Some("com.other.app")).is_err());
        let mut empty = delivery();
        empty.get_mut("songList").unwrap().as_array_mut().unwrap()[0]
            .as_dictionary_mut()
            .unwrap()
            .insert("sinfs".into(), Value::Array(vec![]));
        assert!(delivered(&empty, 985746746, "892864935", None).is_err());
        for bad in [
            "http://iosapps.itunes.apple.com/a.ipa",
            "https://apple.com.evil.test/a.ipa",
            "https://evil.test/a.ipa",
            "https://user:password@apple.com/a.ipa",
        ] {
            assert!(validate_package_url(bad).is_err());
        }
    }
    #[test]
    fn catalog_identity_and_version_are_required() {
        let good = serde_json::json!({"results":{"985746746":{"id":985746746,"bundleId":"com.hammerandchisel.discord","offers":[{"version":{"externalId":892864935}}]}}});
        let target = catalog_item(&good, 985746746).unwrap().unwrap();
        assert_eq!(target.version, "892864935");
        assert!(catalog_item(&good, 1).unwrap().is_none());
        let mut wrong = good.clone();
        wrong["results"]["985746746"]["id"] = serde_json::json!(1);
        assert!(catalog_item(&wrong, 985746746).is_err());
        wrong = good.clone();
        wrong["results"]["985746746"]["offers"][0]["version"]["externalId"] = serde_json::json!(0);
        assert!(catalog_item(&wrong, 985746746).is_err());
    }
}
