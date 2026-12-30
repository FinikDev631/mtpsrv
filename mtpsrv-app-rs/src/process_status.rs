// Child ownership and endpoint reachability are independent facts.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Status {
    Managed(u32, bool),
    External,
    Offline,
}

pub fn classify(pid: Option<u32>, online: bool) -> Status {
    match (pid, online) {
        (Some(pid), online) => Status::Managed(pid, online),
        (None, true) => Status::External,
        (None, false) => Status::Offline,
    }
}

impl Status {
    pub fn can_start(self) -> bool { self == Self::Offline }
    pub fn can_control(self) -> bool { matches!(self, Self::Managed(_, _)) }
}

#[cfg(test)]
mod tests {
    use super::*;
    #[test]
    fn external_listener_is_online_but_not_managed() {
        let s = classify(None, true);
        assert_eq!(s, Status::External);
        assert!(!s.can_start());
        assert!(!s.can_control());
    }
    #[test]
    fn stopped_service_can_start() {
        let s = classify(None, false);
        assert_eq!(s, Status::Offline);
        assert!(s.can_start());
        assert!(!s.can_control());
    }
    #[test]
    fn owned_child_remains_controllable_even_during_startup() {
        for online in [false, true] {
            let s = classify(Some(42), online);
            assert_eq!(s, Status::Managed(42, online));
            assert!(!s.can_start());
            assert!(s.can_control());
        }
    }
}
