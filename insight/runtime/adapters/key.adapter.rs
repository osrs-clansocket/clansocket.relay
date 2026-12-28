use js_sys::futures::JsFuture;
use js_sys::{Array, Reflect, Uint8Array};
use wasm_bindgen::{JsCast, JsValue};
use web_sys::{Crypto, CryptoKey, DomException};

use crate::encoding_converter::encode;

const ALGORITHM: &str = "Ed25519";
const SEED_BYTES: usize = 32;
const UNABLE: &str = "NotSupportedError";

#[derive(Clone)]
pub struct TestKey {
    private: CryptoKey,
    pub public: String,
    pub seed: String,
}

fn crypto() -> Result<Crypto, JsValue> {
    web_sys::window().ok_or(JsValue::NULL)?.crypto()
}

fn uses(names: &[&str]) -> Array {
    names.iter().map(|name| JsValue::from_str(name)).collect()
}

async fn exported(format: &str, key: &CryptoKey) -> Result<Vec<u8>, JsValue> {
    let held = JsFuture::from(crypto()?.subtle().export_key(format, key)?).await?;
    Ok(Uint8Array::new(&held).to_vec())
}

pub fn is_unable(error: &JsValue) -> bool {
    error
        .dyn_ref::<DomException>()
        .is_some_and(|raised| raised.name() == UNABLE)
}

pub fn nonce() -> Result<String, JsValue> {
    let mut held = [0_u8; SEED_BYTES];
    crypto()?.get_random_values_with_u8_array(&mut held)?;
    Ok(encode(&held))
}

pub async fn generate() -> Result<TestKey, JsValue> {
    let asked =
        crypto()?
            .subtle()
            .generate_key_with_str(ALGORITHM, true, &uses(&["sign", "verify"]))?;
    let pair = JsFuture::from(asked).await?;
    let half = |name: &str| Reflect::get(&pair, &JsValue::from_str(name))?.dyn_into::<CryptoKey>();
    let private = half("privateKey")?;
    let packed = exported("pkcs8", &private).await?;
    let seed = packed.last_chunk::<SEED_BYTES>().ok_or(JsValue::NULL)?;
    Ok(TestKey {
        public: encode(&exported("raw", &half("publicKey")?).await?),
        seed: encode(seed),
        private,
    })
}

pub async fn verify(public: &[u8], signature: &[u8], told: &[u8]) -> Result<bool, JsValue> {
    let subtle = crypto()?.subtle();
    let raw = Uint8Array::from(public);
    let asked = subtle.import_key_with_str("raw", &raw, ALGORITHM, false, &uses(&["verify"]))?;
    let key: CryptoKey = JsFuture::from(asked).await?.dyn_into()?;
    let checked =
        subtle.verify_with_str_and_u8_array_and_u8_array(ALGORITHM, &key, signature, told)?;
    Ok(JsFuture::from(checked).await?.is_truthy())
}

pub async fn sign(key: &TestKey, told: &[u8]) -> Result<String, JsValue> {
    let asked = crypto()?
        .subtle()
        .sign_with_str_and_u8_array(ALGORITHM, &key.private, told)?;
    Ok(encode(
        &Uint8Array::new(&JsFuture::from(asked).await?).to_vec(),
    ))
}
