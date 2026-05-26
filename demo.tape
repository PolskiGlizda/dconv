Output demo.gif

Require dconv

Set Shell "bash"
Set FontSize 14
Set Width 1000
Set Height 560
Set Theme "Dracula"
Set TypingSpeed 55ms
Set PlaybackSpeed 0.8

# Put dconv and ttyd on PATH
Env PATH "/home/filip/Projects/json-converter:/usr/bin:$PATH"

Hide
Type "clear"
Enter
Sleep 300ms
Show

# ── 1. inline JSON → YAML ─────────────────────────────────────────────────────
Type `dconv '{"name":"Alice","age":30,"active":true}' -o yaml`
Sleep 200ms
Enter
Sleep 1200ms

# ── 2. stdin pipe: JSON → TOML ────────────────────────────────────────────────
Sleep 300ms
Type `echo '{"host":"localhost","port":5432}' | dconv -o toml`
Sleep 200ms
Enter
Sleep 1200ms

# ── 3. sort-keys + custom indent ─────────────────────────────────────────────
Sleep 300ms
Type `dconv '{"z":3,"a":1,"m":2}' -o json --sort-keys --indent 4`
Sleep 200ms
Enter
Sleep 1200ms

# ── 4. XML → JSON  (@-prefix attributes) ─────────────────────────────────────
Sleep 300ms
Type `echo '<srv id="1"><host>localhost</host></srv>' | dconv -f xml -o json`
Sleep 200ms
Enter
Sleep 1500ms

# ── 5. nested JSON → flat Dotenv ─────────────────────────────────────────────
Sleep 300ms
Type `dconv '{"db":{"host":"localhost","port":5432}}' -o dotenv --flatten`
Sleep 200ms
Enter
Sleep 1500ms

# ── 6. validate ──────────────────────────────────────────────────────────────
Sleep 300ms
Type `echo '{"ok":true}' | dconv --validate && echo "valid"`
Sleep 200ms
Enter
Sleep 1200ms

# ── 7. batch dry-run ─────────────────────────────────────────────────────────
Sleep 300ms
Type `dconv /tmp/dconv-demo/*.json -o yaml --dry-run`
Sleep 200ms
Enter
Sleep 1500ms

Sleep 1000ms
