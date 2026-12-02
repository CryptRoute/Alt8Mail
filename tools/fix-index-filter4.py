from pathlib import Path

p = Path('tools/i18n-index-codemod.py')
s = p.read_text(encoding='utf-8')
old = "    if re.match(r'^\\d+(?:\\.\\d+)?\\s*(?:B|KB|MB|GB|TB)(?![A-Za-z])', text):\n        return False\n"
new = "    if re.fullmatch(r'\\d+(?:\\.\\d+)?\\s*(?:B|KB|MB|GB|TB)', text):\n        return False\n"
if old not in s:
    raise SystemExit('size block missing')
s = s.replace(old, new, 1)
old2 = "    words = re.findall(r\"[A-Za-z][A-Za-z'’\\-]*\", text)\n"
new2 = """    if text.strip('()') in {'OK', 'to', 'or', 'not'}:
        return True
    words = re.findall(r"[A-Za-z][A-Za-z'’\\-]*", text)
"""
if old2 not in s:
    raise SystemExit('words block missing')
s = s.replace(old2, new2, 1)
p.write_text(s, encoding='utf-8')
print('filter updated')
