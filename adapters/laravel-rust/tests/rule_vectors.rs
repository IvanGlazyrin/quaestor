//! The Rust rule engine against the shared cross-stack vectors
//! (`spec/rule-vectors.json`, documented in `spec/rule-vectors.md`).
//!
//! The vectors are the contract between the TS, Go and PHP engines; running the
//! same fixture here proves the Rust subset agrees with them instead of
//! re-implementing validation by guesswork.

use quaestor_laravel_rust::validation::validate_value;
use serde_json::Value;

const VECTORS: &str = include_str!(concat!(
    env!("CARGO_MANIFEST_DIR"),
    "/../../spec/rule-vectors.json"
));

#[test]
fn every_shared_rule_vector_agrees() {
    let document: Value = serde_json::from_str(VECTORS).expect("valid rule vectors");
    let vectors = document["vectors"].as_array().expect("vectors array");

    let mut failures = Vec::new();
    for vector in vectors {
        let id = vector["id"].as_str().unwrap_or("<unnamed>");
        let rules = vector["rules"].as_str().expect("rules");
        let value = &vector["value"];
        let label = vector["context"]["label"].as_str().unwrap_or("Field");
        let expected = vector["valid"].as_bool().expect("valid");

        let messages = validate_value(rules, value, label);
        if messages.is_empty() != expected {
            failures.push(format!("{id}: rules `{rules}` on {value} -> {messages:?}"));
        }
    }

    assert!(
        failures.is_empty(),
        "{} of {} vector(s) diverged:\n{}",
        failures.len(),
        vectors.len(),
        failures.join("\n")
    );
}
