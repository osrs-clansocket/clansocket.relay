use super::Pulse;

#[test]
fn a_silent_relay_is_lost_after_75_seconds() {
    let mut pulse = Pulse::default();
    assert!(!pulse.is_lost(1e12));
    pulse.hear(1_000.0);
    assert!(!pulse.is_lost(75_999.0));
    assert!(pulse.is_lost(76_000.0));
    pulse.hear(76_500.0);
    assert!(!pulse.is_lost(80_000.0));
}

#[test]
fn a_failed_connection_is_lost_5_seconds_after_its_first_failure() {
    let mut pulse = Pulse::default();
    pulse.fail(1_000.0);
    pulse.fail(4_000.0);
    assert!(!pulse.is_lost(5_999.0));
    assert!(pulse.is_lost(6_000.0));
    pulse.hear(6_100.0);
    assert!(!pulse.is_lost(12_000.0));
}
