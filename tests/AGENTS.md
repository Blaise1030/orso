# Rust integration tests

Black-box tests over `orso::` public API + HTTP router (`common/` helpers). They are the behaviour contract: do not edit them to fit a refactor; change the code. Run one file: `cargo test --test <name>`.

## Autonomous workflow
1. Smallest change that satisfies the request; reproduce/verify with the command named above.
2. Never commit/push/PR unless asked in this session.
