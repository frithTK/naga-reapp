//! Reversible local recovery of a validated own session; private stdin only.
use std::io::Read;
use ipatool_core::{credential, model::Account};
fn main() {
    let mut input=Vec::new();
    if std::io::stdin().take(65537).read_to_end(&mut input).is_err() || input.len()>65536 {
        println!("{{\"ok\":false,\"code\":\"INVALID_INPUT\"}}");return;
    }
    let Ok(account)=serde_json::from_slice::<Account>(&input) else {
        println!("{{\"ok\":false,\"code\":\"INVALID_INPUT\"}}");return;
    };
    match credential::load_account() {
        Ok(Some(existing)) => {
            let matches=existing.email.eq_ignore_ascii_case(&account.email)
                && existing.directory_services_id==account.directory_services_id;
            println!("{}",serde_json::json!({"ok":matches,"changed":false,"code":"EXISTING_SESSION"}));
        }
        Ok(None) => {
            let ok=credential::store_account(&account).is_ok();
            println!("{}",serde_json::json!({"ok":ok,"changed":ok,"code":if ok {"OWN_SESSION_RESTORED"} else {"KEYRING_UNAVAILABLE"}}));
        }
        Err(_) => println!("{{\"ok\":false,\"code\":\"KEYRING_UNAVAILABLE\"}}"),
    }
}
