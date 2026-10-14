//! Live check of the production API. Account data enters only through stdin;
//! stdout contains allowlisted flags, never raw responses or credentials.
use ipatool_core::{api, client::AppleClient, guid::MachineIdentity, ipa::patch, model::Account};
use serde::Deserialize;
use std::io::Read;
use std::path::PathBuf;

#[derive(Deserialize)]
struct Input {
    account: Account,
    guid: String,
    hardware: Vec<u8>,
    cookies: PathBuf,
    cache: PathBuf,
    output: PathBuf,
}
fn emit(stage: &str, ok: bool) {
    println!("{}", serde_json::json!({"stage":stage,"ok":ok}));
}
#[tokio::main]
async fn main() {
    let mut bytes = Vec::new();
    if std::io::stdin()
        .take(65537)
        .read_to_end(&mut bytes)
        .is_err()
        || bytes.len() > 65536
    {
        emit("input", false);
        return;
    }
    let Ok(input) = serde_json::from_slice::<Input>(&bytes) else {
        emit("input", false);
        return;
    };
    let Ok(client) = AppleClient::new(
        MachineIdentity {
            guid: input.guid,
            hardware_id: input.hardware,
        },
        Some(&input.cookies),
        input.cache,
    ) else {
        emit("client", false);
        return;
    };
    let Ok(versions) = api::versions::list_versions(&client, 985746746, &input.account).await
    else {
        emit("versions", false);
        return;
    };
    let Some(version) = versions.latest_external_version_id else {
        emit("version", false);
        return;
    };
    emit(
        "versions",
        versions.app_id == 985746746 && !versions.versions.is_empty(),
    );
    let Ok(meta) =
        api::versions::get_version_metadata(&client, 985746746, &input.account, &version).await
    else {
        emit("metadata", false);
        return;
    };
    emit(
        "metadata",
        meta.bundle_short_version.as_deref() == Some("349.0")
            && meta.minimum_os_version.as_deref() == Some("16.0"),
    );
    let Ok(item) =
        api::download::get_download_info(&client, 985746746, &input.account, Some(&version)).await
    else {
        emit("delivery", false);
        return;
    };
    emit(
        "delivery",
        !item.sinfs.is_empty() && item.latest_external_version_id().as_deref() == Some(&version),
    );
    let original = input.output.with_extension("original.ipa");
    if api::download::download_file(&client, &item.url, &original, false)
        .await
        .is_err()
    {
        emit("download", false);
        return;
    }
    emit("download", true);
    if patch::patch_ipa(&original, &input.output, &item, &input.account.email).is_err() {
        emit("assembly", false);
        return;
    }
    emit("assembly", true);
}
