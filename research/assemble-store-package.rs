// Research adapter around Reapp's existing, patched ipatool-rs IPA assembler.
// Account email arrives on stdin and is never printed or passed as an argument.
use std::collections::HashMap;
use std::io::{self, Read};
use std::path::Path;

use ipatool_core::api::download::{DownloadItem, Sinf};
use ipatool_core::ipa::patch::patch_ipa;
use serde::Deserialize;

#[derive(Deserialize)]
struct Delivery {
    metadata: HashMap<String, plist::Value>,
    sinfs: Vec<Sinf>,
}

fn assemble() -> Result<(), ()> {
    let args: Vec<String> = std::env::args().collect();
    if args.len() != 4 {
        return Err(());
    }
    let mut email = String::new();
    io::stdin().take(1024).read_to_string(&mut email).map_err(|_| ())?;
    if email.is_empty() || email.contains(['\r', '\n']) {
        return Err(());
    }
    let delivery: Delivery = plist::from_file(&args[2]).map_err(|_| ())?;
    let item = DownloadItem { url: String::new(), sinfs: delivery.sinfs, metadata: delivery.metadata };
    patch_ipa(Path::new(&args[1]), Path::new(&args[3]), &item, &email).map_err(|_| ())
}

fn main() {
    if assemble().is_err() {
        println!("{{\"ok\":false,\"outcome\":\"ASSEMBLY_FAILED\"}}");
        std::process::exit(2);
    }
    println!("{{\"ok\":true,\"outcome\":\"STORE_PACKAGE_ASSEMBLED\"}}");
}
