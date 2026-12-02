from pathlib import Path

p = Path('tools/i18n-index-codemod.py')
lines = p.read_text(encoding='utf-8').split('\n')
for i, line in enumerate(lines):
    if line.strip().startswith("if re.match(r'^\\d+"):
        lines[i] = "    if re.match(r'^\\d+(?:\\.\\d+)?\\s*(?:B|KB|MB|GB|TB)(?![A-Za-z])', text):"
    if "re.search(r'[{}=<>]" in line:
        lines[i] = "    if re.search(r'[{}=<>]|var\\(--|@media|(?:^|[^A-Za-z])px(?:[^A-Za-z]|$)', text):"
p.write_text('\n'.join(lines), encoding='utf-8')
for line in lines:
    if 're.match' in line and 'KB' in line or 'var\\(--' in line:
        print(repr(line))
