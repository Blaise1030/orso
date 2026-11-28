//! Event adapter: implements `EventPort` over the daemon `EventBus`.

use crate::application::ports::EventPort;
use crate::events::EventBus;

#[derive(Clone)]
pub struct EventAdapter(pub EventBus);

impl EventPort for EventAdapter {
    fn emit(&self, kind: &str, payload: serde_json::Value) {
        self.0.emit(kind, payload);
    }
}
