// Read by tests/architecture.rs (`the_git_spawn_check_catches_every_spelling_and_skips_test_code`).
// Lines marked `// caught` are the ones the check must report; nothing else.
use std::process::Command as StdCommand;
use tokio::process::Command;

pub fn status(dir: &Path) {
    let _ = std::process::Command::new("git") // caught
        .arg("status")
        .current_dir(dir)
        .output();
    let _ = tokio::process::Command::new( "git" ); // caught
    let _ = Command::new("git"); // caught
    let _ = StdCommand::new("git"); // caught
    let git = PathBuf::from("/usr/bin/git");
    let _ = Command::new(&git); // caught
    let _ = Command::new("/usr/bin/git"); // caught
    let _ = Command::new(r"git"); // caught
    let _ = Command::new("npm");
    let _ = Command::new("gitk");
    let _ = "a string with Command::new(\"npm\") and a '{' brace";
    let _ = '"';
    // Command::new("git") in a comment starts nothing.
    /* Command::new("git") in a block comment neither. */
}

fn with_a_lifetime<'a>(s: &'a str) -> &'a str {
    s
}

#[cfg(test)]
mod tests {
    #[test]
    fn test_code_may_run_the_system_git() {
        let _ = std::process::Command::new("git").arg("init").status();
        let _ = r#"}"#;
    }
}

#[cfg(test)]
fn helper() {
    let _ = tokio::process::Command::new("git");
}

pub fn after_the_tests() {
    let _ = Command::new("git"); // caught
}
